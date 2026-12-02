package internal

import (
	"CurrencyExchangeRateService/internal/config"
	"CurrencyExchangeRateService/internal/storage"
	"CurrencyExchangeRateService/internal/transport/httpgen"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os/signal"
	"syscall"
	"time"
)

func LaunchWithGracefulShutdown(cnf *config.ServiceConfig, extCnf *config.ExternalAPIConfig, updateStorage storage.RateUpdateStorage) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	mux := http.NewServeMux()
	service := NewCurrencyExchangeRateService(extCnf, updateStorage)
	strictHandler := httpgen.NewStrictHandler(service, []httpgen.StrictMiddlewareFunc{})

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
