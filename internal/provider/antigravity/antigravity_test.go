package antigravity

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFetchPrefersFractionForPercentMetric(t *testing.T) {
	path := filepath.Join(t.TempDir(), "antigravity.json")
	now := time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)
	data := []byte(`{"fetched_at":"2026-12-01T04:00:00Z","quota":{"gemini-5h":{"remaining_fraction":0.4,"remaining_amount":200}}}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := (Provider{path: path}).Fetch(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	metric := snapshot.Metrics[0]
	if metric.Unit != "percent" || *metric.Remaining != 40 || *metric.UsedPercent != 60 {
		t.Fatalf("got %g remaining and %g used, unit %q; want 40%% remaining and 60%% used",
			*metric.Remaining, *metric.UsedPercent, metric.Unit)
	}
}

func TestFetchKeepsExpiredQuota(t *testing.T) {
	now := time.Date(2026, 12, 1, 4, 30, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "antigravity.json")
	data := []byte(`{"fetched_at":"2026-12-01T04:00:00Z","quota":{"gemini-5h":{"remaining_fraction":0.4,"reset_in_seconds":3600}}}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := (Provider{path: path}).Fetch(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Stale || snapshot.Error == nil || len(snapshot.Metrics) != 1 {
		t.Fatalf("expected stale quota with a message, got %+v", snapshot)
	}
	metric := snapshot.Metrics[0]
	if metric.Remaining == nil || *metric.Remaining != 40 ||
		metric.ResetsAt == nil || !metric.ResetsAt.Equal(now.Add(30*time.Minute)) {
		t.Fatalf("expected 40%% remaining and a reset at 05:00 UTC, got %+v", metric)
	}
}
