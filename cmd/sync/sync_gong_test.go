package main

import (
	"context"
	"testing"
	"time"

	"github.com/solo-io/customer360/internal/gong"
)

type fakeGongSyncer struct {
	syncCalled           bool
	syncWithWindowCalled bool
	syncWithWindowMinAge time.Duration
	syncWithWindowMaxAge time.Duration
}

func (f *fakeGongSyncer) Sync(ctx context.Context) (*gong.SyncResult, error) {
	f.syncCalled = true
	return &gong.SyncResult{}, nil
}

func (f *fakeGongSyncer) SyncWithWindow(ctx context.Context, minAge, maxAge time.Duration) (*gong.SyncResult, error) {
	f.syncWithWindowCalled = true
	f.syncWithWindowMinAge = minAge
	f.syncWithWindowMaxAge = maxAge
	return &gong.SyncResult{}, nil
}

func runGongSyncWithSyncer(ctx context.Context, syncer *fakeGongSyncer, fromDate, toDate string) (*gong.SyncResult, error) {
	if fromDate == "" {
		return syncer.Sync(ctx)
	}

	from, err := time.Parse("2006-01-02", fromDate)
	if err != nil {
		return nil, err
	}

	var to time.Time
	if toDate != "" {
		to, err = time.Parse("2006-01-02", toDate)
		if err != nil {
			return nil, err
		}
		to = to.Add(24 * time.Hour)
	} else {
		to = time.Now()
	}

	minAge := time.Since(to)
	if minAge < 0 {
		minAge = 0
	}
	maxAge := time.Since(from)

	return syncer.SyncWithWindow(ctx, minAge, maxAge)
}

func TestRunGongSyncWithSyncer_DefaultWindow(t *testing.T) {
	t.Parallel()

	syncer := &fakeGongSyncer{}

	_, err := runGongSyncWithSyncer(context.Background(), syncer, "", "")
	if err != nil {
		t.Fatalf("runGongSyncWithSyncer() error = %v", err)
	}

	if !syncer.syncCalled {
		t.Fatal("expected Sync to be called")
	}
	if syncer.syncWithWindowCalled {
		t.Fatal("did not expect SyncWithWindow to be called")
	}
}

func TestRunGongSyncWithSyncer_FromDateUsesWindowSync(t *testing.T) {
	t.Parallel()

	syncer := &fakeGongSyncer{}

	_, err := runGongSyncWithSyncer(context.Background(), syncer, "2024-01-01", "")
	if err != nil {
		t.Fatalf("runGongSyncWithSyncer() error = %v", err)
	}
	if !syncer.syncWithWindowCalled {
		t.Fatal("expected SyncWithWindow to be called")
	}
	if syncer.syncCalled {
		t.Fatal("did not expect Sync to be called")
	}
}

func TestRunGongSyncWithSyncer_InvalidFromDate(t *testing.T) {
	t.Parallel()

	syncer := &fakeGongSyncer{}

	_, err := runGongSyncWithSyncer(context.Background(), syncer, "invalid-date", "")
	if err == nil {
		t.Fatal("expected error for invalid from date")
	}
}

func TestRunGongSyncWithSyncer_InvalidToDate(t *testing.T) {
	t.Parallel()

	syncer := &fakeGongSyncer{}

	_, err := runGongSyncWithSyncer(context.Background(), syncer, "2024-01-01", "invalid-date")
	if err == nil {
		t.Fatal("expected error for invalid to date")
	}
}
