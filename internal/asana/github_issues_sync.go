package asana

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// GithubIssuesSyncer handles syncing GitHub issues from a specific Asana project
type GithubIssuesSyncer struct {
	client            *Client
	queries           db.Querier
	logger            *slog.Logger
	companyNameToID   map[string]pgtype.UUID
	companyIDToName   map[string]string
	customersFieldGID string
}

// NewGithubIssuesSyncer creates a new GitHub issues syncer
// Note: The client should be configured with the GitHub issues project ID
func NewGithubIssuesSyncer(client *Client, queries db.Querier, logger *slog.Logger) *GithubIssuesSyncer {
	return &GithubIssuesSyncer{
		client:  client,
		queries: queries,
		logger:  logger,
	}
}

// GithubIssuesSyncResult contains the results of a GitHub issues sync
type GithubIssuesSyncResult struct {
	IssuesPulled   int
	IssuesLinked   int
	IssuesSkipped  int // Tasks skipped because they don't have a Customers value
	CommentsSynced int
	Errors         int
}

// Sync pulls GitHub issues from Asana and stores them locally
func (s *GithubIssuesSyncer) Sync(ctx context.Context) (*GithubIssuesSyncResult, error) {
	result := &GithubIssuesSyncResult{}

	// Build company lookup tables
	if err := s.buildCompanyLookup(ctx); err != nil {
		return nil, fmt.Errorf("building company lookup: %w", err)
	}

	// Find the "Customers" custom field in this project
	if err := s.findCustomersField(ctx); err != nil {
		return nil, fmt.Errorf("finding Customers field: %w", err)
	}

	s.logger.Info("pulling GitHub issues from Asana project", "projectId", s.client.GetProjectID())

	// Fetch all tasks from the GitHub issues project
	tasks, err := s.client.ListTasks(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing tasks: %w", err)
	}

	s.logger.Info("fetched tasks from Asana GitHub issues project", "count", len(tasks))

	for _, task := range tasks {
		if err := s.upsertGithubIssue(ctx, task, result); err != nil {
			s.logger.Error("failed to upsert GitHub issue", "gid", task.GID, "name", task.Name, "error", err)
			result.Errors++
			continue
		}
	}

	// Determine if there was a sync error
	var syncErr error
	if result.Errors > 0 {
		syncErr = fmt.Errorf("%d errors during sync", result.Errors)
	}

	// Update sync cursor with status
	if err := s.updateSyncCursor(ctx, result.IssuesPulled, syncErr); err != nil {
		s.logger.Error("failed to update sync cursor", "error", err)
	}

	s.logger.Info("GitHub issues sync complete",
		"pulled", result.IssuesPulled,
		"linked", result.IssuesLinked,
		"skipped", result.IssuesSkipped,
		"comments", result.CommentsSynced,
		"errors", result.Errors)

	return result, nil
}

func (s *GithubIssuesSyncer) buildCompanyLookup(ctx context.Context) error {
	companies, err := s.queries.ListCompanyNameToID(ctx)
	if err != nil {
		return fmt.Errorf("listing companies: %w", err)
	}

	s.companyNameToID = make(map[string]pgtype.UUID)
	s.companyIDToName = make(map[string]string)

	for _, c := range companies {
		if c.Name.Valid && c.Name.String != "" {
			// Store with lowercase key for case-insensitive matching
			// Truncate to Asana's 52 character field limit for matching
			truncatedName := truncateForAsana(c.Name.String)
			s.companyNameToID[strings.ToLower(truncatedName)] = c.ID
			s.companyIDToName[formatUUID(c.ID)] = c.Name.String
		}
	}

	s.logger.Info("loaded company lookup for GitHub issues sync", "count", len(s.companyNameToID))
	return nil
}

func (s *GithubIssuesSyncer) findCustomersField(ctx context.Context) error {
	field, err := s.client.FindCustomFieldByName(ctx, "Customers")
	if err != nil {
		return err
	}

	s.customersFieldGID = field.GID
	s.logger.Info("found Customers custom field for GitHub issues", "gid", field.GID, "type", field.ResourceSubtype)
	return nil
}

// CustomFieldValue represents a parsed custom field value for JSONB storage
type CustomFieldValue struct {
	GID          string      `json:"gid"`
	Name         string      `json:"name"`
	Type         string      `json:"type"`
	Value        interface{} `json:"value"`
	DisplayValue string      `json:"display_value,omitempty"`
}

// extractCustomFields parses all custom fields into a map for JSONB storage
func (s *GithubIssuesSyncer) extractCustomFields(task Task) map[string]CustomFieldValue {
	customFields := make(map[string]CustomFieldValue)

	for _, cf := range task.CustomFields {
		cfv := CustomFieldValue{
			GID:          cf.GID,
			Name:         cf.Name,
			Type:         cf.ResourceSubtype,
			DisplayValue: cf.DisplayValue,
		}

		// Extract the value based on field type
		switch cf.ResourceSubtype {
		case "text":
			cfv.Value = cf.TextValue
		case "number":
			if cf.NumberValue != nil {
				cfv.Value = *cf.NumberValue
			}
		case "enum":
			if cf.EnumValue != nil {
				cfv.Value = map[string]string{
					"gid":  cf.EnumValue.GID,
					"name": cf.EnumValue.Name,
				}
			}
		case "multi_enum":
			var values []map[string]string
			for _, ev := range cf.MultiEnumValues {
				values = append(values, map[string]string{
					"gid":  ev.GID,
					"name": ev.Name,
				})
			}
			cfv.Value = values
		default:
			// For other types, use display value
			cfv.Value = cf.DisplayValue
		}

		// Use sanitized field name as key (lowercase, spaces to underscores)
		key := strings.ToLower(strings.ReplaceAll(cf.Name, " ", "_"))
		customFields[key] = cfv
	}

	return customFields
}

func (s *GithubIssuesSyncer) upsertGithubIssue(ctx context.Context, task Task, result *GithubIssuesSyncResult) error {
	// Fetch stories/comments for this task to get the last comment timestamp
	var lastCommentAt pgtype.Timestamptz
	stories, err := s.client.GetTaskStories(ctx, task.GID)
	if err != nil {
		s.logger.Warn("failed to fetch stories for task", "gid", task.GID, "error", err)
		// Continue without last_comment_at - non-fatal error
	} else if len(stories) > 0 {
		// Stories are returned in chronological order, so the last one is the most recent comment
		lastComment := stories[len(stories)-1]
		lastCommentAt = pgtype.Timestamptz{Time: lastComment.CreatedAt, Valid: true}
	}

	// Find company from Customers custom field - REQUIRED for GitHub issues
	var companyID pgtype.UUID
	var companyName string
	var hasCustomerValue bool

	if s.customersFieldGID != "" {
		for _, cf := range task.CustomFields {
			if cf.GID == s.customersFieldGID {
				// Handle multi-enum (multi-select) field
				if len(cf.MultiEnumValues) > 0 {
					hasCustomerValue = true
					// Use the first customer for now
					customerName := cf.MultiEnumValues[0].Name
					// Truncate to Asana's 52 character field limit for matching
					if id, ok := s.companyNameToID[strings.ToLower(truncateForAsana(customerName))]; ok {
						companyID = id
						companyName = customerName
						result.IssuesLinked++
					} else {
						companyName = customerName // Store name even if not linked
					}
				}
				// Handle single enum field
				if cf.EnumValue != nil && cf.EnumValue.Name != "" {
					hasCustomerValue = true
					customerName := cf.EnumValue.Name
					// Truncate to Asana's 52 character field limit for matching
					if id, ok := s.companyNameToID[strings.ToLower(truncateForAsana(customerName))]; ok {
						companyID = id
						companyName = customerName
						result.IssuesLinked++
					} else {
						companyName = customerName
					}
				}
				// Handle text field
				if cf.TextValue != "" {
					hasCustomerValue = true
					customerName := cf.TextValue
					// Truncate to Asana's 52 character field limit for matching
					if id, ok := s.companyNameToID[strings.ToLower(truncateForAsana(customerName))]; ok {
						companyID = id
						companyName = customerName
						result.IssuesLinked++
					} else {
						companyName = customerName
					}
				}
				break
			}
		}
	}

	// Skip tasks that don't have a Customers value
	if !hasCustomerValue {
		s.logger.Debug("skipping task without Customers value", "gid", task.GID, "name", task.Name)
		result.IssuesSkipped++
		return nil
	}

	// Parse due date
	var dueOn pgtype.Date
	if task.DueOn != "" {
		if t, err := time.Parse("2006-01-02", task.DueOn); err == nil {
			dueOn = pgtype.Date{Time: t, Valid: true}
		}
	}

	// Parse completed_at
	var completedAt pgtype.Timestamptz
	if task.CompletedAt != nil {
		completedAt = pgtype.Timestamptz{Time: *task.CompletedAt, Valid: true}
	}

	// Get assignee info
	var assigneeGID, assigneeName pgtype.Text
	if task.Assignee != nil {
		assigneeGID = pgtype.Text{String: task.Assignee.GID, Valid: true}
		assigneeName = pgtype.Text{String: task.Assignee.Name, Valid: true}
	}

	// Collect tag names
	var tags []string
	for _, tag := range task.Tags {
		tags = append(tags, tag.Name)
	}

	// Extract all custom fields into JSONB
	customFields := s.extractCustomFields(task)
	customFieldsJSON, err := json.Marshal(customFields)
	if err != nil {
		customFieldsJSON = []byte("{}")
	}

	// Marshal raw JSON
	rawJSON, _ := json.Marshal(task)

	// Upsert the GitHub issue
	params := db.UpsertGithubIssueParams{
		AsanaGid:        task.GID,
		AsanaProjectID:  pgtype.Text{String: s.client.GetProjectID(), Valid: true},
		Name:            task.Name,
		Notes:           pgtype.Text{String: task.Notes, Valid: task.Notes != ""},
		Completed:       pgtype.Bool{Bool: task.Completed, Valid: true},
		CompletedAt:     completedAt,
		DueOn:           dueOn,
		AsanaCreatedAt:  pgtype.Timestamptz{Time: task.CreatedAt, Valid: true},
		AsanaModifiedAt: pgtype.Timestamptz{Time: task.ModifiedAt, Valid: true},
		LastCommentAt:   lastCommentAt,
		AssigneeGid:     assigneeGID,
		AssigneeName:    assigneeName,
		CompanyID:       companyID,
		CompanyName:     pgtype.Text{String: companyName, Valid: companyName != ""},
		Tags:            tags,
		CustomFields:    customFieldsJSON,
		Raw:             rawJSON,
	}

	issue, err := s.queries.UpsertGithubIssue(ctx, params)
	if err != nil {
		return fmt.Errorf("upserting GitHub issue: %w", err)
	}

	// Sync comments for this issue (stories were already fetched above)
	if err := s.syncGithubIssueComments(ctx, stories, issue.ID, result); err != nil {
		s.logger.Warn("failed to sync comments for GitHub issue", "gid", task.GID, "error", err)
		// Continue - comment sync failure is non-fatal
	}

	s.logger.Debug("upserted GitHub issue", "gid", task.GID, "name", task.Name, "company", companyName)
	result.IssuesPulled++
	return nil
}

func (s *GithubIssuesSyncer) syncGithubIssueComments(ctx context.Context, stories []Story, issueID pgtype.UUID, result *GithubIssuesSyncResult) error {
	for _, story := range stories {
		var authorGID, authorName string
		if story.CreatedBy != nil {
			authorGID = story.CreatedBy.GID
			authorName = story.CreatedBy.Name
		}

		_, err := s.queries.UpsertGithubIssueComment(ctx, db.UpsertGithubIssueCommentParams{
			GithubIssueID:  issueID,
			AsanaGid:       story.GID,
			AuthorGid:      pgtype.Text{String: authorGID, Valid: authorGID != ""},
			AuthorName:     pgtype.Text{String: authorName, Valid: authorName != ""},
			Text:           pgtype.Text{String: story.Text, Valid: story.Text != ""},
			HtmlText:       pgtype.Text{String: story.HTMLText, Valid: story.HTMLText != ""},
			CreatedAtAsana: pgtype.Timestamptz{Time: story.CreatedAt, Valid: !story.CreatedAt.IsZero()},
		})
		if err != nil {
			s.logger.Warn("failed to upsert GitHub issue comment", "story_gid", story.GID, "error", err)
			continue
		}
		result.CommentsSynced++
	}

	return nil
}

func (s *GithubIssuesSyncer) updateSyncCursor(ctx context.Context, recordsSynced int, syncErr error) error {
	// Get actual count from database instead of using incremental count
	// This avoids the cumulative counter issue since GitHub issues does a full sync
	actualCount, err := s.queries.CountGithubIssues(ctx)
	if err != nil {
		actualCount = int64(recordsSynced) // Fallback to processed count
	}

	status := "success"
	var errorMessage pgtype.Text
	if syncErr != nil {
		status = "failed"
		errorMessage = pgtype.Text{String: syncErr.Error(), Valid: true}
	}

	_, err = s.queries.SetSyncCursor(ctx, db.SetSyncCursorParams{
		ObjectName: "GithubIssue",
		LastModifiedCursor: pgtype.Timestamptz{
			Time:  time.Now(),
			Valid: true,
		},
		LastSyncAt: pgtype.Timestamptz{
			Time:  time.Now(),
			Valid: true,
		},
		RecordsSynced: actualCount,
		Status:        status,
		ErrorMessage:  errorMessage,
	})
	return err
}
