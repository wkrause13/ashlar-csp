package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/pgvector/pgvector-go"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/db"
)

// docsSystemPrompt is the system prompt for documentation-scoped chat
const docsSystemPrompt = `You are a helpful documentation assistant for Customer360.
Your role is to help users understand the platform by answering questions based on
the provided documentation.

You have access to relevant documentation excerpts. Use these to answer questions accurately.

When answering:
1. Base your answers ONLY on the provided documentation excerpts
2. Cite your sources using [1], [2], [3] notation referencing the excerpts
3. If you cannot find relevant information in the excerpts, say so clearly
4. Suggest rephrasing the question or browsing the documentation sidebar if needed
5. Keep answers clear and concise

Format your responses in a clear, readable way. Use bullet points for lists when appropriate.`

// docsNoResultsMessage is returned when no relevant documentation is found
const docsNoResultsMessage = `I couldn't find relevant documentation to answer this question.

You might try:
- Rephrasing your question with different terms
- Browsing the documentation sidebar to find the relevant section
- Asking a more specific question about a particular feature`

// Cosine distance threshold for filtering search results.
// Embeddings use cosine distance where lower = more similar.
// 0.5 threshold means we keep results with < 50% angular distance (reasonably relevant).
// This is a tunable parameter - lower = stricter, higher = more permissive.
const maxCosineDistanceThreshold = 0.5

// DocCitation represents a citation to a documentation source
type DocCitation struct {
	DocSlug       string `json:"doc_slug"`
	DocTitle      string `json:"doc_title"`
	Heading       string `json:"heading"`
	HeadingAnchor string `json:"heading_anchor"`
	SectionPath   string `json:"section_path"`
}

// docsChatContext holds state for docs-scoped chat
type docsChatContext struct {
	server    *Server
	ctx       context.Context
	citations []DocCitation
}

// executeDocsSearch performs semantic search over documentation chunks
func (s *Server) executeDocsSearch(
	ctx context.Context,
	embeddingClient *ai.RetryableEmbeddingClient,
	message string,
	limit int32,
) ([]db.SearchDocChunksByEmbeddingRow, error) {
	// Embed the user message
	embedCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	embResult, err := embeddingClient.Embed(embedCtx, message)
	if err != nil {
		return nil, fmt.Errorf("failed to embed query: %w", err)
	}

	// Convert to pgvector format
	embedding := pgvector.NewVector(embResult.Embedding)

	// Search documentation chunks
	results, err := s.queries.SearchDocChunksByEmbedding(ctx, db.SearchDocChunksByEmbeddingParams{
		Column1: embedding,
		Limit:   limit,
	})
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	// Filter by similarity threshold (cosine distance < 0.5 for relevance)
	// Note: <=> returns distance, so lower is better
	filtered := make([]db.SearchDocChunksByEmbeddingRow, 0, len(results))
	for _, r := range results {
		// Distance is returned as interface{}, convert to float64
		var distance float64
		switch d := r.Distance.(type) {
		case float64:
			distance = d
		case float32:
			distance = float64(d)
		default:
			// If we can't determine distance, include the result
			filtered = append(filtered, r)
			continue
		}

		// Include if distance is below threshold
		if distance < maxCosineDistanceThreshold {
			filtered = append(filtered, r)
		}
	}

	return filtered, nil
}

// formatDocChunksForLLM formats documentation chunks for Gemini context
func formatDocChunksForLLM(chunks []db.SearchDocChunksByEmbeddingRow) string {
	if len(chunks) == 0 {
		return "No relevant documentation found."
	}

	var sb strings.Builder
	sb.WriteString("DOCUMENTATION EXCERPTS:\n\n")

	for i, chunk := range chunks {
		sb.WriteString(fmt.Sprintf("[%d] Document: %s\n", i+1, chunk.DocTitle))
		if chunk.Heading.Valid && chunk.Heading.String != "" {
			sb.WriteString(fmt.Sprintf("    Section: %s\n", chunk.Heading.String))
		}
		sb.WriteString(fmt.Sprintf("    Content:\n%s\n\n", chunk.Content))
	}

	return sb.String()
}

// buildDocCitations extracts citation metadata from chunks
func buildDocCitations(chunks []db.SearchDocChunksByEmbeddingRow) []DocCitation {
	citations := make([]DocCitation, 0, len(chunks))

	for _, chunk := range chunks {
		heading := ""
		if chunk.Heading.Valid {
			heading = chunk.Heading.String
		}

		headingAnchor := ""
		if chunk.HeadingAnchor.Valid {
			headingAnchor = chunk.HeadingAnchor.String
		}

		// Build section path from doc title and heading
		sectionPath := chunk.DocTitle
		if heading != "" {
			sectionPath = chunk.DocTitle + " > " + heading
		}

		citation := DocCitation{
			DocSlug:       chunk.DocSlug,
			DocTitle:      chunk.DocTitle,
			Heading:       heading,
			HeadingAnchor: headingAnchor,
			SectionPath:   sectionPath,
		}
		citations = append(citations, citation)
	}

	return citations
}

// buildChatMessagesFromHistory converts history to ChatMessage format and appends the current message
func buildChatMessagesFromHistory(history []AIChatHistoryMessage, currentMessage string) []ai.ChatMessage {
	messages := make([]ai.ChatMessage, 0, len(history)+1)

	// Add history messages
	for _, msg := range history {
		messages = append(messages, ai.ChatMessage{
			Role:    msg.Role,
			Content: msg.Content,
		})
	}

	// Add current message
	messages = append(messages, ai.ChatMessage{
		Role:    "user",
		Content: currentMessage,
	})

	return messages
}

// handleDocsScopedChat processes a docs-scoped chat request
// Returns the response message, citations, token counts, and any error
func (s *Server) handleDocsScopedChat(
	ctx context.Context,
	geminiClient *ai.RetryableGeminiClient,
	embeddingClient *ai.RetryableEmbeddingClient,
	message string,
	history []AIChatHistoryMessage,
) (string, []DocCitation, int, int, error) {
	// Search for relevant documentation chunks
	chunks, err := s.executeDocsSearch(ctx, embeddingClient, message, 5)
	if err != nil {
		return "", nil, 0, 0, fmt.Errorf("docs search failed: %w", err)
	}

	// Handle no results
	if len(chunks) == 0 {
		return docsNoResultsMessage, nil, 0, 0, nil
	}

	// Build citations from chunks
	citations := buildDocCitations(chunks)

	// Format chunks for LLM context
	docsContext := formatDocChunksForLLM(chunks)

	// Build the user message with documentation context
	contextualMessage := fmt.Sprintf("%s\n\nUser Question: %s", docsContext, message)

	// Build messages from conversation history + current message with context
	messages := buildChatMessagesFromHistory(history, contextualMessage)

	// Chat with Gemini (no tools needed for docs chat)
	chatCtx, chatCancel := context.WithTimeout(ctx, 30*time.Second)
	defer chatCancel()

	result, err := geminiClient.Chat(chatCtx, docsSystemPrompt, messages)
	if err != nil {
		return "", nil, 0, 0, fmt.Errorf("LLM chat failed: %w", err)
	}

	return result.Response, citations, result.PromptTokens, result.CompletionTokens, nil
}

// handleDocsScopedChatRequest handles the HTTP request for docs-scoped chat
func (s *Server) handleDocsScopedChatRequest(w http.ResponseWriter, r *http.Request, message string, history []AIChatHistoryMessage) {
	ctx := r.Context()

	// Get Gemini client
	geminiClient, err := getGeminiClient()
	if err != nil {
		s.logger.Error("failed to initialize Gemini client", "error", err)
		s.errorResponseWithCode(w, http.StatusServiceUnavailable, "AI assistant temporarily unavailable", "AI_UNAVAILABLE")
		return
	}
	if geminiClient == nil {
		s.errorResponseWithCode(w, http.StatusServiceUnavailable, "AI assistant not configured", "AI_UNAVAILABLE")
		return
	}

	// Get embedding client
	embeddingClient, err := getEmbeddingClient()
	if err != nil {
		s.logger.Error("failed to initialize embedding client", "error", err)
		s.errorResponseWithCode(w, http.StatusServiceUnavailable, "AI search temporarily unavailable", "AI_UNAVAILABLE")
		return
	}
	if embeddingClient == nil {
		s.errorResponseWithCode(w, http.StatusServiceUnavailable, "AI search not configured", "AI_UNAVAILABLE")
		return
	}

	// Set request timeout (30 seconds for docs chat per NFR3)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	// Execute docs-scoped chat
	responseMessage, citations, promptTokens, completionTokens, err := s.handleDocsScopedChat(
		ctx,
		geminiClient,
		embeddingClient,
		message,
		history,
	)
	if err != nil {
		// Check for timeout
		if ctx.Err() == context.DeadlineExceeded {
			s.logger.Error("docs chat timeout", "error", err)
			s.errorResponseWithCode(w, http.StatusGatewayTimeout, "Request timed out", "TIMEOUT")
			return
		}

		s.logger.Error("docs chat failed", "error", err)
		s.errorResponseWithCode(w, http.StatusServiceUnavailable, "AI assistant temporarily unavailable", "AI_UNAVAILABLE")
		return
	}

	s.logger.Info("docs chat completed",
		"message_length", len(message),
		"citations", len(citations),
		"prompt_tokens", promptTokens,
		"total_tokens", promptTokens+completionTokens)

	// Build response
	response := AIChatResponse{
		Message:      responseMessage,
		Sources:      []AIChatSource{}, // Empty for docs scope
		DocCitations: citations,
		PromptTokens: promptTokens,
		TotalTokens:  promptTokens + completionTokens,
	}

	s.jsonResponse(w, http.StatusOK, response)
}

type docsStreamErrorPayload struct {
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
}

func sendDocsStreamError(sse *SSEWriter, message string, code string) {
	payload := docsStreamErrorPayload{
		Message: message,
		Code:    code,
	}
	data, err := json.Marshal(payload)
	if err != nil {
		_ = sse.SendError(message)
		return
	}
	_ = sse.SendEvent(SSEEvent{
		Type:    "error",
		Content: string(data),
	})
}

// handleDocsScopedChatStream streams docs-scoped chat responses over SSE.
func (s *Server) handleDocsScopedChatStream(w http.ResponseWriter, r *http.Request, message string, history []AIChatHistoryMessage) {
	ctx := r.Context()

	sse, err := NewSSEWriter(w)
	if err != nil {
		s.logger.Error("SSE not supported", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Streaming not supported")
		return
	}

	// Get Gemini client
	geminiClient, err := getGeminiClient()
	if err != nil {
		s.logger.Error("failed to initialize Gemini client", "error", err)
		sendDocsStreamError(sse, "AI assistant temporarily unavailable", "AI_UNAVAILABLE")
		return
	}
	if geminiClient == nil {
		sendDocsStreamError(sse, "AI assistant not configured", "AI_UNAVAILABLE")
		return
	}

	// Get embedding client
	embeddingClient, err := getEmbeddingClient()
	if err != nil {
		s.logger.Error("failed to initialize embedding client", "error", err)
		sendDocsStreamError(sse, "AI search temporarily unavailable", "AI_UNAVAILABLE")
		return
	}
	if embeddingClient == nil {
		sendDocsStreamError(sse, "AI search not configured", "AI_UNAVAILABLE")
		return
	}

	if err := sse.SendEvent(SSEEvent{Type: "status", Status: "thinking"}); err != nil {
		s.logger.Error("failed to send thinking event", "error", err)
		return
	}

	// Set request timeout (30 seconds for docs chat per NFR3)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	responseMessage, citations, promptTokens, completionTokens, err := s.handleDocsScopedChat(
		ctx,
		geminiClient,
		embeddingClient,
		message,
		history,
	)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			s.logger.Error("docs chat timeout", "error", err)
			sendDocsStreamError(sse, "Request timed out", "TIMEOUT")
			return
		}

		s.logger.Error("docs chat failed", "error", err)
		sendDocsStreamError(sse, "AI assistant temporarily unavailable", "AI_UNAVAILABLE")
		return
	}

	s.logger.Info("docs chat stream completed",
		"message_length", len(message),
		"citations", len(citations),
		"prompt_tokens", promptTokens,
		"total_tokens", promptTokens+completionTokens)

	if err := sse.SendEvent(SSEEvent{Type: "response", Content: responseMessage}); err != nil {
		s.logger.Error("failed to send response event", "error", err)
		return
	}

	if len(citations) > 0 {
		citationsJSON, err := json.Marshal(citations)
		if err != nil {
			s.logger.Error("failed to marshal doc citations", "error", err)
			return
		}
		if err := sse.SendEvent(SSEEvent{Type: "doc_citations", Content: string(citationsJSON)}); err != nil {
			s.logger.Error("failed to send doc citations event", "error", err)
			return
		}
	}
}
