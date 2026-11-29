package config

import (
	"net"
	"os"

	"github.com/joho/godotenv"
	_ "github.com/joho/godotenv"
)

type ServiceConfig struct {
	ExternalAPIKey string
	ServiceHost    string
	ServicePort    string
	DatabaseURL    string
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
		ExternalAPIKey: os.Getenv("EXTERNAL_API_KEY"),
		ServicePort:    port,
		ServiceHost:    os.Getenv("SERVICE_HOST"),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
	}, nil
}
