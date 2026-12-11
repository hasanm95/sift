package config

import (
	"fmt"

	"github.com/caarlos0/env"
)

type Config struct {
	DatabaseURL string `env:"DATABASE_URL,required"`
	Port        string `env:"PORT,required"`
	SecretKey   string `env:"SECRET_KEY,required"`
}

func Load() (*Config, error) {
	cfg := &Config{}

	if err := env.Parse(cfg); err != nil {
		return nil, fmt.Errorf("invalid env config: %w", err)
	}

	return cfg, nil
}
