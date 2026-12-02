package storage

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRateUpdateStorage struct {
	pool *pgxpool.Pool
}

func Setup(connectCtx context.Context, url string) *pgxpool.Pool {
	pool, err := NewPostgresPool(connectCtx, url)
	if err != nil {
		// Do not log the underlying error: driver errors can contain the connection URL.
		slog.Error("failed to connect to database")
		os.Exit(1)
	}
	return pool
}

func NewPostgresRateUpdateStorage(pool *pgxpool.Pool) *PostgresRateUpdateStorage {
	return &PostgresRateUpdateStorage{pool: pool}
}

func NewPostgresPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create PostgreSQL connection pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	return pool, nil
}

func (s *PostgresRateUpdateStorage) CreateRateUpdate(ctx context.Context, update RateUpdate) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO rate_updates (id, status, rate, target_currency, base_currency, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, update.ID, update.Status, update.Rate, update.TargetCurrency, update.BaseCurrency, update.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert rate update: %w", err)
	}
	return nil
}

func (s *PostgresRateUpdateStorage) UpdateRate(ctx context.Context, update RateUpdate) error {
	result, err := s.pool.Exec(ctx, `
		UPDATE rate_updates
		SET status = $2, rate = $3, updated_at = $4
		WHERE id = $1
	`, update.ID, update.Status, update.Rate, update.UpdatedAt)
	if err != nil {
		return fmt.Errorf("update rate update: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrRateUpdateNotFound
	}
	return nil
}

func (s *PostgresRateUpdateStorage) GetRateUpdateByID(ctx context.Context, id uuid.UUID) (*RateUpdate, error) {
	update, err := scanRateUpdate(s.pool.QueryRow(ctx, `
		SELECT id, status, rate, target_currency, base_currency, updated_at
		FROM rate_updates
		WHERE id = $1
	`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get rate update by ID: %w", err)
	}
	return &update, nil
}

func (s *PostgresRateUpdateStorage) GetLatestCompletedRate(ctx context.Context, baseCurrency, targetCurrency string) (*RateUpdate, error) {
	update, err := scanRateUpdate(s.pool.QueryRow(ctx, `
		SELECT id, status, rate, target_currency, base_currency, updated_at
		FROM rate_updates
		WHERE base_currency = $1 AND target_currency = $2 AND status = 'completed'
		ORDER BY updated_at DESC, id DESC
		LIMIT 1
	`, baseCurrency, targetCurrency))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get latest completed rate: %w", err)
	}
	return &update, nil
}

func scanRateUpdate(row pgx.Row) (RateUpdate, error) {
	var update RateUpdate
	var rate pgtype.Float8
	var updatedAt pgtype.Timestamptz
	if err := row.Scan(
		&update.ID,
		&update.Status,
		&rate,
		&update.TargetCurrency,
		&update.BaseCurrency,
		&updatedAt,
	); err != nil {
		return RateUpdate{}, err
	}
	if rate.Valid {
		value := rate.Float64
		update.Rate = &value
	}
	if updatedAt.Valid {
		value := updatedAt.Time.In(time.UTC)
		update.UpdatedAt = &value
	}
	return update, nil
}
