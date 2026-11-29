package main

import (
	"CurrencyExchangeRateService/internal"
	"CurrencyExchangeRateService/internal/config"
)

func main() {
	cnf, err := config.LoadConfig()
	if err != nil {
		return
	}

	internal.LaunchWithGracefulShutdown(cnf)
}
