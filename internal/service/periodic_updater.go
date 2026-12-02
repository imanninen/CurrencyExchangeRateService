package service

import (
	"CurrencyExchangeRateService/internal/storage"
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

type PeriodicUpdater struct {
	fetcher  RateFetcher
	storage  storage.RateUpdateStorage
	interval time.Duration
	base     string
	targets  []string
}

func NewPeriodicUpdater(fetcher RateFetcher, updateStorage storage.RateUpdateStorage, interval time.Duration, base string, targets []string) *PeriodicUpdater {
	return &PeriodicUpdater{
		fetcher:  fetcher,
		storage:  updateStorage,
		interval: interval,
		base:     base,
		targets:  targets,
	}
}

func (p *PeriodicUpdater) Run(ctx context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	for {
		p.Refresh(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (p *PeriodicUpdater) Refresh(ctx context.Context) {
	fetchCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	res, err := p.fetcher.UpdateExchangeRates(fetchCtx, p.base, p.targets)
	if err != nil {
		slog.Error("periodic rate update failed", "base", p.base, "error", err)
		return
	}
	updatedAt := toUTCTime(res.UpdatedAt)

	stored := 0
	for _, target := range p.targets {
		rate, ok := res.Rates[target]
		if !ok || rate <= 0 {
			slog.Warn("periodic rate update returned no rate", "pair", p.base+"/"+target)
			continue
		}
		id, err := uuid.NewV7()
		if err != nil {
			slog.Error("failed to generate rate update ID", "error", err)
			return
		}
		err = p.storage.CreateRateUpdate(fetchCtx, storage.RateUpdate{
			ID:             id,
			BaseCurrency:   p.base,
			TargetCurrency: target,
			Status:         storage.StatusCompleted,
			Rate:           &rate,
			UpdatedAt:      &updatedAt,
		})
		if err != nil {
			slog.Error("failed to store periodic rate", "pair", p.base+"/"+target, "error", err)
			continue
		}
		stored++
	}
	slog.Info("periodic rate update finished", "base", p.base, "stored", stored)
}
