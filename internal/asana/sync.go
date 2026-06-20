package asana

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/ai/summarizers"
	"github.com/solo-io/customer360/internal/db"
)

// gongCallIDPattern matches Gong call URLs in task descriptions
// Example: https://us-2380.app.gong.io/call?id=8084889626191514122
var gongCallIDPattern = regexp.MustCompile(`gong\.io/call\?id=(\d+)`)

// Syncer handles syncing Asana tasks to/from the database
type Syncer struct {
	client            *Client
	queries           db.Querier
	logger            *slog.Logger
	companyNameToID   map[string]pgtype.UUID
	companyIDToName   map[string]string
	customersFieldGID string
	// External Assignee custom field
	externalAssigneeFieldGID string
	// User lookup for assignee matching
	userEmailToGID map[string]string
	userNameToGID  map[string]string
}

// NewSyncer creates a new Asana syncer
func NewSyncer(client *Client, queries db.Querier, logger *slog.Logger) *Syncer {
	return &Syncer{
		client:  client,
		queries: queries,
		logger:  logger,
	}
}

// SyncResult contains the results of a sync operation
type SyncResult struct {
	TasksPulled    int
	TasksPushed    int
	TasksCreated   int
	TasksUpdated   int
	TasksLinked    int
	CommentsSynced int
	Errors         int
}

// Sync performs bidirectional sync (pull then push)
func (s *Syncer) Sync(ctx context.Context) (*SyncResult, error) {
	result := &SyncResult{}

	// Build company lookup tables
	if err := s.buildCompanyLookup(ctx); err != nil {
		return nil, fmt.Errorf("building company lookup: %w", err)
	}

	// Build user lookup for assignee matching
	if err := s.buildUserLookup(ctx); err != nil {
		s.logger.Warn("could not build user lookup", "error", err)
		// Continue without assignee matching
	}

	// Find the "Customers" custom field
	if err := s.findCustomersField(ctx); err != nil {
		s.logger.Warn("could not find Customers custom field", "error", err)
		// Continue without company linking
	}

	// Find the "External Assignee" custom field
	if err := s.findExternalAssigneeField(ctx); err != nil {
		s.logger.Warn("could not find External Assignee custom field", "error", err)
		// Continue without external assignee sync
	}

	// Pull from Asana first
	pullResult, err := s.Pull(ctx)
	if err != nil {
		s.logger.Error("pull from Asana failed", "error", err)
	} else {
		result.TasksPulled = pullResult.TasksPulled
		result.TasksLinked = pullResult.TasksLinked
		result.Errors += pullResult.Errors
	}

	// Then push local changes
	pushResult, err := s.Push(ctx)
	if err != nil {
		s.logger.Error("push to Asana failed", "error", err)
	} else {
		result.TasksPushed = pushResult.TasksPushed
		result.TasksCreated = pushResult.TasksCreated
		result.TasksUpdated = pushResult.TasksUpdated
		result.Errors += pushResult.Errors
	}

	return result, nil
}

// Pull fetches tasks from Asana and stores them locally
func (s *Syncer) Pull(ctx context.Context) (*SyncResult, error) {
	s.logger.Info("pulling tasks from Asana")
	result := &SyncResult{}

	// Check for previous sync to determine if we should do incremental
	var lastSyncTime time.Time
	cursor, err := s.queries.GetSyncCursor(ctx, "AsanaTask")
	if err == nil && cursor.LastSyncAt.Valid {
		lastSyncTime = cursor.LastSyncAt.Time
		s.logger.Info("found previous sync, using incremental mode",
			"lastSync", lastSyncTime.Format(time.RFC3339))
	} else {
		s.logger.Info("no previous sync found, performing full sync")
	}

	// Fetch tasks (incremental or full)
	var tasks []Task
	if !lastSyncTime.IsZero() {
		tasks, err = s.client.ListTasksModifiedSince(ctx, lastSyncTime)
	} else {
		tasks, err = s.client.ListTasks(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("listing tasks: %w", err)
	}

	s.logger.Info("fetched tasks from Asana", "count", len(tasks), "incremental", !lastSyncTime.IsZero())

	for _, task := range tasks {
		taskID, err := s.upsertTask(ctx, task, result)
		if err != nil {
			s.logger.Error("failed to upsert task", "gid", task.GID, "name", task.Name, "error", err)
			result.Errors++
			continue
		}
		result.TasksPulled++

		// Sync comments for this task
		if err := s.syncTaskComments(ctx, task.GID, taskID, result); err != nil {
			s.logger.Warn("failed to sync comments", "task_gid", task.GID, "error", err)
		}
	}

	// Determine if there was a sync error (any errors during processing)
	var syncErr error
	if result.Errors > 0 {
		syncErr = fmt.Errorf("%d errors during sync", result.Errors)
	}

	// Update sync cursor with status
	if err := s.updateSyncCursor(ctx, result.TasksPulled, syncErr); err != nil {
		s.logger.Error("failed to update sync cursor", "error", err)
	}

	s.logger.Info("pull complete",
		"pulled", result.TasksPulled,
		"linked", result.TasksLinked,
		"errors", result.Errors)

	return result, nil
}

// Push sends local task changes to Asana
func (s *Syncer) Push(ctx context.Context) (*SyncResult, error) {
	s.logger.Info("pushing local changes to Asana")
	result := &SyncResult{}

	// Get tasks with local changes
	tasks, err := s.queries.GetTasksWithLocalChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting tasks with local changes: %w", err)
	}

	if len(tasks) == 0 {
		s.logger.Info("no local changes to push")
		return result, nil
	}

	s.logger.Info("found tasks with local changes", "count", len(tasks))

	for _, task := range tasks {
		if err := s.pushTask(ctx, task, result); err != nil {
			s.logger.Error("failed to push task", "id", task.ID, "error", err)
			result.Errors++
		} else {
			result.TasksPushed++
		}
	}

	s.logger.Info("push complete",
		"pushed", result.TasksPushed,
		"created", result.TasksCreated,
		"updated", result.TasksUpdated,
		"errors", result.Errors)

	return result, nil
}

func (s *Syncer) buildCompanyLookup(ctx context.Context) error {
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
			lookupKey := strings.ToLower(truncatedName)
			s.companyNameToID[lookupKey] = c.ID
			s.companyIDToName[formatUUID(c.ID)] = c.Name.String
			// Log companies that get truncated for debugging
			if len(c.Name.String) > asanaFieldLimit {
				s.logger.Debug("company name truncated for lookup",
					"original", c.Name.String,
					"lookup_key", lookupKey,
					"original_len", len(c.Name.String))
			}
		}
	}

	s.logger.Info("loaded company lookup", "count", len(s.companyNameToID))
	return nil
}

func (s *Syncer) buildUserLookup(ctx context.Context) error {
	users, err := s.client.ListWorkspaceUsers(ctx)
	if err != nil {
		return fmt.Errorf("listing workspace users: %w", err)
	}

	s.userEmailToGID = make(map[string]string)
	s.userNameToGID = make(map[string]string)

	for _, u := range users {
		if u.Email != "" {
			s.userEmailToGID[strings.ToLower(u.Email)] = u.GID
		}
		if u.Name != "" {
			// Store both full name and normalized versions for matching
			s.userNameToGID[strings.ToLower(u.Name)] = u.GID
		}
	}

	s.logger.Info("loaded user lookup", "count", len(users), "by_email", len(s.userEmailToGID), "by_name", len(s.userNameToGID))
	return nil
}

// resolveAssigneeGID tries to match an assignee string to an Asana user GID
func (s *Syncer) resolveAssigneeGID(assignee string) string {
	if assignee == "" {
		return ""
	}

	lower := strings.ToLower(strings.TrimSpace(assignee))

	// First try exact email match
	if strings.Contains(assignee, "@") {
		if gid, ok := s.userEmailToGID[lower]; ok {
			return gid
		}
	}

	// Try exact name match
	if gid, ok := s.userNameToGID[lower]; ok {
		return gid
	}

	// Try partial name match (first name only, or last name only)
	for name, gid := range s.userNameToGID {
		// Check if assignee is a first or last name of a full name
		nameParts := strings.Fields(name)
		for _, part := range nameParts {
			if part == lower {
				return gid
			}
		}
	}

	return ""
}

// extractAssigneeFromGongSummary tries to find an assignee for a task by:
// 1. Extracting the Gong call ID from the task description
// 2. Looking up the call's AI summary
// 3. Matching the task action to an action item in the summary
// 4. Returning the assignee name from the matched action item
func (s *Syncer) extractAssigneeFromGongSummary(ctx context.Context, taskAction, taskDescription string) string {
	if taskDescription == "" || taskAction == "" {
		return ""
	}

	// Extract Gong call ID from description
	matches := gongCallIDPattern.FindStringSubmatch(taskDescription)
	if len(matches) < 2 {
		return ""
	}
	gongCallID := matches[1]

	// Look up the Gong call
	call, err := s.queries.GetGongCallByGongID(ctx, gongCallID)
	if err != nil {
		s.logger.Debug("could not find Gong call for assignee extraction",
			"gong_call_id", gongCallID,
			"error", err)
		return ""
	}

	// Check if we have an AI summary
	if !call.AiSummary.Valid || call.AiSummary.String == "" {
		return ""
	}

	// Extract action items from the summary
	actionItems := summarizers.ExtractActionItemsFromSummary(call.AiSummary.String)
	if len(actionItems) == 0 {
		return ""
	}

	// Try to match the task action to an action item
	taskActionLower := strings.ToLower(strings.TrimSpace(taskAction))
	for _, item := range actionItems {
		itemDescLower := strings.ToLower(strings.TrimSpace(item.Description))
		// Check for exact match or if one contains the other
		if taskActionLower == itemDescLower ||
			strings.Contains(taskActionLower, itemDescLower) ||
			strings.Contains(itemDescLower, taskActionLower) {
			if item.Assignee != "" {
				s.logger.Debug("found assignee from Gong AI summary",
					"task_action", taskAction,
					"matched_item", item.Description,
					"assignee", item.Assignee)
				return item.Assignee
			}
		}
	}

	return ""
}

func (s *Syncer) findCustomersField(ctx context.Context) error {
	field, err := s.client.FindCustomFieldByName(ctx, "Customers")
	if err != nil {
		return err
	}

	s.customersFieldGID = field.GID
	s.logger.Info("found Customers custom field", "gid", field.GID, "type", field.ResourceSubtype)
	return nil
}

func (s *Syncer) findExternalAssigneeField(ctx context.Context) error {
	field, err := s.client.FindCustomFieldByName(ctx, "External Assignee")
	if err != nil {
		return err
	}

	s.externalAssigneeFieldGID = field.GID
	s.logger.Info("found External Assignee custom field", "gid", field.GID, "type", field.ResourceSubtype)
	return nil
}

func (s *Syncer) upsertTask(ctx context.Context, task Task, result *SyncResult) (pgtype.UUID, error) {
	// Find company from Customers custom field
	var companyID pgtype.UUID
	var companyName string

	// Extract External Assignee from custom field
	var externalAssignee string

	for _, cf := range task.CustomFields {
		// Handle Customers field
		if s.customersFieldGID != "" && cf.GID == s.customersFieldGID {
			// Handle multi-enum (multi-select) field
			if len(cf.MultiEnumValues) > 0 {
				// Use the first customer for now
				customerName := cf.MultiEnumValues[0].Name
				// Truncate to Asana's 52 character field limit for matching
				lookupKey := strings.ToLower(truncateForAsana(customerName))
				if id, ok := s.companyNameToID[lookupKey]; ok {
					companyID = id
					companyName = customerName
					result.TasksLinked++
				} else {
					s.logger.Debug("no company match for Asana customer field",
						"asana_value", customerName,
						"lookup_key", lookupKey,
						"len", len(customerName))
				}
			}
			// Handle single enum field
			if cf.EnumValue != nil && cf.EnumValue.Name != "" {
				customerName := cf.EnumValue.Name
				// Truncate to Asana's 52 character field limit for matching
				lookupKey := strings.ToLower(truncateForAsana(customerName))
				if id, ok := s.companyNameToID[lookupKey]; ok {
					companyID = id
					companyName = customerName
					result.TasksLinked++
				} else {
					s.logger.Debug("no company match for Asana customer field",
						"asana_value", customerName,
						"lookup_key", lookupKey,
						"len", len(customerName))
				}
			}
		}

		// Handle External Assignee field (text field)
		if s.externalAssigneeFieldGID != "" && cf.GID == s.externalAssigneeFieldGID {
			externalAssignee = cf.TextValue
		}
	}

	// Determine status
	status := normalizeAsanaTaskStatus(task.Completed)

	// Parse due date
	var dueDate pgtype.Timestamptz
	if task.DueOn != "" {
		if t, err := time.Parse("2006-01-02", task.DueOn); err == nil {
			dueDate = pgtype.Timestamptz{Time: t, Valid: true}
		}
	}

	// Parse completed_at
	var dateDone pgtype.Timestamptz
	if task.CompletedAt != nil {
		dateDone = pgtype.Timestamptz{Time: *task.CompletedAt, Valid: true}
	}

	// Get assignee name
	var assigneeName string
	if task.Assignee != nil {
		assigneeName = task.Assignee.Name
	}

	// If no Asana assignee, try to extract from Gong AI summary
	// Tasks created from Gong calls have the assignee in the AI summary
	if assigneeName == "" && task.Notes != "" {
		assigneeName = s.extractAssigneeFromGongSummary(ctx, task.Name, task.Notes)
	}

	// Collect tag names
	var tags []string
	for _, tag := range task.Tags {
		tags = append(tags, tag.Name)
	}

	// Marshal raw JSON
	rawJSON, _ := json.Marshal(task)

	// Upsert the task
	params := db.UpsertTaskFromAsanaParams{
		SourceID:          task.GID,
		AsanaLastModified: pgtype.Timestamptz{Time: task.ModifiedAt, Valid: true},
		Raw:               rawJSON,
		CompanyID:         companyID,
		CompanySourceID:   pgtype.Text{String: companyName, Valid: companyName != ""},
		AsanaCreatedDate:  pgtype.Timestamptz{Time: task.CreatedAt, Valid: true},
		Description:       pgtype.Text{String: task.Notes, Valid: task.Notes != ""},
		OwnerSourceID:     pgtype.Text{String: assigneeName, Valid: assigneeName != ""},
		Action:            pgtype.Text{String: task.Name, Valid: task.Name != ""},
		Status:            pgtype.Text{String: status, Valid: true},
		Type:              pgtype.Text{String: "task", Valid: true},
		Archived:          pgtype.Bool{Bool: false, Valid: true},
		DueDate:           dueDate,
		TaskOrEvent:       pgtype.Text{String: "Task", Valid: true},
		DateDone:          dateDone,
		Priority:          pgtype.Text{}, // Priority not directly available in Asana
		Tags:              tags,
		ExternalAssignee:  pgtype.Text{String: externalAssignee, Valid: externalAssignee != ""},
	}

	upsertedTask, err := s.queries.UpsertTaskFromAsana(ctx, params)
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("upserting task: %w", err)
	}

	s.logger.Debug("upserted task", "gid", task.GID, "name", task.Name, "company", companyName)
	return upsertedTask.ID, nil
}

func (s *Syncer) syncTaskComments(ctx context.Context, asanaTaskGID string, taskID pgtype.UUID, result *SyncResult) error {
	stories, err := s.client.GetTaskStories(ctx, asanaTaskGID)
	if err != nil {
		return fmt.Errorf("fetching stories: %w", err)
	}

	for _, story := range stories {
		var authorGID, authorName string
		if story.CreatedBy != nil {
			authorGID = story.CreatedBy.GID
			authorName = story.CreatedBy.Name
		}

		_, err := s.queries.UpsertTaskComment(ctx, db.UpsertTaskCommentParams{
			TaskID:         taskID,
			AsanaGid:       story.GID,
			AuthorGid:      pgtype.Text{String: authorGID, Valid: authorGID != ""},
			AuthorName:     pgtype.Text{String: authorName, Valid: authorName != ""},
			Text:           pgtype.Text{String: story.Text, Valid: story.Text != ""},
			HtmlText:       pgtype.Text{String: story.HTMLText, Valid: story.HTMLText != ""},
			CreatedAtAsana: pgtype.Timestamptz{Time: story.CreatedAt, Valid: !story.CreatedAt.IsZero()},
		})
		if err != nil {
			s.logger.Warn("failed to upsert comment", "story_gid", story.GID, "error", err)
			continue
		}
		result.CommentsSynced++
	}

	return nil
}

func (s *Syncer) pushTask(ctx context.Context, task db.Task, result *SyncResult) error {
	// Build the request
	var req UpdateTaskRequest

	if task.Action.Valid {
		req.Name = task.Action.String
	}
	if task.Description.Valid {
		req.Notes = task.Description.String
	}
	if task.DueDate.Valid {
		req.DueOn = task.DueDate.Time.Format("2006-01-02")
	}
	if task.Status.Valid && isTaskCompleteStatus(task.Status.String) {
		req.Completed = true
	}

	// Resolve assignee - prefer assignee_id (internal user UUID), fallback to owner_source_id (legacy)
	if task.AssigneeID.Valid {
		// Look up user email from assignee_id and resolve to Asana user GID
		user, err := s.queries.GetUserByID(ctx, task.AssigneeID)
		if err == nil {
			assigneeGID := s.resolveAssigneeGID(user.Email)
			if assigneeGID != "" {
				req.Assignee = assigneeGID
				s.logger.Debug("resolved assignee from assignee_id", "email", user.Email, "asana_gid", assigneeGID)
			} else {
				s.logger.Debug("could not resolve assignee_id to Asana user", "email", user.Email)
			}
		} else {
			s.logger.Warn("failed to get user for assignee_id", "assignee_id", task.AssigneeID, "error", err)
		}
	} else if task.OwnerSourceID.Valid && task.OwnerSourceID.String != "" {
		// Fallback to owner_source_id for legacy/Gong-created tasks
		assigneeGID := s.resolveAssigneeGID(task.OwnerSourceID.String)
		if assigneeGID != "" {
			req.Assignee = assigneeGID
			s.logger.Debug("resolved assignee from owner_source_id", "owner_source_id", task.OwnerSourceID.String, "asana_gid", assigneeGID)
		} else {
			s.logger.Debug("could not resolve owner_source_id to Asana user", "owner_source_id", task.OwnerSourceID.String)
		}
	}

	// Initialize custom fields map
	customFields := make(map[string]interface{})

	// Set Customers custom field if we have a company
	if s.customersFieldGID != "" && task.CompanyID.Valid {
		companyName := s.companyIDToName[formatUUID(task.CompanyID)]
		if companyName != "" {
			// Find the enum option GID for this company name
			field, err := s.client.FindCustomFieldByName(ctx, "Customers")
			if err == nil {
				for _, opt := range field.EnumOptions {
					// Compare using truncated names due to Asana's 52 character field limit
					if strings.EqualFold(truncateForAsana(opt.Name), truncateForAsana(companyName)) {
						// For multi_enum, we need to pass an array of GIDs
						if field.ResourceSubtype == "multi_enum" {
							customFields[s.customersFieldGID] = []string{opt.GID}
						} else {
							customFields[s.customersFieldGID] = opt.GID
						}
						break
					}
				}
			}
		}
	}

	// Set External Assignee custom field (text field)
	if s.externalAssigneeFieldGID != "" && task.ExternalAssignee.Valid && task.ExternalAssignee.String != "" {
		customFields[s.externalAssigneeFieldGID] = task.ExternalAssignee.String
	}

	// Only set custom fields if we have any
	if len(customFields) > 0 {
		req.CustomFields = customFields
	}

	// Check if task has Asana GID (update) or not (create)
	if task.AsanaGid.Valid && task.AsanaGid.String != "" {
		// Update existing task
		_, err := s.client.UpdateTask(ctx, task.AsanaGid.String, req)
		if err != nil {
			return fmt.Errorf("updating task in Asana: %w", err)
		}
		result.TasksUpdated++
		s.logger.Debug("updated task in Asana", "gid", task.AsanaGid.String)
	} else {
		// Create new task
		createReq := CreateTaskRequest{
			Name:         req.Name,
			Notes:        req.Notes,
			DueOn:        req.DueOn,
			Completed:    req.Completed,
			Assignee:     req.Assignee,
			Projects:     []string{s.client.GetProjectID()},
			CustomFields: req.CustomFields,
		}

		newTask, err := s.client.CreateTask(ctx, createReq)
		if err != nil {
			return fmt.Errorf("creating task in Asana: %w", err)
		}

		// Update local task with Asana GID
		if err := s.queries.UpdateTaskAsanaGID(ctx, db.UpdateTaskAsanaGIDParams{
			ID:       task.ID,
			AsanaGid: pgtype.Text{String: newTask.GID, Valid: true},
		}); err != nil {
			s.logger.Warn("failed to save asana_gid to task", "id", task.ID, "gid", newTask.GID, "error", err)
		}

		s.logger.Info("created task in Asana", "gid", newTask.GID, "name", newTask.Name)
		result.TasksCreated++
	}

	// Clear local_last_modified after successful push
	if err := s.queries.ClearTaskLocalLastModified(ctx, task.ID); err != nil {
		s.logger.Warn("failed to clear local_last_modified", "id", task.ID, "error", err)
	}

	return nil
}

func (s *Syncer) updateSyncCursor(ctx context.Context, recordsSynced int, syncErr error) error {
	status := "success"
	var errorMessage pgtype.Text
	if syncErr != nil {
		status = "failed"
		errorMessage = pgtype.Text{String: syncErr.Error(), Valid: true}
	}

	_, err := s.queries.UpsertSyncCursor(ctx, db.UpsertSyncCursorParams{
		ObjectName: "AsanaTask",
		LastModifiedCursor: pgtype.Timestamptz{
			Time:  time.Now(),
			Valid: true,
		},
		LastSyncAt: pgtype.Timestamptz{
			Time:  time.Now(),
			Valid: true,
		},
		RecordsSynced: int64(recordsSynced),
		Status:        status,
		ErrorMessage:  errorMessage,
	})
	return err
}

func formatUUID(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		id.Bytes[0:4], id.Bytes[4:6], id.Bytes[6:8], id.Bytes[8:10], id.Bytes[10:16])
}

func normalizeAsanaTaskStatus(completed bool) string {
	if completed {
		// The rest of the app (API queries + frontend filters) uses "complete".
		return "complete"
	}

	return "pending"
}

func isTaskCompleteStatus(status string) bool {
	return status == "complete" || status == "completed"
}

// asanaFieldLimit is the maximum character length for Asana custom field values
const asanaFieldLimit = 52

// truncateForAsana truncates a string to the Asana field limit for matching purposes
// It also trims trailing whitespace since Asana may do the same
func truncateForAsana(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= asanaFieldLimit {
		return s
	}
	return strings.TrimSpace(s[:asanaFieldLimit])
}
