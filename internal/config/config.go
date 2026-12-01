package config

import (
	"net"
	"os"

	"github.com/joho/godotenv"
)

type ServiceConfig struct {
	ServiceHost string
	ServicePort string
	DatabaseURL string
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

	return &ServiceConfig{
		ServicePort: port,
		ServiceHost: os.Getenv("SERVICE_HOST"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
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
