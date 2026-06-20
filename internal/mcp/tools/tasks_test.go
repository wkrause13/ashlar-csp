package tools

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type mockTaskQuerier struct {
	db.Querier
	createFn func(ctx context.Context, arg db.CreateTaskWithAssigneeParams) (db.Task, error)
	getFn    func(ctx context.Context, id pgtype.UUID) (db.Task, error)
	updateFn func(ctx context.Context, arg db.UpdateTaskFieldsParams) (db.Task, error)
	deleteFn func(ctx context.Context, id pgtype.UUID) error
}

func (m *mockTaskQuerier) CreateTaskWithAssignee(ctx context.Context, arg db.CreateTaskWithAssigneeParams) (db.Task, error) {
	return m.createFn(ctx, arg)
}
func (m *mockTaskQuerier) GetTaskByID(ctx context.Context, id pgtype.UUID) (db.Task, error) {
	return m.getFn(ctx, id)
}
func (m *mockTaskQuerier) UpdateTaskFields(ctx context.Context, arg db.UpdateTaskFieldsParams) (db.Task, error) {
	return m.updateFn(ctx, arg)
}
func (m *mockTaskQuerier) DeleteTask(ctx context.Context, id pgtype.UUID) error {
	return m.deleteFn(ctx, id)
}

func TestCreateTaskHandler_Validation(t *testing.T) {
	h := NewCreateTaskHandler(&mockTaskQuerier{}, nil)

	t.Run("missing company_id", func(t *testing.T) {
		res, _ := h.Execute(context.Background(), &CreateTaskInput{Action: "Do thing"})
		if !res.IsError || res.Error != "company_id is required" {
			t.Fatalf("unexpected: %#v", res)
		}
	})

	t.Run("missing action", func(t *testing.T) {
		res, _ := h.Execute(context.Background(), &CreateTaskInput{CompanyID: "00000000-0000-0000-0000-000000000001"})
		if !res.IsError || res.Error != "action is required" {
			t.Fatalf("unexpected: %#v", res)
		}
	})

	t.Run("invalid priority", func(t *testing.T) {
		bad := "extreme"
		res, _ := h.Execute(context.Background(), &CreateTaskInput{
			CompanyID: "00000000-0000-0000-0000-000000000001",
			Action:    "Do thing",
			Priority:  &bad,
		})
		if !res.IsError || res.Error != "invalid priority: must be low, medium, or high" {
			t.Fatalf("unexpected: %#v", res)
		}
	})

	t.Run("invalid status", func(t *testing.T) {
		bad := "done"
		res, _ := h.Execute(context.Background(), &CreateTaskInput{
			CompanyID: "00000000-0000-0000-0000-000000000001",
			Action:    "Do thing",
			Status:    &bad,
		})
		if !res.IsError || res.Error != "invalid status: must be pending, in_progress, or complete" {
			t.Fatalf("unexpected: %#v", res)
		}
	})

	t.Run("invalid due_date", func(t *testing.T) {
		bad := "tomorrow"
		res, _ := h.Execute(context.Background(), &CreateTaskInput{
			CompanyID: "00000000-0000-0000-0000-000000000001",
			Action:    "Do thing",
			DueDate:   &bad,
		})
		if !res.IsError || res.Error != "invalid due_date: must be YYYY-MM-DD or RFC3339" {
			t.Fatalf("unexpected: %#v", res)
		}
	})

	t.Run("both assignees set", func(t *testing.T) {
		internal := "00000000-0000-0000-0000-00000000aaaa"
		external := "Someone Else"
		res, _ := h.Execute(context.Background(), &CreateTaskInput{
			CompanyID:        "00000000-0000-0000-0000-000000000001",
			Action:           "Do thing",
			AssigneeID:       &internal,
			ExternalAssignee: &external,
		})
		if !res.IsError || res.Error != "set either assignee_id or external_assignee, not both" {
			t.Fatalf("unexpected: %#v", res)
		}
	})
}

func TestCreateTaskHandler_Success(t *testing.T) {
	companyID := mustUUID(t, "00000000-0000-0000-0000-000000000001")
	userID := mustUUID(t, "00000000-0000-0000-0000-00000000aaaa")
	taskID := mustUUID(t, "00000000-0000-0000-0000-00000000bbbb")

	var captured db.CreateTaskWithAssigneeParams
	queries := &mockTaskQuerier{
		createFn: func(ctx context.Context, arg db.CreateTaskWithAssigneeParams) (db.Task, error) {
			captured = arg
			return db.Task{
				ID:            taskID,
				Source:        "local",
				SourceID:      "abc",
				CompanyID:     arg.CompanyID,
				Action:        arg.Action,
				Status:        arg.Status,
				Priority:      arg.Priority,
				Description:   arg.Description,
				DueDate:       arg.DueDate,
				AssigneeID:    arg.AssigneeID,
				OwnerSourceID: arg.OwnerSourceID,
			}, nil
		},
	}
	h := NewCreateTaskHandler(queries, nil)
	h.SetUserContext(userID, "user@example.com")

	desc := "More details"
	due := "2026-06-15"
	res, _ := h.Execute(context.Background(), &CreateTaskInput{
		CompanyID:   "00000000-0000-0000-0000-000000000001",
		Action:      "Follow up on PoC",
		Description: &desc,
		DueDate:     &due,
	})
	if res.IsError {
		t.Fatalf("expected success, got error: %s", res.Error)
	}

	if !captured.CompanyID.Valid || captured.CompanyID != companyID {
		t.Errorf("CompanyID not propagated: %v", captured.CompanyID)
	}
	if captured.Action.String != "Follow up on PoC" {
		t.Errorf("Action mismatch: %q", captured.Action.String)
	}
	if captured.Status.String != "pending" {
		t.Errorf("expected default status pending, got %q", captured.Status.String)
	}
	if captured.Priority.String != "medium" {
		t.Errorf("expected default priority medium, got %q", captured.Priority.String)
	}
	if captured.OwnerSourceID.String != "user@example.com" {
		t.Errorf("expected owner_source_id from identity, got %q", captured.OwnerSourceID.String)
	}
	if captured.AssigneeID != userID {
		t.Errorf("expected default assignee from identity")
	}
	if !captured.DueDate.Valid {
		t.Errorf("expected due_date set")
	}

	out, ok := res.Data.(*CreateTaskOutput)
	if !ok {
		t.Fatalf("unexpected result data type: %T", res.Data)
	}
	if out.Task.ID != uuidToString(taskID) {
		t.Errorf("output task ID mismatch")
	}
}

func TestUpdateTaskHandler_Validation(t *testing.T) {
	h := NewUpdateTaskHandler(&mockTaskQuerier{}, nil)

	t.Run("missing task_id", func(t *testing.T) {
		res, _ := h.Execute(context.Background(), &UpdateTaskInput{})
		if !res.IsError || res.Error != "task_id is required" {
			t.Fatalf("unexpected: %#v", res)
		}
	})

	t.Run("invalid task_id", func(t *testing.T) {
		res, _ := h.Execute(context.Background(), &UpdateTaskInput{TaskID: "not-a-uuid"})
		if !res.IsError {
			t.Fatalf("expected error, got %#v", res)
		}
	})
}

func TestUpdateTaskHandler_NotFound(t *testing.T) {
	queries := &mockTaskQuerier{
		getFn: func(ctx context.Context, id pgtype.UUID) (db.Task, error) {
			return db.Task{}, pgx.ErrNoRows
		},
	}
	h := NewUpdateTaskHandler(queries, nil)
	res, _ := h.Execute(context.Background(), &UpdateTaskInput{TaskID: "00000000-0000-0000-0000-000000000001"})
	if !res.IsError || res.Error != "task not found" {
		t.Fatalf("unexpected: %#v", res)
	}
}

func TestUpdateTaskHandler_PreservesDescription(t *testing.T) {
	taskID := mustUUID(t, "00000000-0000-0000-0000-000000000001")
	existingDesc := "The original description"

	var captured db.UpdateTaskFieldsParams
	queries := &mockTaskQuerier{
		getFn: func(ctx context.Context, id pgtype.UUID) (db.Task, error) {
			return db.Task{
				ID:          taskID,
				Description: pgtype.Text{String: existingDesc, Valid: true},
			}, nil
		},
		updateFn: func(ctx context.Context, arg db.UpdateTaskFieldsParams) (db.Task, error) {
			captured = arg
			return db.Task{ID: taskID, Description: pgtype.Text{String: arg.Description, Valid: arg.Description != ""}}, nil
		},
	}
	h := NewUpdateTaskHandler(queries, nil)

	newStatus := "in_progress"
	res, _ := h.Execute(context.Background(), &UpdateTaskInput{
		TaskID: "00000000-0000-0000-0000-000000000001",
		Status: &newStatus,
	})
	if res.IsError {
		t.Fatalf("expected success, got: %s", res.Error)
	}
	if captured.Description != existingDesc {
		t.Errorf("expected description preserved as %q, got %q", existingDesc, captured.Description)
	}
	if captured.Status != "in_progress" {
		t.Errorf("expected status in_progress, got %q", captured.Status)
	}
}

func TestUpdateTaskHandler_ClearsDescriptionOnNull(t *testing.T) {
	taskID := mustUUID(t, "00000000-0000-0000-0000-000000000001")

	var captured db.UpdateTaskFieldsParams
	queries := &mockTaskQuerier{
		getFn: func(ctx context.Context, id pgtype.UUID) (db.Task, error) {
			return db.Task{
				ID:          taskID,
				Description: pgtype.Text{String: "old", Valid: true},
			}, nil
		},
		updateFn: func(ctx context.Context, arg db.UpdateTaskFieldsParams) (db.Task, error) {
			captured = arg
			return db.Task{ID: taskID}, nil
		},
	}
	h := NewUpdateTaskHandler(queries, nil)

	res, _ := h.Execute(context.Background(), &UpdateTaskInput{
		TaskID:      "00000000-0000-0000-0000-000000000001",
		Description: NullableString{Set: true, Value: nil},
	})
	if res.IsError {
		t.Fatalf("expected success, got: %s", res.Error)
	}
	if captured.Description != "" {
		t.Errorf("expected description cleared (empty), got %q", captured.Description)
	}
}

func TestUpdateTaskHandler_AssigneeMutualExclusion(t *testing.T) {
	taskID := mustUUID(t, "00000000-0000-0000-0000-000000000001")

	var captured db.UpdateTaskFieldsParams
	queries := &mockTaskQuerier{
		getFn: func(ctx context.Context, id pgtype.UUID) (db.Task, error) {
			return db.Task{ID: taskID}, nil
		},
		updateFn: func(ctx context.Context, arg db.UpdateTaskFieldsParams) (db.Task, error) {
			captured = arg
			return db.Task{ID: taskID}, nil
		},
	}
	h := NewUpdateTaskHandler(queries, nil)

	internal := "00000000-0000-0000-0000-00000000aaaa"
	res, _ := h.Execute(context.Background(), &UpdateTaskInput{
		TaskID:     "00000000-0000-0000-0000-000000000001",
		AssigneeID: NullableString{Set: true, Value: &internal},
	})
	if res.IsError {
		t.Fatalf("expected success, got: %s", res.Error)
	}
	if captured.AssigneeID != internal {
		t.Errorf("expected assignee_id %q, got %q", internal, captured.AssigneeID)
	}
	if captured.ExternalAssignee != updateTaskClearSentinel {
		t.Errorf("expected external_assignee auto-cleared, got %q", captured.ExternalAssignee)
	}
}

func TestUpdateTaskHandler_RejectsBothAssignees(t *testing.T) {
	taskID := mustUUID(t, "00000000-0000-0000-0000-000000000001")
	queries := &mockTaskQuerier{
		getFn: func(ctx context.Context, id pgtype.UUID) (db.Task, error) {
			return db.Task{ID: taskID}, nil
		},
	}
	h := NewUpdateTaskHandler(queries, nil)

	internal := "00000000-0000-0000-0000-00000000aaaa"
	external := "Someone"
	res, _ := h.Execute(context.Background(), &UpdateTaskInput{
		TaskID:           "00000000-0000-0000-0000-000000000001",
		AssigneeID:       NullableString{Set: true, Value: &internal},
		ExternalAssignee: NullableString{Set: true, Value: &external},
	})
	if !res.IsError || res.Error != "set either assignee_id or external_assignee, not both" {
		t.Fatalf("unexpected: %#v", res)
	}
}

func TestUpdateTaskHandler_DueDateClearOnNull(t *testing.T) {
	taskID := mustUUID(t, "00000000-0000-0000-0000-000000000001")

	var captured db.UpdateTaskFieldsParams
	queries := &mockTaskQuerier{
		getFn: func(ctx context.Context, id pgtype.UUID) (db.Task, error) {
			return db.Task{ID: taskID}, nil
		},
		updateFn: func(ctx context.Context, arg db.UpdateTaskFieldsParams) (db.Task, error) {
			captured = arg
			return db.Task{ID: taskID}, nil
		},
	}
	h := NewUpdateTaskHandler(queries, nil)

	res, _ := h.Execute(context.Background(), &UpdateTaskInput{
		TaskID:  "00000000-0000-0000-0000-000000000001",
		DueDate: NullableString{Set: true, Value: nil},
	})
	if res.IsError {
		t.Fatalf("expected success, got: %s", res.Error)
	}
	if captured.DueDate != updateTaskClearSentinel {
		t.Errorf("expected due_date sentinel %q, got %q", updateTaskClearSentinel, captured.DueDate)
	}
}

func TestDeleteTaskHandler(t *testing.T) {
	taskID := mustUUID(t, "00000000-0000-0000-0000-000000000001")

	t.Run("missing task_id", func(t *testing.T) {
		h := NewDeleteTaskHandler(&mockTaskQuerier{}, nil)
		res, _ := h.Execute(context.Background(), &DeleteTaskInput{})
		if !res.IsError || res.Error != "task_id is required" {
			t.Fatalf("unexpected: %#v", res)
		}
	})

	t.Run("not found", func(t *testing.T) {
		queries := &mockTaskQuerier{
			getFn: func(ctx context.Context, id pgtype.UUID) (db.Task, error) {
				return db.Task{}, pgx.ErrNoRows
			},
		}
		h := NewDeleteTaskHandler(queries, nil)
		res, _ := h.Execute(context.Background(), &DeleteTaskInput{TaskID: "00000000-0000-0000-0000-000000000001"})
		if !res.IsError || res.Error != "task not found" {
			t.Fatalf("unexpected: %#v", res)
		}
	})

	t.Run("success", func(t *testing.T) {
		var deleted pgtype.UUID
		queries := &mockTaskQuerier{
			getFn: func(ctx context.Context, id pgtype.UUID) (db.Task, error) {
				return db.Task{ID: taskID, AsanaGid: pgtype.Text{String: "ASANA-123", Valid: true}}, nil
			},
			deleteFn: func(ctx context.Context, id pgtype.UUID) error {
				deleted = id
				return nil
			},
		}
		h := NewDeleteTaskHandler(queries, nil)
		res, _ := h.Execute(context.Background(), &DeleteTaskInput{TaskID: "00000000-0000-0000-0000-000000000001"})
		if res.IsError {
			t.Fatalf("expected success, got: %s", res.Error)
		}
		if deleted != taskID {
			t.Errorf("expected delete called with task ID")
		}
		out, ok := res.Data.(*DeleteTaskOutput)
		if !ok {
			t.Fatalf("unexpected result data type: %T", res.Data)
		}
		if !out.Deleted {
			t.Errorf("expected Deleted=true")
		}
		if out.AsanaGid != "ASANA-123" {
			t.Errorf("expected asana_gid surfaced, got %q", out.AsanaGid)
		}
	})

	t.Run("delete error", func(t *testing.T) {
		queries := &mockTaskQuerier{
			getFn: func(ctx context.Context, id pgtype.UUID) (db.Task, error) {
				return db.Task{ID: taskID}, nil
			},
			deleteFn: func(ctx context.Context, id pgtype.UUID) error {
				return errors.New("boom")
			},
		}
		h := NewDeleteTaskHandler(queries, nil)
		res, _ := h.Execute(context.Background(), &DeleteTaskInput{TaskID: "00000000-0000-0000-0000-000000000001"})
		if !res.IsError {
			t.Fatalf("expected error result")
		}
	})
}
