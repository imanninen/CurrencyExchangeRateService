package service

import (
	"CurrencyExchangeRateService/internal/storage"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

var ErrQueueFull = errors.New("update queue is full")

type UpdateJob struct {
	ID             uuid.UUID
	BaseCurrency   string
	TargetCurrency string
}

type RateFetcher interface {
	UpdateExchangeRates(ctx context.Context, baseCurrency string, targetCurrencies []string) (*ExchangeRatesResult, error)
}

// UpdateScheduleService runs rate updates in the background with a fixed number of workers.
type UpdateScheduleService struct {
	jobs       chan UpdateJob
	fetcher    RateFetcher
	storage    storage.RateUpdateStorage
	workers    int
	jobTimeout time.Duration
	wg         sync.WaitGroup
}

func NewUpdateScheduleService(fetcher RateFetcher, updateStorage storage.RateUpdateStorage, workers, queueSize int) *UpdateScheduleService {
	return &UpdateScheduleService{
		jobs:       make(chan UpdateJob, queueSize),
		fetcher:    fetcher,
		storage:    updateStorage,
		workers:    workers,
		jobTimeout: 15 * time.Second,
	}
}

func (s *UpdateScheduleService) Start() {
	for range s.workers {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			for job := range s.jobs {
				s.process(job)
			}
		}()
	}
}

func (s *UpdateScheduleService) Schedule(job UpdateJob) error {
	select {
	case s.jobs <- job:
		return nil
	default:
		return ErrQueueFull
	}
}

// Stop closes the queue and waits until the workers have processed the queued jobs.
// It must be called only after nothing calls Schedule anymore (after the HTTP server has stopped).
func (s *UpdateScheduleService) Stop() {
	close(s.jobs)
	s.wg.Wait()
}

func (s *UpdateScheduleService) process(job UpdateJob) {
	ctx, cancel := context.WithTimeout(context.Background(), s.jobTimeout)
	defer cancel()

	now := time.Now().UTC()
	result := storage.RateUpdate{ID: job.ID, Status: storage.StatusFailed, UpdatedAt: &now}

	res, err := s.fetcher.UpdateExchangeRates(ctx, job.BaseCurrency, []string{job.TargetCurrency})
	if err != nil {
		slog.Error("background rate update failed", "update_id", job.ID, "error", err)
	} else if rate, ok := res.Rates[job.TargetCurrency]; !ok {
		slog.Warn("rate not returned by provider", "update_id", job.ID, "pair", job.BaseCurrency+"/"+job.TargetCurrency)
	} else {
		updatedAt := toUTCTime(res.UpdatedAt)
		result.Status, result.Rate, result.UpdatedAt = storage.StatusCompleted, &rate, &updatedAt
	}

	if err := s.storage.UpdateRate(ctx, result); err != nil {
		slog.Error("failed to save rate update result", "update_id", job.ID, "error", err)
		return
	}
	slog.Info("background rate update finished", "update_id", job.ID, "status", result.Status)
}

func toUTCTime(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now().UTC()
	}
	return t.UTC()
}

var ErrNoStoredRate = errors.New("no stored rate is available")

type UpdateScheduler interface {
	Schedule(job UpdateJob) error
}

type RateUpdateService struct {
	storage   storage.RateUpdateStorage
	scheduler UpdateScheduler
	limiter   *rate.Limiter
}

func NewRateUpdateService(updateStorage storage.RateUpdateStorage, scheduler UpdateScheduler, limiter *rate.Limiter) *RateUpdateService {
	return &RateUpdateService{
		storage:   updateStorage,
		scheduler: scheduler,
		limiter:   limiter,
	}
}

func NewUpdateLimiter(requests int, period time.Duration) *rate.Limiter {
	return rate.NewLimiter(rate.Every(period/time.Duration(requests)), requests)
}

func (s *RateUpdateService) RequestUpdate(ctx context.Context, base, target string) (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generate rate update ID: %w", err)
	}

	if !s.limiter.Allow() {
		slog.Info("update limit exceeded, using stored rate", "pair", base+"/"+target)
		if err := s.createFromStoredRate(ctx, id, base, target); err != nil {
			return uuid.Nil, err
		}
		return id, nil
	}

	if err := s.storage.CreateRateUpdate(ctx, storage.RateUpdate{
		ID:             id,
		BaseCurrency:   base,
		TargetCurrency: target,
		Status:         storage.StatusPending,
	}); err != nil {
		return uuid.Nil, fmt.Errorf("store pending rate update: %w", err)
	}

	err = s.scheduler.Schedule(UpdateJob{ID: id, BaseCurrency: base, TargetCurrency: target})
	if errors.Is(err, ErrQueueFull) {
		slog.Warn("update queue is full, using stored rate", "update_id", id)
		if fallbackErr := s.completeFromStoredRate(ctx, id, base, target); fallbackErr != nil {
			return uuid.Nil, fallbackErr
		}
		return id, nil
	}
	if err != nil {
		scheduleErr := fmt.Errorf("schedule rate update: %w", err)
		if markErr := s.markFailed(ctx, id); markErr != nil {
			return uuid.Nil, errors.Join(scheduleErr, markErr)
		}
		return uuid.Nil, scheduleErr
	}

	slog.Info("rate update scheduled", "update_id", id, "pair", base+"/"+target)
	return id, nil
}

func (s *RateUpdateService) createFromStoredRate(ctx context.Context, id uuid.UUID, base, target string) error {
	quote, err := ResolveRate(ctx, s.storage, base, target)
	if err != nil {
		return fmt.Errorf("load stored rate for %s/%s: %w", base, target, err)
	}
	if quote == nil {
		return ErrNoStoredRate
	}

	if err := s.storage.CreateRateUpdate(ctx, storage.RateUpdate{
		ID:             id,
		BaseCurrency:   base,
		TargetCurrency: target,
		Status:         storage.StatusCompleted,
		Rate:           quote.Rate,
		UpdatedAt:      quote.UpdatedAt,
	}); err != nil {
		return fmt.Errorf("store rate update from cached rate: %w", err)
	}
	return nil
}

func (s *RateUpdateService) completeFromStoredRate(ctx context.Context, id uuid.UUID, base, target string) error {
	quote, err := ResolveRate(ctx, s.storage, base, target)
	if err != nil {
		if markErr := s.markFailed(ctx, id); markErr != nil {
			return errors.Join(fmt.Errorf("load stored rate for %s/%s: %w", base, target, err), markErr)
		}
		return fmt.Errorf("load stored rate for %s/%s: %w", base, target, err)
	}
	if quote == nil {
		if err := s.markFailed(ctx, id); err != nil {
			return errors.Join(ErrNoStoredRate, err)
		}
		return ErrNoStoredRate
	}

	if err := s.storage.UpdateRate(ctx, storage.RateUpdate{
		ID:        id,
		Status:    storage.StatusCompleted,
		Rate:      quote.Rate,
		UpdatedAt: quote.UpdatedAt,
	}); err != nil {
		return fmt.Errorf("complete rate update from cached rate: %w", err)
	}
	return nil
}

func (s *RateUpdateService) markFailed(ctx context.Context, id uuid.UUID) error {
	now := time.Now().UTC()
	if err := s.storage.UpdateRate(ctx, storage.RateUpdate{
		ID:        id,
		Status:    storage.StatusFailed,
		UpdatedAt: &now,
	}); err != nil {
		return fmt.Errorf("mark rate update %s as failed: %w", id, err)
	}
	return nil
}
