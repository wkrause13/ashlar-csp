package tools

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type mockActivityTypesQuerier struct {
	types []db.ActivityType
	err   error
}

func (m *mockActivityTypesQuerier) ListActivityTypes(ctx context.Context) ([]db.ActivityType, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.types, nil
}

func TestListActivityTypes(t *testing.T) {
	typeID := mustScanUUID(t, "33333333-3333-3333-3333-333333333333")

	handler := NewActivityTypesHandler(&mockActivityTypesQuerier{
		types: []db.ActivityType{
			{
				ID:             typeID,
				Name:           "Executive Sponsor Meeting",
				Description:    pgtype.Text{String: "Quarterly executive alignment", Valid: true},
				DefaultContent: pgtype.Text{String: "Reviewed priorities and blockers", Valid: true},
				CustomFields:   []byte(`[{"name":"followUpOwner","type":"text"}]`),
				Icon:           pgtype.Text{String: "briefcase", Valid: true},
				Color:          pgtype.Text{String: "emerald", Valid: true},
			},
			{
				ID:   mustScanUUID(t, "44444444-4444-4444-4444-444444444444"),
				Name: "Checkpoint",
			},
		},
	}, nil)

	result, err := handler.Execute(context.Background(), &ActivityTypesInput{})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result == nil || result.IsError {
		t.Fatalf("Execute() = %+v, want success", result)
	}

	output, ok := result.Data.(*ActivityTypesOutput)
	if !ok {
		t.Fatalf("result.Data type = %T, want *ActivityTypesOutput", result.Data)
	}

	if output.TotalCount != 2 {
		t.Fatalf("totalCount = %d, want 2", output.TotalCount)
	}

	first := output.ActivityTypes[0]
	if first.ID != "33333333-3333-3333-3333-333333333333" {
		t.Fatalf("first.id = %q", first.ID)
	}
	if first.Name != "Executive Sponsor Meeting" {
		t.Fatalf("first.name = %q", first.Name)
	}
	if first.Description != "Quarterly executive alignment" {
		t.Fatalf("first.description = %q", first.Description)
	}
	if first.DefaultContent != "Reviewed priorities and blockers" {
		t.Fatalf("first.defaultContent = %q", first.DefaultContent)
	}
	if len(first.CustomFields) != 1 {
		t.Fatalf("len(first.customFields) = %d, want 1", len(first.CustomFields))
	}
	if first.CustomFields[0]["name"] != "followUpOwner" {
		t.Fatalf("first.customFields[0].name = %v", first.CustomFields[0]["name"])
	}
	if first.Icon != "briefcase" {
		t.Fatalf("first.icon = %q", first.Icon)
	}
	if first.Color != "emerald" {
		t.Fatalf("first.color = %q", first.Color)
	}

	second := output.ActivityTypes[1]
	if len(second.CustomFields) != 0 {
		t.Fatalf("len(second.customFields) = %d, want 0", len(second.CustomFields))
	}
	if second.Icon != "message-square" {
		t.Fatalf("second.icon = %q, want message-square", second.Icon)
	}
	if second.Color != "blue" {
		t.Fatalf("second.color = %q, want blue", second.Color)
	}
}

func mustScanUUID(t *testing.T, value string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(value); err != nil {
		t.Fatalf("Scan(%q): %v", value, err)
	}
	return id
}
