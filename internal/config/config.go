package config

import (
	"fmt"

	"github.com/caarlos0/env"
)

type Config struct {
	DatabaseURL string `env:"DATABASE_URL,required"`
	Port        string `env:"PORT,required"`
	SecretKey   string `env:"SECRET_KEY,required"`
	DBMaxConns  int    `env:"DB_MAX_CONNS" envDefault:"20"`

	S3Region          string `env:"S3_REGION" envDefault:"us-east-1"`
	S3Bucket          string `env:"S3_BUCKET" envDefault:"listings-photos"`
	S3Endpoint        string `env:"S3_ENDPOINT,required"`
	S3PublicEndpoint  string `env:"S3_PUBLIC_ENDPOINT"`
	S3AccessKeyID     string `env:"S3_ACCESS_KEY_ID,required"`
	S3SecretAccessKey string `env:"S3_SECRET_ACCESS_KEY,required"`
	S3UsePathStyle    bool   `env:"S3_USE_PATH_STYLE" envDefault:"true"`
}

type WorkerConfig struct {
	DatabaseURL       string `env:"DATABASE_URL,required"`
	DBMaxConns        int    `env:"DB_MAX_CONNS" envDefault:"5"`
	S3Region          string `env:"S3_REGION" envDefault:"us-east-1"`
	S3Bucket          string `env:"S3_BUCKET" envDefault:"listings-photos"`
	S3Endpoint        string `env:"S3_ENDPOINT,required"`
	S3AccessKeyID     string `env:"S3_ACCESS_KEY_ID,required"`
	S3SecretAccessKey string `env:"S3_SECRET_ACCESS_KEY,required"`
	S3UsePathStyle    bool   `env:"S3_USE_PATH_STYLE" envDefault:"true"`
}

func Load() (*Config, error) {
	cfg := &Config{}

	if err := env.Parse(cfg); err != nil {
		return nil, fmt.Errorf("invalid env config: %w", err)
	}

	return cfg, nil
}

func LoadWorker() (*WorkerConfig, error) {
	cfg := &WorkerConfig{}

	if err := env.Parse(cfg); err != nil {
		return nil, fmt.Errorf("invalid env config: %w", err)
	}

	return cfg, nil
}
