package api

import (
	"testing"
	"time"
)

func sig(typ, id, company string, severity string, occurred time.Time) DigestSignal {
	return DigestSignal{Type: typ, ID: id, CompanyID: company, CompanyName: company,
		Severity: severity, OccurredAt: occurred, updatedAt: occurred}
}

func TestPartitionSignals(t *testing.T) {
	now := time.Now()
	acks := map[string]ackInfo{
		ackKey(SignalTypeChurn, "i1"):  {UserName: "Will", AckedAt: now},
		ackKey(SignalTypeTicket, "t1"): {UserName: "Will", AckedAt: now.Add(-2 * time.Hour)},
		ackKey(SignalTypeTicket, "t2"): {UserName: "Will", AckedAt: now},
	}

	staleTicket := sig(SignalTypeTicket, "t1", "acme", "high", now.Add(-24*time.Hour))
	staleTicket.updatedAt = now.Add(-1 * time.Hour) // updated AFTER its ack -> re-surfaces
	freshAckedTicket := sig(SignalTypeTicket, "t2", "acme", "high", now.Add(-24*time.Hour))
	freshAckedTicket.updatedAt = now.Add(-3 * time.Hour) // updated BEFORE its ack -> stays hidden

	signals := []DigestSignal{
		sig(SignalTypeChurn, "i1", "acme", "critical", now),    // acked
		sig(SignalTypeChurn, "i2", "acme", "critical", now),    // not acked
		sig(SignalTypeEscalation, "e1", "globex", "high", now), // not acked
		staleTicket,
		freshAckedTicket,
	}

	unacked, acked := partitionSignals(signals, acks)

	if len(unacked) != 3 {
		t.Fatalf("unacked = %d signals, want 3", len(unacked))
	}
	if len(acked) != 2 {
		t.Fatalf("acked = %d signals, want 2", len(acked))
	}
	// Re-surfaced ticket must be in unacked
	found := false
	for _, s := range unacked {
		if s.ID == "t1" {
			found = true
		}
	}
	if !found {
		t.Error("ticket updated after ack should re-surface in unacked")
	}
	// Acked items carry attribution
	for _, s := range acked {
		if s.AckedBy == "" || s.AckedAt == nil {
			t.Errorf("acked signal %s missing attribution", s.ID)
		}
	}
}

func TestPartitionSignalsPermanentDismissDoesNotResurface(t *testing.T) {
	now := time.Now()
	acks := map[string]ackInfo{
		// Same shape as a re-surfacing ticket (updated after ack) but dismissed.
		ackKey(SignalTypeTicket, "dismissed"): {
			UserName: "Will", AckedAt: now.Add(-2 * time.Hour), Disposition: "not_applicable",
		},
		// A plainly acknowledged ticket, updated after ack -> should re-surface.
		ackKey(SignalTypeTicket, "acked"): {
			UserName: "Will", AckedAt: now.Add(-2 * time.Hour), Disposition: "acknowledged",
		},
	}

	dismissed := sig(SignalTypeTicket, "dismissed", "acme", "critical", now.Add(-24*time.Hour))
	dismissed.updatedAt = now // newer than ack, but must stay hidden
	acked := sig(SignalTypeTicket, "acked", "acme", "critical", now.Add(-24*time.Hour))
	acked.updatedAt = now // newer than ack -> re-surfaces

	unacked, ackedOut := partitionSignals([]DigestSignal{dismissed, acked}, acks)

	for _, s := range unacked {
		if s.ID == "dismissed" {
			t.Error("a not_applicable ticket must never re-surface, even after new activity")
		}
	}
	gotAckedResurfaced := false
	gotDismissedHidden := false
	for _, s := range unacked {
		if s.ID == "acked" {
			gotAckedResurfaced = true
		}
	}
	for _, s := range ackedOut {
		if s.ID == "dismissed" {
			gotDismissedHidden = true
			if s.Disposition != "not_applicable" {
				t.Errorf("dismissed ticket disposition = %q, want not_applicable", s.Disposition)
			}
		}
	}
	if !gotAckedResurfaced {
		t.Error("an acknowledged (not dismissed) ticket updated after ack should re-surface")
	}
	if !gotDismissedHidden {
		t.Error("dismissed ticket should remain in the acked/hidden list")
	}
}

func TestGroupByAccount(t *testing.T) {
	now := time.Now()
	signals := []DigestSignal{
		sig(SignalTypeChurn, "i1", "acme", "high", now.Add(-2*time.Hour)),
		sig(SignalTypeEscalation, "e1", "acme", "critical", now.Add(-5*time.Hour)),
		sig(SignalTypeTicket, "t1", "globex", "elevated", now),
	}

	accounts := groupByAccount(signals)

	if len(accounts) != 2 {
		t.Fatalf("got %d accounts, want 2", len(accounts))
	}
	// acme has a critical signal -> sorts first despite globex having newer signal
	if accounts[0].CompanyID != "acme" {
		t.Errorf("first account = %s, want acme (worst severity wins)", accounts[0].CompanyID)
	}
	if accounts[0].WorstSeverity != "critical" {
		t.Errorf("acme worstSeverity = %s, want critical", accounts[0].WorstSeverity)
	}
	// Within an account, signals sort newest first
	if accounts[0].Signals[0].ID != "i1" {
		t.Errorf("acme first signal = %s, want i1 (newest first)", accounts[0].Signals[0].ID)
	}
}

func TestPartitionSignalsEmpty(t *testing.T) {
	unacked, acked := partitionSignals(nil, map[string]ackInfo{})
	if unacked == nil || acked == nil {
		t.Fatal("partitionSignals must return non-nil slices for nil input")
	}
	if len(unacked) != 0 || len(acked) != 0 {
		t.Fatalf("expected empty slices, got unacked=%d acked=%d", len(unacked), len(acked))
	}
}

func TestGroupByAccountSingleElevated(t *testing.T) {
	now := time.Now()
	accounts := groupByAccount([]DigestSignal{
		sig(SignalTypeTicket, "t1", "acme", "elevated", now),
	})
	if len(accounts) != 1 {
		t.Fatalf("got %d accounts, want 1", len(accounts))
	}
	if accounts[0].WorstSeverity != "elevated" {
		t.Errorf("WorstSeverity = %q, want elevated", accounts[0].WorstSeverity)
	}
}

func TestGroupByAccountTieBreaksOnRecency(t *testing.T) {
	now := time.Now()
	signals := []DigestSignal{
		sig(SignalTypeChurn, "old", "acme", "high", now.Add(-10*time.Hour)),
		sig(SignalTypeChurn, "new", "globex", "high", now),
	}
	accounts := groupByAccount(signals)
	if accounts[0].CompanyID != "globex" {
		t.Errorf("equal severity should tie-break on most recent signal; got %s first", accounts[0].CompanyID)
	}
}
