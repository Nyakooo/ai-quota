package codex

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nyakooo/ai-quota/internal/usage"
)

type Provider struct {
	binary string
}

func New(binary string) Provider { return Provider{binary: binary} }

func FindBinary() string {
	if binary, err := exec.LookPath("codex"); err == nil {
		return binary
	}
	const bundled = "/usr/lib/chatgpt/resources/codex"
	if filepath.IsAbs(bundled) {
		return bundled
	}
	return "codex"
}

func (Provider) ID() string   { return "openai-codex" }
func (Provider) Name() string { return "Codex/GPT" }

type rpcMessage struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type rateLimitResponse struct {
	RateLimits struct {
		LimitID   string      `json:"limitId"`
		LimitName string      `json:"limitName"`
		Primary   *rateWindow `json:"primary"`
		Secondary *rateWindow `json:"secondary"`
		Credits   *struct {
			Balance *string `json:"balance"`
		} `json:"credits"`
	} `json:"rateLimits"`
	RateLimitsByID map[string]struct {
		LimitID   string      `json:"limitId"`
		LimitName string      `json:"limitName"`
		Primary   *rateWindow `json:"primary"`
		Secondary *rateWindow `json:"secondary"`
	} `json:"rateLimitsByLimitId"`
}

type rateWindow struct {
	UsedPercent        float64 `json:"usedPercent"`
	WindowDurationMins *int64  `json:"windowDurationMins"`
	ResetsAt           *int64  `json:"resetsAt"`
}

func (p Provider) Fetch(ctx context.Context, fetchedAt time.Time) (usage.Snapshot, error) {
	snapshot := usage.Snapshot{
		SchemaVersion: 1,
		ProviderID:    p.ID(),
		ProviderName:  p.Name(),
		Status:        usage.StatusUnknown,
		FetchedAt:     fetchedAt.UTC(),
		Metrics:       []usage.Metric{},
		Source:        "codex-app-server",
	}
	if p.binary == "" {
		return snapshot, errors.New("Codex CLI was not found; set AIQUOTA_CODEX_BIN")
	}

	readCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(readCtx, p.binary, "app-server", "--stdio")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return snapshot, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return snapshot, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return snapshot, fmt.Errorf("start Codex app-server: %w", err)
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	}()

	writer := bufio.NewWriter(stdin)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	send := func(message any) error {
		if err := json.NewEncoder(writer).Encode(message); err != nil {
			return err
		}
		return writer.Flush()
	}
	readResponse := func(id int) (rpcMessage, error) {
		for scanner.Scan() {
			var message rpcMessage
			if err := json.Unmarshal(scanner.Bytes(), &message); err != nil {
				continue
			}
			if string(message.ID) == strconv.Itoa(id) {
				return message, nil
			}
		}
		if err := scanner.Err(); err != nil {
			return rpcMessage{}, err
		}
		return rpcMessage{}, io.EOF
	}

	if err := send(map[string]any{
		"id": 1, "method": "initialize",
		"params": map[string]any{
			"clientInfo":   map[string]string{"name": "aiquota", "title": "AIQuota", "version": "0.1.0"},
			"capabilities": map[string]bool{"experimentalApi": true},
		},
	}); err != nil {
		return snapshot, err
	}
	if response, err := readResponse(1); err != nil {
		return snapshot, fmt.Errorf("initialize Codex app-server: %w", err)
	} else if response.Error != nil {
		return snapshot, fmt.Errorf("Codex app-server initialization failed: %s", response.Error.Message)
	}
	if err := send(map[string]any{"method": "initialized", "params": map[string]any{}}); err != nil {
		return snapshot, err
	}
	if err := send(map[string]any{"id": 2, "method": "account/rateLimits/read", "params": map[string]any{}}); err != nil {
		return snapshot, err
	}
	response, err := readResponse(2)
	if err != nil {
		return snapshot, fmt.Errorf("read Codex rate limits: %w", err)
	}
	if response.Error != nil {
		return snapshot, fmt.Errorf("read Codex rate limits: %s", response.Error.Message)
	}

	var limits rateLimitResponse
	if err := json.Unmarshal(response.Result, &limits); err != nil {
		return snapshot, fmt.Errorf("decode Codex rate limits: %w", err)
	}
	if len(limits.RateLimitsByID) > 0 {
		for id, bucket := range limits.RateLimitsByID {
			name := bucket.LimitName
			if name == "" {
				name = id
			}
			snapshot.Metrics = append(snapshot.Metrics, windowsToMetrics(name, bucket.Primary, bucket.Secondary)...)
		}
	} else {
		bucket := limits.RateLimits
		name := bucket.LimitName
		if name == "" {
			name = bucket.LimitID
		}
		snapshot.Metrics = append(snapshot.Metrics, windowsToMetrics(name, bucket.Primary, bucket.Secondary)...)
		if bucket.Credits != nil && bucket.Credits.Balance != nil {
			balance, parseErr := strconv.ParseFloat(*bucket.Credits.Balance, 64)
			if parseErr == nil {
				snapshot.Metrics = append(snapshot.Metrics, usage.Metric{ID: "credits", Label: "Credits", Remaining: &balance, Unit: "credits"})
			}
		}
	}
	snapshot.Status = usage.StatusForMetrics(snapshot.Metrics)
	if len(snapshot.Metrics) == 0 {
		return snapshot, errors.New("Codex account returned no quota windows")
	}
	return snapshot, nil
}

func windowsToMetrics(group string, windows ...*rateWindow) []usage.Metric {
	metrics := make([]usage.Metric, 0, len(windows))
	for index, window := range windows {
		if window == nil {
			continue
		}
		label := windowLabel(window.WindowDurationMins, index)
		if group != "" {
			label = group + " · " + label
		}
		used := window.UsedPercent
		remaining := 100 - used
		metric := usage.Metric{
			ID:          strings.ToLower(strings.ReplaceAll(label, " ", "-")),
			Label:       label,
			Used:        &used,
			Limit:       number(100),
			Remaining:   &remaining,
			Unit:        "percent",
			UsedPercent: &used,
		}
		if window.ResetsAt != nil && *window.ResetsAt > 0 {
			reset := time.Unix(*window.ResetsAt, 0).UTC()
			metric.ResetsAt = &reset
		}
		metrics = append(metrics, metric)
	}
	return metrics
}

func windowLabel(minutes *int64, index int) string {
	if minutes != nil {
		switch *minutes {
		case 300:
			return "5 hour"
		case 10080:
			return "Weekly"
		case 43200:
			return "Monthly"
		}
		return fmt.Sprintf("%d min", *minutes)
	}
	if index == 0 {
		return "Primary window"
	}
	return "Secondary window"
}

func number(value float64) *float64 { return &value }
