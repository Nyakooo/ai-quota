package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/nyakooo/ai-quota/internal/provider"
	"github.com/nyakooo/ai-quota/internal/usage"
)

type Service struct {
	providers []provider.Provider
	interval  time.Duration

	pending   sync.Map
	refreshMu sync.Mutex
	mu        sync.RWMutex
	snapshots map[string]usage.Snapshot
	order     []string
	onChange  func()
}

func New(providers []provider.Provider, interval time.Duration) *Service {
	return &Service{
		providers: providers,
		interval:  interval,
		snapshots: make(map[string]usage.Snapshot, len(providers)),
		order:     make([]string, 0, len(providers)),
	}
}

func (s *Service) SetOnChange(onChange func()) {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	s.onChange = onChange
}

func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = s.Refresh(ctx)
		}
	}
}

func (s *Service) Refresh(ctx context.Context) error {
	return s.refresh(ctx, "")
}

func (s *Service) hasProvider(id string) bool {
	for _, p := range s.providers {
		if p.ID() == id {
			return true
		}
	}
	return false
}

func (s *Service) RequestRefresh(ctx context.Context, providerID string) bool {
	if providerID != "" && !s.hasProvider(providerID) {
		return false
	}
	if _, loaded := s.pending.LoadOrStore(providerID, struct{}{}); loaded {
		return false
	}
	go func() {
		defer s.pending.Delete(providerID)
		_ = s.refresh(ctx, providerID)
	}()
	return true
}

func (s *Service) refresh(ctx context.Context, only string) error {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	var failures []error
	for _, p := range s.providers {
		if only != "" && p.ID() != only {
			continue
		}
		fetchedAt := time.Now().UTC()
		snapshot, err := p.Fetch(ctx, fetchedAt)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", p.Name(), err))
			s.mu.Lock()
			previous, exists := s.snapshots[p.ID()]
			if exists && len(previous.Metrics) > 0 {
				previous.Stale = true
				previous.Error = stringPointer(err.Error())
			} else {
				previous = usage.Snapshot{
					SchemaVersion: 1,
					ProviderID:    p.ID(),
					ProviderName:  p.Name(),
					Status:        usage.StatusError,
					FetchedAt:     fetchedAt,
					Metrics:       []usage.Metric{},
					Source:        "unavailable",
					Error:         stringPointer(err.Error()),
				}
			}
			if !exists {
				s.order = append(s.order, p.ID())
			}
			s.snapshots[p.ID()] = previous
			s.mu.Unlock()
			continue
		}

		snapshot.Status = usage.StatusForMetrics(snapshot.Metrics)
		s.mu.Lock()
		if _, exists := s.snapshots[p.ID()]; !exists {
			s.order = append(s.order, p.ID())
		}
		s.snapshots[p.ID()] = snapshot
		s.mu.Unlock()
	}
	if s.onChange != nil {
		s.onChange()
	}
	return errors.Join(failures...)
}

func (s *Service) Snapshots() []usage.Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshots := make([]usage.Snapshot, 0, len(s.order))
	for _, id := range s.order {
		snapshots = append(snapshots, s.snapshots[id])
	}
	return snapshots
}

func (s *Service) SnapshotJSON() (string, error) {
	data, err := json.Marshal(s.Snapshots())
	return string(data), err
}

func stringPointer(value string) *string { return &value }
