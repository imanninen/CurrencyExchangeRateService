package internal

import (
	"CurrencyExchangeRateService/internal/config"
	svc "CurrencyExchangeRateService/internal/service"
	"CurrencyExchangeRateService/internal/storage"
	"CurrencyExchangeRateService/internal/transport/httpgen"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

var scheduledTargets = []string{"EUR", "MXN"}

const (
	updateWorkers           = 4
	updateQueueSize         = 100
	updateRateLimit         = 5
	updateRateLimitPeriod   = time.Hour
	scheduledUpdateInterval = time.Hour
)

func LaunchWithGracefulShutdown(cnf *config.ServiceConfig, extCnf *config.ExternalAPIConfig, updateStorage storage.RateUpdateStorage) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	fetcher := svc.NewExternalUpdater(extCnf)

	scheduler := svc.NewUpdateScheduleService(fetcher, updateStorage, updateWorkers, updateQueueSize)
	scheduler.Start()

	periodicCtx, stopPeriodic := context.WithCancel(ctx)
	var periodicDone sync.WaitGroup
	periodic := svc.NewPeriodicUpdater(fetcher, updateStorage, scheduledUpdateInterval, svc.CrossCurrency, scheduledTargets)
	periodicDone.Go(func() { periodic.Run(periodicCtx) })

	defer func() {
		stopPeriodic()
		periodicDone.Wait()
		scheduler.Stop()
		slog.Info("background updates stopped")
	}()

	mux := http.NewServeMux()
	apiService := NewCurrencyExchangeRateService(updateStorage, scheduler, svc.NewUpdateLimiter(updateRateLimit, updateRateLimitPeriod))
	strictHandler := httpgen.NewStrictHandler(apiService, []httpgen.StrictMiddlewareFunc{})

	httpgen.HandlerFromMux(strictHandler, mux)

	srv := &http.Server{
		Addr:         cnf.Address(),
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("HTTP server listening", "address", cnf.Address())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		slog.Error("HTTP server failed", "error", err)
		return err
	case <-ctx.Done():
		slog.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("HTTP server shutdown failed", "error", err)
		return err
	}
	slog.Info("HTTP server stopped")
	return nil
}
