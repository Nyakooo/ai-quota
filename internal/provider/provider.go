package provider

import (
	"context"
	"time"

	"github.com/nyakooo/ai-quota/internal/usage"
)

type Provider interface {
	ID() string
	Name() string
	Fetch(context.Context, time.Time) (usage.Snapshot, error)
}
