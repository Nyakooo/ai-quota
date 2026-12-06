package antigravity

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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
	snapshot, err := (&Provider{path: path}).Fetch(context.Background(), now)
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
	snapshot, err := (&Provider{path: path}).Fetch(context.Background(), now)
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

func TestFetchRefreshesExpiredQuotaWithCLI(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "antigravity.json")
	now := time.Date(2026, 12, 1, 5, 0, 0, 0, time.UTC)
	if err := os.WriteFile(path, []byte(`{"fetched_at":"2026-12-01T04:00:00Z","quota":{"gemini-5h":{"remaining_fraction":0.4}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "agy")
	if err := os.WriteFile(binary, []byte(`#!/bin/sh
printf '%s\n' '{"status":"SUCCESS","response":"Gemini Models\tFive Hour Limit Remaining\t83%\t2026-12-01T10:04:39Z\n"}'
`), 0700); err != nil {
		t.Fatal(err)
	}
	p := &Provider{path: path, binary: binary}
	snapshot, err := p.Fetch(context.Background(), now)
	if err != nil || snapshot.Stale || len(snapshot.Metrics) != 1 ||
		snapshot.Metrics[0].Remaining == nil || *snapshot.Metrics[0].Remaining != 83 {
		t.Fatalf("expected fresh CLI quota, got %+v, %v", snapshot, err)
	}
	if err := os.Remove(binary); err != nil {
		t.Fatal(err)
	}
	snapshot, err = p.Fetch(context.Background(), now.Add(time.Minute))
	if err != nil || snapshot.Stale || !snapshot.FetchedAt.Equal(now) {
		t.Fatalf("expected reuse of recent CLI quota, got %+v, %v", snapshot, err)
	}
	snapshot, err = p.Fetch(context.Background(), now.Add(11*time.Minute))
	if err != nil || !snapshot.Stale || !snapshot.FetchedAt.Equal(now) {
		t.Fatalf("expected last CLI quota marked stale after failure, got %+v, %v", snapshot, err)
	}
}

func TestFetchSkipsQuotaWhenSignedOutAndRecoversAfterLogin(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "agy")
	script := `#!/bin/sh
if [ "$1" = usage ]; then
  if [ ! -f "$TEST_AGY_LOGIN" ]; then echo 'Error: Please sign in to view account usage.' >&2; exit 1; fi
  exit 0
fi
printf 'quota\n' >> "$TEST_AGY_CALLS"
printf '%s\n' '{"status":"SUCCESS","response":"Gemini Models\tFive Hour Limit Remaining\t83%\t2026-12-01T10:04:39Z\n"}'
`
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	login, calls := filepath.Join(dir, "login"), filepath.Join(dir, "calls")
	t.Setenv("TEST_AGY_LOGIN", login)
	t.Setenv("TEST_AGY_CALLS", calls)
	p := &Provider{path: filepath.Join(dir, "cache"), binary: binary}
	now := time.Date(2026, 12, 1, 5, 0, 0, 0, time.UTC)
	for i := 0; i < 2; i++ {
		_, err := p.Fetch(context.Background(), now.Add(time.Duration(i)*time.Minute))
		if err == nil || !strings.Contains(err.Error(), "登录") {
			t.Fatalf("expected login message, got %v", err)
		}
	}
	if _, err := os.Stat(calls); !os.IsNotExist(err) {
		t.Fatalf("quota command ran while signed out: %v", err)
	}
	if err := os.WriteFile(login, nil, 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := p.Fetch(context.Background(), now.Add(2*time.Minute))
	if err != nil || len(snapshot.Metrics) != 1 {
		t.Fatalf("expected quota after login, got %+v, %v", snapshot, err)
	}
}
