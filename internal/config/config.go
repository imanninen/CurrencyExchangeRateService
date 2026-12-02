package config

import (
	"errors"
	"net"
	"os"

	"github.com/joho/godotenv"
)

type ServiceConfig struct {
	ServiceHost string
	ServicePort string
	DatabaseURL string
	LogLevel    string
}

type ExternalAPIConfig struct {
	ExternalAPIKey string
	BaseURL        string
}

func (c *ServiceConfig) Address() string {
	return net.JoinHostPort(c.ServiceHost, c.ServicePort)
}

func LoadConfig() (*ServiceConfig, error) {
	_ = godotenv.Load()

	port := os.Getenv("SERVICE_PORT")
	if port == "" {
		port = "8080"
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return nil, errors.New("DATABASE_URL environment variable is required")
	}
	logLevel := os.Getenv("LOG_LEVEL")
	if logLevel == "" {
		logLevel = "info"
	}
	return &ServiceConfig{
		ServicePort: port,
		ServiceHost: os.Getenv("SERVICE_HOST"),
		DatabaseURL: databaseURL,
		LogLevel:    logLevel,
	}, nil
}

func LoadExternalAPIConfig() *ExternalAPIConfig {
	_ = godotenv.Load()

	externalAPIKey := os.Getenv("EXTERNAL_API_KEY")
	baseURL := "https://api.currencybeacon.com/v1"
	return &ExternalAPIConfig{
		ExternalAPIKey: externalAPIKey,
		BaseURL:        baseURL,
	}
}
