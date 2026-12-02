package main

import (
	"CurrencyExchangeRateService/internal"
	"CurrencyExchangeRateService/internal/config"
	"CurrencyExchangeRateService/internal/logging"
	"CurrencyExchangeRateService/internal/storage"
	"context"
	"log/slog"
	"os"
	"time"
	_ "time/tzdata"
)

func main() {
	cnf, err := config.LoadConfig()
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}
	level := logging.Setup(cnf.LogLevel)
	slog.Info("starting service", "address", cnf.Address(), "log_level", level)

	extCnf := config.LoadExternalAPIConfig()
	if extCnf.ExternalAPIKey == "" {
		slog.Warn("EXTERNAL_API_KEY is empty; quote updates will not work")
	}

	connectCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := storage.NewPostgresPool(connectCtx, cnf.DatabaseURL)
	if err != nil {
		// Do not log the underlying error: driver errors can contain the connection URL.
		slog.Error("failed to connect to database")
		os.Exit(1)
	}
	defer pool.Close()
	slog.Info("connected to database")

	updateStorage := storage.NewPostgresRateUpdateStorage(pool)
	if err := internal.LaunchWithGracefulShutdown(cnf, extCnf, updateStorage); err != nil {
		slog.Error("service stopped with an error", "error", err)
		os.Exit(1)
	}
}
