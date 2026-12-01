package mock

import (
	"context"
	"time"

	"github.com/nyakooo/ai-quota/internal/provider"
	"github.com/nyakooo/ai-quota/internal/usage"
)

type Provider struct {
	id      string
	name    string
	status  usage.Status
	metrics []usage.Metric
}

var _ provider.Provider = Provider{}

func NewCodex() Provider {
	return Provider{
		id:     "openai-codex",
		name:   "OpenAI Codex (mock)",
		status: usage.StatusWarning,
		metrics: []usage.Metric{
			{
				ID: "session", Label: "Session", Used: number(42), Limit: number(100), Remaining: number(58),
				Unit: "percent", UsedPercent: number(42), Period: "rolling",
			},
			{
				ID: "weekly", Label: "Weekly", Used: number(74), Limit: number(100), Remaining: number(26),
				Unit: "percent", UsedPercent: number(74), Period: "weekly",
			},
		},
	}
}

func (p Provider) ID() string   { return p.id }
func (p Provider) Name() string { return p.name }

func (p Provider) Fetch(_ context.Context, fetchedAt time.Time) (usage.Snapshot, error) {
	return usage.Snapshot{
		SchemaVersion: 1,
		ProviderID:    p.id,
		ProviderName:  p.name,
		Status:        p.status,
		FetchedAt:     fetchedAt.UTC(),
		Metrics:       p.metrics,
		Source:        "mock",
	}, nil
}

func number(value float64) *float64 { return &value }
