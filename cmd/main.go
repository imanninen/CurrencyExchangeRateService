package main

import (
	"CurrencyExchangeRateService/internal"
	"CurrencyExchangeRateService/internal/config"
	_ "time/tzdata"
)

func main() {
	cnf, err := config.LoadConfig()
	if err != nil {
		return
	}
	extCnf := config.LoadExternalAPIConfig()

	internal.LaunchWithGracefulShutdown(cnf, extCnf)
}
