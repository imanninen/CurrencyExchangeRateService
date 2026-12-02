package main

import (
	"CurrencyExchangeRateService/internal"
	"CurrencyExchangeRateService/internal/config"
	"CurrencyExchangeRateService/internal/storage"
	"context"
	"log"
	"time"
	_ "time/tzdata"
)

func main() {
	cnf, err := config.LoadConfig()
	if err != nil {
		log.Fatal(err)
	}
	extCnf := config.LoadExternalAPIConfig()

	connectCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := storage.NewPostgresPool(connectCtx, cnf.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer pool.Close()

	updateStorage := storage.NewPostgresRateUpdateStorage(pool)
	internal.LaunchWithGracefulShutdown(cnf, extCnf, updateStorage)
}
