package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

var ErrConfigInvalid = errors.New("config invalid")

type Config struct {
	HTTPAddr    string
	DBURL       string
	RedisURL    string
	S3Endpoint  string
	S3AccessKey string
	S3SecretKey string
	S3Bucket    string
	S3UseSSL    bool
	JWTSecret   string
	MasterKey   string
	LogLevel    string
}

func Load() (*Config, error) {
	cfg := &Config{
		HTTPAddr: defaultString("HUB_HTTP_ADDR", ":8081"),
		LogLevel: defaultString("HUB_LOG_LEVEL", "info"),
	}

	var err error
	if cfg.DBURL, err = requiredString("HUB_DB_URL"); err != nil {
		return nil, err
	}
	if cfg.RedisURL, err = requiredString("HUB_REDIS_URL"); err != nil {
		return nil, err
	}
	if cfg.S3Endpoint, err = requiredString("HUB_S3_ENDPOINT"); err != nil {
		return nil, err
	}
	if cfg.S3AccessKey, err = requiredString("HUB_S3_ACCESS_KEY"); err != nil {
		return nil, err
	}
	if cfg.S3SecretKey, err = requiredString("HUB_S3_SECRET_KEY"); err != nil {
		return nil, err
	}
	if cfg.S3Bucket, err = requiredString("HUB_S3_BUCKET"); err != nil {
		return nil, err
	}
	if cfg.S3UseSSL, err = boolValue("HUB_S3_USE_SSL", false); err != nil {
		return nil, err
	}
	if cfg.JWTSecret, err = requiredString("HUB_JWT_SECRET"); err != nil {
		return nil, err
	}
	if len(cfg.JWTSecret) < 32 {
		return nil, invalidConfig("HUB_JWT_SECRET must be at least 32 characters")
	}
	if cfg.MasterKey, err = requiredString("HUB_MASTER_KEY"); err != nil {
		return nil, err
	}
	if len(cfg.MasterKey) < 32 {
		return nil, invalidConfig("HUB_MASTER_KEY must be at least 32 characters")
	}

	return cfg, nil
}

func defaultString(name, fallback string) string {
	value, ok := os.LookupEnv(name)
	if !ok || value == "" {
		return fallback
	}
	return value
}

func boolValue(name string, fallback bool) (bool, error) {
	value, ok := os.LookupEnv(name)
	if !ok || value == "" {
		return fallback, nil
	}

	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, invalidConfig(fmt.Sprintf("%s must be a boolean", name))
	}
	return parsed, nil
}

func requiredString(name string) (string, error) {
	value, ok := os.LookupEnv(name)
	if !ok || value == "" {
		return "", invalidConfig(fmt.Sprintf("%s is required", name))
	}
	return value, nil
}

func invalidConfig(message string) error {
	return fmt.Errorf("%w: %s", ErrConfigInvalid, message)
}
