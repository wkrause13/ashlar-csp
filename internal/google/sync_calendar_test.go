package google

import "testing"

func TestIsCancelledCalendarEventStatus(t *testing.T) {
	tests := []struct {
		name   string
		status string
		want   bool
	}{
		{name: "Google API spelling", status: googleCalendarStatusCancelled, want: true},
		{name: "legacy American spelling is tolerated", status: "canceled", want: true},
		{name: "confirmed is active", status: "confirmed", want: false},
		{name: "tentative is active", status: "tentative", want: false},
		{name: "empty defaults active", status: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isCancelledCalendarEventStatus(tt.status)
			if got != tt.want {
				t.Fatalf("isCancelledCalendarEventStatus(%q) = %v, want %v", tt.status, got, tt.want)
			}
		})
	}
}
