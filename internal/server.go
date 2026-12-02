package internal

import (
	"CurrencyExchangeRateService/internal/config"
	"CurrencyExchangeRateService/internal/storage"
	"CurrencyExchangeRateService/internal/transport/httpgen"
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"
)

func LaunchWithGracefulShutdown(cnf *config.ServiceConfig, extCnf *config.ExternalAPIConfig, updateStorage storage.RateUpdateStorage) {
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

	go func() {
		log.Printf("listening on %s", cnf.Address())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
