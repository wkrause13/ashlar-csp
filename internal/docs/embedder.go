package docs

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/db"
)

// Embedder handles documentation embedding with hash-based incremental updates
type Embedder struct {
	pool         *pgxpool.Pool
	logger       *slog.Logger
	queries      *db.Queries
	embeddingCli *ai.RetryableEmbeddingClient
	parser       *Parser
	contentDir   string
}

// Config holds embedder configuration
type Config struct {
	ContentDir string
	ProjectID  string
}

// NewEmbedder creates a new documentation embedder
func NewEmbedder(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, cfg Config) (*Embedder, error) {
	embeddingCli, err := ai.NewRetryableEmbeddingClient(ctx, cfg.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("creating embedding client: %w", err)
	}

	contentDir := cfg.ContentDir
	if contentDir == "" {
		contentDir = "docs/user-docs"
	}

	return &Embedder{
		pool:         pool,
		logger:       logger,
		queries:      db.New(pool),
		embeddingCli: embeddingCli,
		parser:       NewParser(),
		contentDir:   contentDir,
	}, nil
}

// EmbedDocs processes all documentation files and generates embeddings
// Returns stats about processed, skipped, and failed files
func (e *Embedder) EmbedDocs(ctx context.Context, hashCheck, force bool) (Stats, error) {
	stats := Stats{
		Processed: make(map[string]string),
		Skipped:   make(map[string]string),
		Failed:    make(map[string]string),
	}

	// Walk the content directory
	contentDir := e.getContentDir()
	if _, err := os.Stat(contentDir); os.IsNotExist(err) {
		return stats, fmt.Errorf("content directory not found: %s", contentDir)
	}

	err := filepath.Walk(contentDir, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip directories and non-markdown files
		if info.IsDir() {
			return nil
		}

		if !strings.HasSuffix(path, ".md") {
			return nil
		}

		// Determine category from subdirectory
		category, err := e.getCategory(path, contentDir)
		if err != nil {
			e.logger.Warn("could not determine category", "path", path, "error", err)
			stats.Failed[path] = fmt.Sprintf("category error: %v", err)
			return nil // Continue processing other files
		}

		// Process the file
		result, err := e.processFile(ctx, path, category, hashCheck && !force)
		if err != nil {
			e.logger.Error("failed to process file", "path", path, "error", err)
			stats.Failed[path] = err.Error()
			return nil // Continue processing other files
		}

		if result.Skipped {
			stats.Skipped[path] = result.Reason
			e.logger.Debug("skipped unchanged file", "path", path, "reason", result.Reason)
		} else {
			stats.Processed[path] = result.Action
			stats.TotalChunks += result.Chunks
			e.logger.Info("processed file", "path", path, "chunks", result.Chunks, "action", result.Action)
		}

		return nil
	})

	if err != nil {
		return stats, fmt.Errorf("walking content directory: %w", err)
	}

	return stats, nil
}

// FileResult holds the result of processing a single file
type FileResult struct {
	Skipped bool
	Reason  string
	Action  string
	Chunks  int
}

// Stats holds embedding statistics
type Stats struct {
	Processed   map[string]string // path -> action
	Skipped     map[string]string // path -> reason
	Failed      map[string]string // path -> error
	TotalChunks int               // total chunks embedded
}

// getContentDir returns the content directory path
func (e *Embedder) getContentDir() string {
	return e.contentDir
}

// getCategory extracts the category from the file path
func (e *Embedder) getCategory(path, contentDir string) (string, error) {
	// Get relative path from content dir
	relPath, err := filepath.Rel(contentDir, path)
	if err != nil {
		return "", err
	}

	// The parent directory should be the category
	// e.g., "docs/user-docs/onboarding/getting-started.md" -> "onboarding"
	dir := filepath.Dir(relPath)
	if dir == "." || dir == "/" {
		return "", fmt.Errorf("file not in a subdirectory: %s", path)
	}

	// Extract the first directory component as category
	parts := strings.Split(filepath.ToSlash(dir), "/")
	for _, part := range parts {
		if part != "" {
			return part, nil
		}
	}

	return "", fmt.Errorf("could not determine category from path: %s", path)
}

// processFile processes a single documentation file
func (e *Embedder) processFile(ctx context.Context, filePath, category string, hashCheck bool) (FileResult, error) {
	result := FileResult{}

	// Parse the file
	article, err := e.parser.ParseFile(filePath, category)
	if err != nil {
		return result, fmt.Errorf("parsing file: %w", err)
	}

	// Calculate content hash
	contentHash := ContentHash(article.Content)

	// Check if document needs re-embedding
	if hashCheck {
		existing, err := e.queries.GetDocArticleBySlug(ctx, article.Slug)
		if err == nil && existing.ContentHash != nil {
			// Compare hashes
			if string(existing.ContentHash) == string(contentHash) {
				result.Skipped = true
				result.Reason = "content unchanged"
				return result, nil
			}
			result.Action = "updated"
		} else {
			result.Action = "created"
		}
	} else {
		if result.Action == "" {
			result.Action = "embedded"
		}
	}

	// Upsert the article with nav_order from frontmatter or nav.yaml
	navOrder := article.NavOrder
	if navOrder == 0 {
		// Fallback to nav.yaml ordering if available
		navOrder = e.getNavOrder(filePath)
	}
	_, err = e.queries.UpsertDocArticle(ctx, db.UpsertDocArticleParams{
		Slug:        article.Slug,
		Title:       article.Title,
		Category:    category,
		Description: pgtype.Text{String: article.Description, Valid: article.Description != ""},
		Content:     article.Content,
		ContentHash: contentHash,
		NavOrder:    pgtype.Int4{Int32: int32(navOrder), Valid: true},
	})
	if err != nil {
		return result, fmt.Errorf("upserting article: %w", err)
	}

	// Get the article ID (for chunk insertion)
	articleRec, err := e.queries.GetDocArticleBySlug(ctx, article.Slug)
	if err != nil {
		return result, fmt.Errorf("getting article ID: %w", err)
	}

	// Delete existing chunks (will be replaced)
	err = e.queries.DeleteDocChunks(ctx, articleRec.ID)
	if err != nil {
		return result, fmt.Errorf("deleting old chunks: %w", err)
	}

	// Generate embeddings for chunks
	result.Chunks = len(article.Chunks)
	for _, chunk := range article.Chunks {
		// Build chunk text with heading context
		chunkText := BuildChunkText(article.Title, chunk.Heading, chunk.Content)

		// Generate embedding
		embeddingResult, err := e.embeddingCli.Embed(ctx, chunkText)
		if err != nil {
			return result, fmt.Errorf("generating embedding for chunk %d: %w", chunk.Index, err)
		}

		// Insert chunk with embedding (pgvector.Vector from []float32)
		_, err = e.queries.InsertDocChunk(ctx, db.InsertDocChunkParams{
			DocArticleID:  articleRec.ID,
			ChunkIndex:    int32(chunk.Index),
			Heading:       pgtype.Text{String: chunk.Heading, Valid: chunk.Heading != ""},
			HeadingAnchor: pgtype.Text{String: chunk.HeadingAnchor, Valid: chunk.HeadingAnchor != ""},
			Content:       chunk.Content,
			Embedding:     pgvector.NewVector(embeddingResult.Embedding),
		})
		if err != nil {
			return result, fmt.Errorf("inserting chunk %d: %w", chunk.Index, err)
		}
	}

	return result, nil
}

// getNavOrder extracts the nav order from nav.yaml if available
func (e *Embedder) getNavOrder(filePath string) int {
	// Try to load nav.yaml to get explicit ordering
	navYamlPath := filepath.Join(e.contentDir, "nav.yaml")
	config, err := LoadNavConfig(navYamlPath)
	if err != nil || config == nil {
		// No nav.yaml or error - return 0 to use frontmatter ordering
		return 0
	}

	// Extract slug from file path
	filename := filepath.Base(filePath)
	slug := strings.TrimSuffix(filename, ".md")
	slug = strings.ToLower(slug)

	// Determine category from path
	category := e.getCategoryFromPath(filePath)

	// Find the article's position in the nav.yaml config
	var orderList []string
	switch category {
	case "onboarding":
		orderList = config.Onboarding
	case "features":
		orderList = config.Features
	case "admin":
		orderList = config.Admin
	}

	// Find the index (1-based for sorting purposes)
	for i, s := range orderList {
		if s == slug {
			return i + 1 // 1-based ordering
		}
	}

	// Not found in nav.yaml - return 0 to use frontmatter
	return 0
}

// getCategoryFromPath extracts category from the file path
func (e *Embedder) getCategoryFromPath(filePath string) string {
	relPath, err := filepath.Rel(e.contentDir, filePath)
	if err != nil {
		return ""
	}

	parts := strings.Split(filepath.ToSlash(relPath), "/")
	if len(parts) > 0 {
		return parts[0]
	}
	return ""
}

// Close closes the embedder and releases resources
func (e *Embedder) Close() error {
	// No explicit cleanup needed for now
	return nil
}
