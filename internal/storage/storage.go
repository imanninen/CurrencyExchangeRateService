package storage

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
)

var ErrRateUpdateNotFound = errors.New("rate update not found")

// Status values stored in rate_updates.status.
const (
	StatusPending   = "pending"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
)

type RateUpdate struct {
	ID             uuid.UUID
	BaseCurrency   string
	TargetCurrency string
	Status         string
	Rate           *float64
	UpdatedAt      *time.Time
}

type RateUpdateStorage interface {
	CreateRateUpdate(ctx context.Context, update RateUpdate) error

	UpdateRate(ctx context.Context, update RateUpdate) error
	GetRateUpdateByID(ctx context.Context, id uuid.UUID) (*RateUpdate, error)
	GetLatestCompletedRate(ctx context.Context, baseCurrency, targetCurrency string) (*RateUpdate, error)
}

type InMemoryRateUpdateStorage struct {
	lock    sync.RWMutex
	storage map[uuid.UUID]RateUpdate
}

func (s *InMemoryRateUpdateStorage) UpdateRate(ctx context.Context, update RateUpdate) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.lock.Lock()
	defer s.lock.Unlock()

	stored, ok := s.storage[update.ID]
	if !ok {
		return ErrRateUpdateNotFound
	}
	stored.Status = update.Status
	stored.Rate = update.Rate
	stored.UpdatedAt = update.UpdatedAt
	s.storage[update.ID] = cloneRateUpdate(stored)
	return nil
}

func NewInMemoryRateUpdateStorage() *InMemoryRateUpdateStorage {
	return &InMemoryRateUpdateStorage{storage: make(map[uuid.UUID]RateUpdate)}
}

func (s *InMemoryRateUpdateStorage) CreateRateUpdate(ctx context.Context, update RateUpdate) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	s.storage[update.ID] = cloneRateUpdate(update)
	return nil
}

func (s *InMemoryRateUpdateStorage) GetRateUpdateByID(ctx context.Context, id uuid.UUID) (*RateUpdate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.lock.RLock()
	defer s.lock.RUnlock()
	entry, ok := s.storage[id]
	if !ok {
		return nil, nil
	}
	cloned := cloneRateUpdate(entry)
	return &cloned, nil
}

func (s *InMemoryRateUpdateStorage) GetLatestCompletedRate(ctx context.Context, baseCurrency, targetCurrency string) (*RateUpdate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.lock.RLock()
	defer s.lock.RUnlock()

	var latest *RateUpdate
	for _, entry := range s.storage {
		if entry.BaseCurrency != baseCurrency || entry.TargetCurrency != targetCurrency || entry.Status != StatusCompleted || entry.Rate == nil || entry.UpdatedAt == nil {
			continue
		}
		if latest == nil || entry.UpdatedAt.After(*latest.UpdatedAt) {
			cloned := cloneRateUpdate(entry)
			latest = &cloned
		}
	}
	return latest, nil
}

func cloneRateUpdate(update RateUpdate) RateUpdate {
	if update.Rate != nil {
		rate := *update.Rate
		update.Rate = &rate
	}
	if update.UpdatedAt != nil {
		updatedAt := *update.UpdatedAt
		update.UpdatedAt = &updatedAt
	}
	return update
}
