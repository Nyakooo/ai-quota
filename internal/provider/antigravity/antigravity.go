package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nyakooo/ai-quota/internal/usage"
)

const cacheMaxAge = 10 * time.Minute

type Provider struct {
	path string
}

type statusLineSnapshot struct {
	SchemaVersion int       `json:"schema_version"`
	FetchedAt     time.Time `json:"fetched_at"`
	Quota         map[string]struct {
		RemainingFraction *float64 `json:"remaining_fraction"`
		RemainingAmount   *float64 `json:"remaining_amount"`
		ResetTime         *string  `json:"reset_time"`
		ResetInSeconds    *int64   `json:"reset_in_seconds"`
		Disabled          bool     `json:"disabled"`
	} `json:"quota"`
}

func New() Provider {
	cacheHome := os.Getenv("XDG_CACHE_HOME")
	if cacheHome == "" {
		cacheHome = filepath.Join(os.Getenv("HOME"), ".cache")
	}
	return Provider{path: filepath.Join(cacheHome, "ai-quota", "antigravity.json")}
}

func (Provider) ID() string   { return "google-antigravity" }
func (Provider) Name() string { return "Antigravity" }

func (p Provider) Fetch(_ context.Context, fetchedAt time.Time) (usage.Snapshot, error) {
	snapshot := usage.Snapshot{
		SchemaVersion: 1,
		ProviderID:    p.ID(),
		ProviderName:  p.Name(),
		Status:        usage.StatusUnknown,
		FetchedAt:     fetchedAt.UTC(),
		Metrics:       []usage.Metric{},
		Source:        "antigravity-cli-statusline",
	}
	data, err := os.ReadFile(p.path)
	if errors.Is(err, os.ErrNotExist) {
		return snapshot, errors.New("waiting for Antigravity CLI statusline data")
	}
	if err != nil {
		return snapshot, fmt.Errorf("read Antigravity statusline data: %w", err)
	}
	var source statusLineSnapshot
	if err := json.Unmarshal(data, &source); err != nil {
		return snapshot, fmt.Errorf("decode Antigravity statusline data: %w", err)
	}
	if source.FetchedAt.IsZero() || source.FetchedAt.After(fetchedAt.Add(time.Minute)) {
		return snapshot, errors.New("Antigravity statusline data has an invalid timestamp")
	}
	snapshot.FetchedAt = source.FetchedAt.UTC()
	for id, quota := range source.Quota {
		if quota.Disabled {
			continue
		}
		metric := usage.Metric{
			ID:     id,
			Label:  quotaLabel(id),
			Unit:   "quota",
			Period: periodFromID(id),
		}
		if quota.RemainingFraction != nil && *quota.RemainingFraction >= 0 && *quota.RemainingFraction <= 1 {
			remaining := *quota.RemainingFraction * 100
			used := 100 - remaining
			limit := float64(100)
			metric.Unit = "percent"
			metric.Remaining = &remaining
			metric.Used = &used
			metric.Limit = &limit
			metric.UsedPercent = &used
		} else if quota.RemainingAmount != nil && *quota.RemainingAmount >= 0 {
			metric.Remaining = quota.RemainingAmount
		} else {
			continue
		}
		if quota.ResetTime != nil {
			if reset, parseErr := time.Parse(time.RFC3339, *quota.ResetTime); parseErr == nil {
				metric.ResetsAt = &reset
			}
		}
		if metric.ResetsAt == nil && quota.ResetInSeconds != nil && *quota.ResetInSeconds >= 0 {
			reset := snapshot.FetchedAt.Add(time.Duration(*quota.ResetInSeconds) * time.Second)
			metric.ResetsAt = &reset
		}
		snapshot.Metrics = append(snapshot.Metrics, metric)
	}
	if len(snapshot.Metrics) == 0 {
		return snapshot, errors.New("Antigravity has not reported any quota buckets yet")
	}
	sort.Slice(snapshot.Metrics, func(i, j int) bool { return snapshot.Metrics[i].Label < snapshot.Metrics[j].Label })
	snapshot.Status = usage.StatusForMetrics(snapshot.Metrics)
	if fetchedAt.Sub(snapshot.FetchedAt) > cacheMaxAge {
		snapshot.Stale = true
		message := "Antigravity 配额已超过 10 分钟未更新，请在 CLI 运行 /usage"
		snapshot.Error = &message
	}
	return snapshot, nil
}

func quotaLabel(id string) string {
	switch id {
	case "gemini-5h":
		return "5 hour"
	case "gemini-weekly":
		return "Weekly"
	}
	words := strings.FieldsFunc(strings.ReplaceAll(id, "-", " "), func(r rune) bool { return r == '_' || r == ' ' })
	for i, word := range words {
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}

func periodFromID(id string) string {
	id = strings.ToLower(id)
	if strings.Contains(id, "weekly") {
		return "weekly"
	}
	if strings.Contains(id, "5h") || strings.Contains(id, "five-hour") || strings.Contains(id, "5-hour") {
		return "rolling"
	}
	return ""
}
