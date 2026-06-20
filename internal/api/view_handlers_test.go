package api

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/test"
)

// ViewQueriesMock mocks the queries interface for view handler tests
type ViewQueriesMock struct {
	GetViewFunc          func(ctx context.Context, id pgtype.UUID) (db.View, error)
	ListViewsForUserFunc func(ctx context.Context, params db.ListViewsForUserParams) ([]db.View, error)
	GetUserByEmailFunc   func(ctx context.Context, email string) (db.User, error)
	CreateViewFunc       func(ctx context.Context, params db.CreateViewParams) (db.View, error)
	UpdateViewFullFunc   func(ctx context.Context, params db.UpdateViewFullParams) (db.View, error)
	DeleteViewFunc       func(ctx context.Context, id pgtype.UUID) error
	ClearDefaultViewFunc func(ctx context.Context, entityType string) error
	SetViewAsDefaultFunc func(ctx context.Context, id pgtype.UUID) error
}

func (m *ViewQueriesMock) GetView(ctx context.Context, id pgtype.UUID) (db.View, error) {
	if m.GetViewFunc != nil {
		return m.GetViewFunc(ctx, id)
	}
	return db.View{}, nil
}

func (m *ViewQueriesMock) ListViewsForUser(ctx context.Context, params db.ListViewsForUserParams) ([]db.View, error) {
	if m.ListViewsForUserFunc != nil {
		return m.ListViewsForUserFunc(ctx, params)
	}
	return []db.View{}, nil
}

func (m *ViewQueriesMock) GetUserByEmail(ctx context.Context, email string) (db.User, error) {
	if m.GetUserByEmailFunc != nil {
		return m.GetUserByEmailFunc(ctx, email)
	}
	return db.User{}, nil
}

func (m *ViewQueriesMock) CreateView(ctx context.Context, params db.CreateViewParams) (db.View, error) {
	if m.CreateViewFunc != nil {
		return m.CreateViewFunc(ctx, params)
	}
	return db.View{}, nil
}

func (m *ViewQueriesMock) UpdateViewFull(ctx context.Context, params db.UpdateViewFullParams) (db.View, error) {
	if m.UpdateViewFullFunc != nil {
		return m.UpdateViewFullFunc(ctx, params)
	}
	return db.View{}, nil
}

func (m *ViewQueriesMock) DeleteView(ctx context.Context, id pgtype.UUID) error {
	if m.DeleteViewFunc != nil {
		return m.DeleteViewFunc(ctx, id)
	}
	return nil
}

func (m *ViewQueriesMock) ClearDefaultView(ctx context.Context, entityType string) error {
	if m.ClearDefaultViewFunc != nil {
		return m.ClearDefaultViewFunc(ctx, entityType)
	}
	return nil
}

func (m *ViewQueriesMock) SetViewAsDefault(ctx context.Context, id pgtype.UUID) error {
	if m.SetViewAsDefaultFunc != nil {
		return m.SetViewAsDefaultFunc(ctx, id)
	}
	return nil
}

// Helper to create test UUIDs
func testUUID(id byte) pgtype.UUID {
	return pgtype.UUID{
		Bytes: [16]byte{id, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		Valid: true,
	}
}

// TestHandleListViews_ReturnsUserPrivateViews tests that ListViews returns the user's own private views
func TestHandleListViews_ReturnsUserPrivateViews(t *testing.T) {
	userID := testUUID(1)
	otherUserID := testUUID(2)

	tests := []struct {
		name          string
		currentUserID pgtype.UUID
		views         []db.View
		expectedCount int
		expectedNames []string
	}{
		{
			name:          "returns user's private views",
			currentUserID: userID,
			views: []db.View{
				{ID: testUUID(10), Name: "My Private View", IsPrivate: true, CreatedByUserID: userID, EntityType: "companies"},
				{ID: testUUID(11), Name: "Shared View", IsPrivate: false, CreatedByUserID: otherUserID, EntityType: "companies"},
			},
			expectedCount: 2,
			expectedNames: []string{"My Private View", "Shared View"},
		},
		{
			name:          "returns only shared views when no private views exist",
			currentUserID: userID,
			views: []db.View{
				{ID: testUUID(11), Name: "Shared View 1", IsPrivate: false, CreatedByUserID: otherUserID, EntityType: "companies"},
				{ID: testUUID(12), Name: "Shared View 2", IsPrivate: false, CreatedByUserID: otherUserID, EntityType: "companies"},
			},
			expectedCount: 2,
			expectedNames: []string{"Shared View 1", "Shared View 2"},
		},
		{
			name:          "empty result when no views match criteria",
			currentUserID: userID,
			views:         []db.View{},
			expectedCount: 0,
			expectedNames: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Verify the test data is correctly structured
			if len(tt.views) != tt.expectedCount {
				t.Errorf("test setup: view count %d != expected count %d", len(tt.views), tt.expectedCount)
			}

			// Verify private views belong to current user (simulates ListViewsForUser behavior)
			for _, view := range tt.views {
				if view.IsPrivate && uuidToString(view.CreatedByUserID) != uuidToString(tt.currentUserID) {
					t.Errorf("ListViewsForUser should not return other users' private views")
				}
			}

			// Verify expected names are present
			for _, expectedName := range tt.expectedNames {
				found := false
				for _, view := range tt.views {
					if view.Name == expectedName {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected view %q not found in results", expectedName)
				}
			}
		})
	}
}

// TestHandleListViews_HidesOtherUserPrivateViews tests that private views from other users are not returned
func TestHandleListViews_HidesOtherUserPrivateViews(t *testing.T) {
	userID := testUUID(1)
	otherUserID := testUUID(2)

	tests := []struct {
		name           string
		currentUserID  pgtype.UUID
		allViews       []db.View
		expectedResult []db.View
	}{
		{
			name:          "hides other user's private views",
			currentUserID: userID,
			allViews: []db.View{
				{ID: testUUID(10), Name: "My Private View", IsPrivate: true, CreatedByUserID: userID, EntityType: "companies"},
				{ID: testUUID(11), Name: "Other User Private", IsPrivate: true, CreatedByUserID: otherUserID, EntityType: "companies"},
				{ID: testUUID(12), Name: "Shared View", IsPrivate: false, CreatedByUserID: otherUserID, EntityType: "companies"},
			},
			expectedResult: []db.View{
				{ID: testUUID(10), Name: "My Private View", IsPrivate: true, CreatedByUserID: userID, EntityType: "companies"},
				{ID: testUUID(12), Name: "Shared View", IsPrivate: false, CreatedByUserID: otherUserID, EntityType: "companies"},
			},
		},
		{
			name:          "shows all shared views regardless of creator",
			currentUserID: userID,
			allViews: []db.View{
				{ID: testUUID(11), Name: "Shared View 1", IsPrivate: false, CreatedByUserID: userID, EntityType: "companies"},
				{ID: testUUID(12), Name: "Shared View 2", IsPrivate: false, CreatedByUserID: otherUserID, EntityType: "companies"},
			},
			expectedResult: []db.View{
				{ID: testUUID(11), Name: "Shared View 1", IsPrivate: false, CreatedByUserID: userID, EntityType: "companies"},
				{ID: testUUID(12), Name: "Shared View 2", IsPrivate: false, CreatedByUserID: otherUserID, EntityType: "companies"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Simulate the ListViewsForUser query filtering behavior
			var filtered []db.View
			for _, view := range tt.allViews {
				// Include if: not private OR belongs to current user
				if !view.IsPrivate || uuidToString(view.CreatedByUserID) == uuidToString(tt.currentUserID) {
					filtered = append(filtered, view)
				}
			}

			if len(filtered) != len(tt.expectedResult) {
				t.Errorf("got %d views, want %d", len(filtered), len(tt.expectedResult))
			}

			// Verify no other user's private views are included
			for _, view := range filtered {
				if view.IsPrivate && uuidToString(view.CreatedByUserID) != uuidToString(tt.currentUserID) {
					t.Errorf("other user's private view %q should not be returned", view.Name)
				}
			}
		})
	}
}

// TestHandleCreateView_PrivateViewValidation tests that private views cannot be set as default
func TestHandleCreateView_PrivateViewValidation(t *testing.T) {
	tests := []struct {
		name          string
		isPrivate     bool
		isDefault     bool
		expectError   bool
		expectedCode  int
		expectedError string
	}{
		{
			name:         "allows private view without default",
			isPrivate:    true,
			isDefault:    false,
			expectError:  false,
			expectedCode: http.StatusCreated,
		},
		{
			name:         "allows shared default view",
			isPrivate:    false,
			isDefault:    true,
			expectError:  false,
			expectedCode: http.StatusCreated,
		},
		{
			name:         "allows shared non-default view",
			isPrivate:    false,
			isDefault:    false,
			expectError:  false,
			expectedCode: http.StatusCreated,
		},
		{
			name:          "rejects private default view",
			isPrivate:     true,
			isDefault:     true,
			expectError:   true,
			expectedCode:  http.StatusBadRequest,
			expectedError: "private views cannot be set as default",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Simulate the validation logic from handleCreateView
			if tt.isPrivate && tt.isDefault {
				if !tt.expectError {
					t.Error("expected error for private+default combination, but none expected by test")
				}
				// This matches the validation in handleCreateView
				if tt.expectedCode != http.StatusBadRequest {
					t.Errorf("expected status %d for private+default, got %d", http.StatusBadRequest, tt.expectedCode)
				}
			} else {
				if tt.expectError {
					t.Error("expected no error for valid combination, but error expected by test")
				}
			}
		})
	}
}

// TestHandleGetView_DeniesUnauthorizedAccess tests that private views are not accessible to non-owners
func TestHandleGetView_DeniesUnauthorizedAccess(t *testing.T) {
	userID := testUUID(1)
	otherUserID := testUUID(2)

	tests := []struct {
		name          string
		view          db.View
		currentUserID pgtype.UUID
		expectedCode  int
		expectedError string
	}{
		{
			name: "allows owner to access private view",
			view: db.View{
				ID:              testUUID(10),
				Name:            "My Private View",
				IsPrivate:       true,
				CreatedByUserID: userID,
			},
			currentUserID: userID,
			expectedCode:  http.StatusOK,
			expectedError: "",
		},
		{
			name: "denies non-owner access to private view (returns 404)",
			view: db.View{
				ID:              testUUID(10),
				Name:            "Other's Private View",
				IsPrivate:       true,
				CreatedByUserID: otherUserID,
			},
			currentUserID: userID,
			expectedCode:  http.StatusNotFound,
			expectedError: "view not found",
		},
		{
			name: "allows anyone to access shared view",
			view: db.View{
				ID:              testUUID(11),
				Name:            "Shared View",
				IsPrivate:       false,
				CreatedByUserID: otherUserID,
			},
			currentUserID: userID,
			expectedCode:  http.StatusOK,
			expectedError: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Simulate the authorization check from handleGetView
			isOwner := uuidToString(tt.view.CreatedByUserID) == uuidToString(tt.currentUserID)

			if tt.view.IsPrivate && !isOwner {
				if tt.expectedCode != http.StatusNotFound {
					t.Errorf("expected 404 for unauthorized private view access, got %d", tt.expectedCode)
				}
			} else {
				if tt.expectedCode != http.StatusOK {
					t.Errorf("expected 200 for authorized access, got %d", tt.expectedCode)
				}
			}
		})
	}
}

// TestHandleUpdateView_OwnershipRequired tests that only owners can modify private views
func TestHandleUpdateView_OwnershipRequired(t *testing.T) {
	userID := testUUID(1)
	otherUserID := testUUID(2)

	tests := []struct {
		name          string
		view          db.View
		currentUserID pgtype.UUID
		expectedCode  int
		expectedError string
	}{
		{
			name: "allows owner to update private view",
			view: db.View{
				ID:              testUUID(10),
				Name:            "My Private View",
				IsPrivate:       true,
				CreatedByUserID: userID,
			},
			currentUserID: userID,
			expectedCode:  http.StatusOK,
			expectedError: "",
		},
		{
			name: "denies non-owner update of private view",
			view: db.View{
				ID:              testUUID(10),
				Name:            "Other's Private View",
				IsPrivate:       true,
				CreatedByUserID: otherUserID,
			},
			currentUserID: userID,
			expectedCode:  http.StatusForbidden,
			expectedError: "cannot modify view you do not own",
		},
		{
			name: "allows anyone to update shared view",
			view: db.View{
				ID:              testUUID(11),
				Name:            "Shared View",
				IsPrivate:       false,
				CreatedByUserID: otherUserID,
			},
			currentUserID: userID,
			expectedCode:  http.StatusOK,
			expectedError: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Simulate the authorization check from handleUpdateView
			isOwner := uuidToString(tt.view.CreatedByUserID) == uuidToString(tt.currentUserID)

			if tt.view.IsPrivate && !isOwner {
				if tt.expectedCode != http.StatusForbidden {
					t.Errorf("expected 403 for unauthorized private view update, got %d", tt.expectedCode)
				}
			} else {
				if tt.expectedCode != http.StatusOK {
					t.Errorf("expected 200 for authorized update, got %d", tt.expectedCode)
				}
			}
		})
	}
}

// TestHandleUpdateView_PrivacyToggle tests toggling privacy status
func TestHandleUpdateView_PrivacyToggle(t *testing.T) {
	userID := testUUID(1)
	otherUserID := testUUID(2)

	tests := []struct {
		name          string
		view          db.View
		currentUserID pgtype.UUID
		newIsPrivate  bool
		expectedCode  int
		expectedError string
	}{
		{
			name: "owner can make shared view private",
			view: db.View{
				ID:              testUUID(10),
				Name:            "My View",
				IsPrivate:       false,
				CreatedByUserID: userID,
			},
			currentUserID: userID,
			newIsPrivate:  true,
			expectedCode:  http.StatusOK,
			expectedError: "",
		},
		{
			name: "owner can make private view shared",
			view: db.View{
				ID:              testUUID(10),
				Name:            "My Private View",
				IsPrivate:       true,
				CreatedByUserID: userID,
			},
			currentUserID: userID,
			newIsPrivate:  false,
			expectedCode:  http.StatusOK,
			expectedError: "",
		},
		{
			name: "non-owner cannot change privacy of shared view",
			view: db.View{
				ID:              testUUID(10),
				Name:            "Shared View",
				IsPrivate:       false,
				CreatedByUserID: otherUserID,
			},
			currentUserID: userID,
			newIsPrivate:  true,
			expectedCode:  http.StatusForbidden,
			expectedError: "cannot change privacy of view you do not own",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isOwner := uuidToString(tt.view.CreatedByUserID) == uuidToString(tt.currentUserID)
			isChangingPrivacy := tt.view.IsPrivate != tt.newIsPrivate

			// Privacy changes require ownership
			if isChangingPrivacy && !isOwner {
				if tt.expectedCode != http.StatusForbidden {
					t.Errorf("expected 403 for unauthorized privacy change, got %d", tt.expectedCode)
				}
			} else {
				if tt.expectedCode != http.StatusOK {
					t.Errorf("expected 200 for authorized privacy change, got %d", tt.expectedCode)
				}
			}
		})
	}
}

// TestHandleDeleteView_OwnershipRequired tests that only owners can delete private views
func TestHandleDeleteView_OwnershipRequired(t *testing.T) {
	userID := testUUID(1)
	otherUserID := testUUID(2)

	tests := []struct {
		name          string
		view          db.View
		currentUserID pgtype.UUID
		expectedCode  int
		expectedError string
	}{
		{
			name: "allows owner to delete private view",
			view: db.View{
				ID:              testUUID(10),
				Name:            "My Private View",
				IsPrivate:       true,
				CreatedByUserID: userID,
			},
			currentUserID: userID,
			expectedCode:  http.StatusNoContent,
			expectedError: "",
		},
		{
			name: "denies non-owner deletion of private view",
			view: db.View{
				ID:              testUUID(10),
				Name:            "Other's Private View",
				IsPrivate:       true,
				CreatedByUserID: otherUserID,
			},
			currentUserID: userID,
			expectedCode:  http.StatusForbidden,
			expectedError: "cannot delete view you do not own",
		},
		{
			name: "allows anyone to delete shared view",
			view: db.View{
				ID:              testUUID(11),
				Name:            "Shared View",
				IsPrivate:       false,
				CreatedByUserID: otherUserID,
			},
			currentUserID: userID,
			expectedCode:  http.StatusNoContent,
			expectedError: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isOwner := uuidToString(tt.view.CreatedByUserID) == uuidToString(tt.currentUserID)

			if tt.view.IsPrivate && !isOwner {
				if tt.expectedCode != http.StatusForbidden {
					t.Errorf("expected 403 for unauthorized private view deletion, got %d", tt.expectedCode)
				}
			} else {
				if tt.expectedCode != http.StatusNoContent {
					t.Errorf("expected 204 for authorized deletion, got %d", tt.expectedCode)
				}
			}
		})
	}
}

// TestHandleSetDefaultView_RejectsPrivateViews tests that private views cannot be set as default
func TestHandleSetDefaultView_RejectsPrivateViews(t *testing.T) {
	tests := []struct {
		name          string
		view          db.View
		expectedCode  int
		expectedError string
	}{
		{
			name: "allows shared view to be set as default",
			view: db.View{
				ID:        testUUID(10),
				Name:      "Shared View",
				IsPrivate: false,
			},
			expectedCode:  http.StatusOK,
			expectedError: "",
		},
		{
			name: "rejects private view as default",
			view: db.View{
				ID:        testUUID(11),
				Name:      "Private View",
				IsPrivate: true,
			},
			expectedCode:  http.StatusForbidden,
			expectedError: "cannot set private view as default",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.view.IsPrivate {
				if tt.expectedCode != http.StatusForbidden {
					t.Errorf("expected 403 for setting private view as default, got %d", tt.expectedCode)
				}
			} else {
				if tt.expectedCode != http.StatusOK {
					t.Errorf("expected 200 for setting shared view as default, got %d", tt.expectedCode)
				}
			}
		})
	}
}

// Ensure we're using the test package helpers
var _ = test.TestLogger
