package service

import (
	"CurrencyExchangeRateService/internal/storage"
	"context"

	"github.com/google/uuid"
)

const CrossCurrency = "USD"

// ResolveRate finds the latest stored rate for base/target. It tries, in order:
//  1. the stored pair base/target or the inverted pair target/base (1/rate), whichever is newer;
//  2. a cross rate through CrossCurrency: rate(USD/target) / rate(USD/base).
func ResolveRate(ctx context.Context, st storage.RateUpdateStorage, base, target string) (*storage.RateUpdate, error) {
	quote, err := directOrInverse(ctx, st, base, target)
	if err != nil || quote != nil {
		return quote, err
	}
	if base == CrossCurrency || target == CrossCurrency {
		return nil, nil
	}

	toBase, err := directOrInverse(ctx, st, CrossCurrency, base)
	if err != nil || toBase == nil {
		return nil, err
	}
	toTarget, err := directOrInverse(ctx, st, CrossCurrency, target)
	if err != nil || toTarget == nil {
		return nil, err
	}

	updatedAt := *toBase.UpdatedAt
	if toTarget.UpdatedAt.Before(updatedAt) {
		updatedAt = *toTarget.UpdatedAt
	}
	rate := *toTarget.Rate / *toBase.Rate
	return &storage.RateUpdate{
		ID:             uuid.Nil,
		BaseCurrency:   base,
		TargetCurrency: target,
		Status:         storage.StatusCompleted,
		Rate:           &rate,
		UpdatedAt:      &updatedAt,
	}, nil
}

func directOrInverse(ctx context.Context, st storage.RateUpdateStorage, base, target string) (*storage.RateUpdate, error) {
	direct, err := latestQuote(ctx, st, base, target)
	if err != nil {
		return nil, err
	}
	inverse, err := latestQuote(ctx, st, target, base)
	if err != nil {
		return nil, err
	}
	if inverse != nil {
		inverse = cloneRateUpdate(inverse)
		inverse.BaseCurrency, inverse.TargetCurrency = base, target
		rate := 1 / *inverse.Rate
		inverse.Rate = &rate
	}

	switch {
	case direct == nil:
		return inverse, nil
	case inverse == nil:
		return direct, nil
	case inverse.UpdatedAt.After(*direct.UpdatedAt):
		return inverse, nil
	default:
		return direct, nil
	}
}

func latestQuote(ctx context.Context, st storage.RateUpdateStorage, base, target string) (*storage.RateUpdate, error) {
	entry, err := st.GetLatestCompletedRate(ctx, base, target)
	if err != nil {
		return nil, err
	}

	if entry == nil || entry.Rate == nil || entry.UpdatedAt == nil || *entry.Rate <= 0 {
		return nil, nil
	}
	return entry, nil
}

func cloneRateUpdate(update *storage.RateUpdate) *storage.RateUpdate {
	cloned := *update
	if update.Rate != nil {
		rate := *update.Rate
		cloned.Rate = &rate
	}
	if update.UpdatedAt != nil {
		updatedAt := *update.UpdatedAt
		cloned.UpdatedAt = &updatedAt
	}
	return &cloned
}
