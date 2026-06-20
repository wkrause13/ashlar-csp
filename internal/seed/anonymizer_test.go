// internal/seed/anonymizer_test.go
package seed

import (
	"testing"
)

func TestAnonymizer(t *testing.T) {
	a := NewAnonymizer()

	tests := []struct {
		name     string
		testFunc func(t *testing.T)
	}{
		{
			name: "deterministic name",
			testFunc: func(t *testing.T) {
				n1 := a.Name("john.doe@example.com")
				n2 := a.Name("john.doe@example.com")
				if n1 != n2 {
					t.Errorf("same input should produce same name: got %q and %q", n1, n2)
				}
			},
		},
		{
			name: "different inputs produce different names",
			testFunc: func(t *testing.T) {
				n1 := a.Name("alice@example.com")
				n2 := a.Name("bob@example.com")
				if n1 == n2 {
					t.Errorf("different inputs should produce different names: both got %q", n1)
				}
			},
		},
		{
			name: "deterministic email",
			testFunc: func(t *testing.T) {
				e1 := a.Email("real@company.com")
				e2 := a.Email("real@company.com")
				if e1 != e2 {
					t.Errorf("same input should produce same email: got %q and %q", e1, e2)
				}
			},
		},
		{
			name: "email has valid format",
			testFunc: func(t *testing.T) {
				e := a.Email("test@example.com")
				if len(e) == 0 {
					t.Error("email should not be empty")
				}
				found := false
				for _, c := range e {
					if c == '@' {
						found = true
					}
				}
				if !found {
					t.Errorf("email should contain @: got %q", e)
				}
			},
		},
		{
			name: "text anonymization replaces content",
			testFunc: func(t *testing.T) {
				original := "This is a confidential email about the deal"
				anon := a.Text(original)
				if anon == original {
					t.Error("anonymized text should differ from original")
				}
				if len(anon) == 0 {
					t.Error("anonymized text should not be empty")
				}
			},
		},
		{
			name: "empty string returns empty",
			testFunc: func(t *testing.T) {
				if a.Text("") != "" {
					t.Error("empty input should return empty output")
				}
				if a.Name("") != "" {
					t.Error("empty name input should return empty output")
				}
				if a.Email("") != "" {
					t.Error("empty email input should return empty output")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.testFunc)
	}
}
