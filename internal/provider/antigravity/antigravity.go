package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nyakooo/ai-quota/internal/usage"
)

const (
	cacheMaxAge     = 10 * time.Minute
	refreshInterval = 5 * time.Minute
)

var errNotLoggedIn = errors.New("请先登录 Antigravity 账号，登录后才能获取配额")

type Provider struct {
	path    string
	binary  string
	lastCLI usage.Snapshot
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

func New() *Provider {
	cacheHome := os.Getenv("XDG_CACHE_HOME")
	if cacheHome == "" {
		cacheHome = filepath.Join(os.Getenv("HOME"), ".cache")
	}
	binary, err := exec.LookPath("agy")
	if err != nil {
		binary, _ = exec.LookPath(filepath.Join(os.Getenv("HOME"), ".local", "bin", "agy"))
	}
	return &Provider{path: filepath.Join(cacheHome, "ai-quota", "antigravity.json"), binary: binary}
}

func (Provider) ID() string   { return "google-antigravity" }
func (Provider) Name() string { return "Antigravity" }

func (p *Provider) Fetch(ctx context.Context, fetchedAt time.Time) (usage.Snapshot, error) {
	var cliErr error
	if p.binary != "" && fetchedAt.Sub(p.lastCLI.FetchedAt) >= refreshInterval {
		if err := p.checkLogin(ctx); err != nil {
			if errors.Is(err, errNotLoggedIn) {
				return usage.Snapshot{}, err
			}
			cliErr = err
		} else {
			snapshot, err := p.fetchCLI(ctx, fetchedAt)
			if err == nil {
				p.lastCLI = snapshot
			} else {
				cliErr = err
			}
		}
	}

	snapshot, err := p.fetchStatusLine(fetchedAt)
	if !p.lastCLI.FetchedAt.IsZero() && (err != nil || p.lastCLI.FetchedAt.After(snapshot.FetchedAt)) {
		snapshot, err = p.lastCLI, nil
	}
	if err != nil {
		if cliErr != nil {
			return snapshot, cliErr
		}
		return snapshot, err
	}
	if fetchedAt.Sub(snapshot.FetchedAt) > cacheMaxAge {
		snapshot.Stale = true
		message := "Antigravity 配额已超过 10 分钟未更新"
		if cliErr != nil {
			message += "，后台查询失败，将自动重试"
		}
		snapshot.Error = &message
	}
	return snapshot, nil
}

func (p Provider) checkLogin(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.binary, "usage", "--json")
	cmd.Dir = "/"
	output, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(string(output)), "please sign in") {
		return errNotLoggedIn
	}
	return fmt.Errorf("检查 Antigravity 登录状态失败: %w", err)
}

func (p Provider) fetchCLI(ctx context.Context, fetchedAt time.Time) (usage.Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.binary, "--settings", `{"disableSlashCommands":false}`,
		"--output-format", "json", "-p", "/usage")
	cmd.Dir = "/"
	data, err := cmd.Output()
	if err != nil {
		return usage.Snapshot{}, fmt.Errorf("query Antigravity CLI quota: %w", err)
	}
	var result struct {
		Status   string `json:"status"`
		Response string `json:"response"`
	}
	if err := json.Unmarshal(data, &result); err != nil || result.Status != "SUCCESS" {
		return usage.Snapshot{}, errors.New("Antigravity CLI did not return a successful quota response")
	}

	snapshot := usage.Snapshot{
		SchemaVersion: 1,
		ProviderID:    p.ID(),
		ProviderName:  p.Name(),
		FetchedAt:     fetchedAt.UTC(),
		Source:        "antigravity-cli-usage",
	}
	for _, line := range strings.Split(result.Response, "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 4 {
			continue
		}
		group, window := strings.TrimSpace(fields[0]), strings.TrimSpace(fields[1])
		var suffix string
		switch window {
		case "Five Hour Limit Remaining":
			suffix = "5h"
		case "Weekly Limit Remaining":
			suffix = "weekly"
		default:
			continue
		}
		value, ok := strings.CutSuffix(strings.TrimSpace(fields[2]), "%")
		remaining, err := strconv.ParseFloat(value, 64)
		if !ok || err != nil || !(remaining >= 0 && remaining <= 100) {
			continue
		}
		groupID := strings.Join(strings.Fields(strings.ToLower(strings.TrimSuffix(group, " Models"))), "-")
		id := groupID + "-" + suffix
		used, limit := 100-remaining, float64(100)
		metric := usage.Metric{
			ID: id, Label: quotaLabel(id), Unit: "percent", Period: periodFromID(id),
			Remaining: &remaining, Used: &used, Limit: &limit, UsedPercent: &used,
		}
		if reset, err := time.Parse(time.RFC3339, strings.TrimSpace(fields[3])); err == nil {
			metric.ResetsAt = &reset
		}
		snapshot.Metrics = append(snapshot.Metrics, metric)
	}
	if len(snapshot.Metrics) == 0 {
		return usage.Snapshot{}, errors.New("Antigravity CLI did not return any supported quota buckets")
	}
	sort.Slice(snapshot.Metrics, func(i, j int) bool { return snapshot.Metrics[i].Label < snapshot.Metrics[j].Label })
	snapshot.Status = usage.StatusForMetrics(snapshot.Metrics)
	return snapshot, nil
}

func (p Provider) fetchStatusLine(fetchedAt time.Time) (usage.Snapshot, error) {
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
