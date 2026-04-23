package config

import (
	"errors"
	"testing"
)

func TestLoad_FillsDefaults(t *testing.T) {
	tests := []struct {
		name    string
		setEnv  map[string]string
		want    *Config
		wantErr error
	}{
		{
			name: "uses defaults when optional env vars are absent",
			setEnv: map[string]string{
				"HUB_DB_URL":        "postgres://user:pass@localhost:5432/db",
				"HUB_REDIS_URL":     "redis://localhost:6379/0",
				"HUB_S3_ENDPOINT":   "localhost:9000",
				"HUB_S3_ACCESS_KEY": "access-key",
				"HUB_S3_SECRET_KEY": "secret-key",
				"HUB_S3_BUCKET":     "bucket",
				"HUB_JWT_SECRET":    "12345678901234567890123456789012",
				"HUB_MASTER_KEY":    "abcdefghijklmnopqrstuvwxyzABCDEF",
			},
			want: &Config{
				HTTPAddr:    ":8081",
				DBURL:       "postgres://user:pass@localhost:5432/db",
				RedisURL:    "redis://localhost:6379/0",
				S3Endpoint:  "localhost:9000",
				S3AccessKey: "access-key",
				S3SecretKey: "secret-key",
				S3Bucket:    "bucket",
				S3UseSSL:    false,
				JWTSecret:   "12345678901234567890123456789012",
				MasterKey:   "abcdefghijklmnopqrstuvwxyzABCDEF",
				LogLevel:    "info",
			},
		},
		{
			name: "uses explicit optional env vars",
			setEnv: map[string]string{
				"HUB_HTTP_ADDR":     "127.0.0.1:9999",
				"HUB_DB_URL":        "postgres://user:pass@localhost:5432/db",
				"HUB_REDIS_URL":     "redis://localhost:6379/0",
				"HUB_S3_ENDPOINT":   "minio.internal:9000",
				"HUB_S3_ACCESS_KEY": "access-key",
				"HUB_S3_SECRET_KEY": "secret-key",
				"HUB_S3_BUCKET":     "bucket",
				"HUB_S3_USE_SSL":    "true",
				"HUB_JWT_SECRET":    "12345678901234567890123456789012",
				"HUB_MASTER_KEY":    "abcdefghijklmnopqrstuvwxyzABCDEF",
				"HUB_LOG_LEVEL":     "debug",
			},
			want: &Config{
				HTTPAddr:    "127.0.0.1:9999",
				DBURL:       "postgres://user:pass@localhost:5432/db",
				RedisURL:    "redis://localhost:6379/0",
				S3Endpoint:  "minio.internal:9000",
				S3AccessKey: "access-key",
				S3SecretKey: "secret-key",
				S3Bucket:    "bucket",
				S3UseSSL:    true,
				JWTSecret:   "12345678901234567890123456789012",
				MasterKey:   "abcdefghijklmnopqrstuvwxyzABCDEF",
				LogLevel:    "debug",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for key, value := range tt.setEnv {
				t.Setenv(key, value)
			}

			got, err := Load()
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Load() error = %v, want %v", err, tt.wantErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if got == nil {
				t.Fatalf("Load() returned nil config")
			}
			if *got != *tt.want {
				t.Fatalf("Load() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestLoad_RequiresSecrets(t *testing.T) {
	tests := []struct {
		name   string
		setEnv map[string]string
	}{
		{
			name: "rejects short jwt secret",
			setEnv: map[string]string{
				"HUB_DB_URL":        "postgres://user:pass@localhost:5432/db",
				"HUB_REDIS_URL":     "redis://localhost:6379/0",
				"HUB_S3_ENDPOINT":   "localhost:9000",
				"HUB_S3_ACCESS_KEY": "access-key",
				"HUB_S3_SECRET_KEY": "secret-key",
				"HUB_S3_BUCKET":     "bucket",
				"HUB_JWT_SECRET":    "too-short",
				"HUB_MASTER_KEY":    "abcdefghijklmnopqrstuvwxyzABCDEF",
			},
		},
		{
			name: "rejects short master key",
			setEnv: map[string]string{
				"HUB_DB_URL":        "postgres://user:pass@localhost:5432/db",
				"HUB_REDIS_URL":     "redis://localhost:6379/0",
				"HUB_S3_ENDPOINT":   "localhost:9000",
				"HUB_S3_ACCESS_KEY": "access-key",
				"HUB_S3_SECRET_KEY": "secret-key",
				"HUB_S3_BUCKET":     "bucket",
				"HUB_JWT_SECRET":    "12345678901234567890123456789012",
				"HUB_MASTER_KEY":    "too-short",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for key, value := range tt.setEnv {
				t.Setenv(key, value)
			}

			_, err := Load()
			if !errors.Is(err, ErrConfigInvalid) {
				t.Fatalf("Load() error = %v, want ErrConfigInvalid", err)
			}
		})
	}
}

func TestLoad_PicksUpAllFields(t *testing.T) {
	tests := []struct {
		name   string
		setEnv map[string]string
		want   *Config
	}{
		{
			name: "reads every field from environment",
			setEnv: map[string]string{
				"HUB_HTTP_ADDR":     ":9090",
				"HUB_DB_URL":        "postgres://hub:hub@localhost:55432/hub",
				"HUB_REDIS_URL":     "redis://localhost:56379/0",
				"HUB_S3_ENDPOINT":   "minio.internal:9000",
				"HUB_S3_ACCESS_KEY": "hubadmin",
				"HUB_S3_SECRET_KEY": "hubadminpw",
				"HUB_S3_BUCKET":     "hub-artifacts",
				"HUB_S3_USE_SSL":    "true",
				"HUB_JWT_SECRET":    "12345678901234567890123456789012",
				"HUB_MASTER_KEY":    "abcdefghijklmnopqrstuvwxyzABCDEF",
				"HUB_LOG_LEVEL":     "warn",
			},
			want: &Config{
				HTTPAddr:    ":9090",
				DBURL:       "postgres://hub:hub@localhost:55432/hub",
				RedisURL:    "redis://localhost:56379/0",
				S3Endpoint:  "minio.internal:9000",
				S3AccessKey: "hubadmin",
				S3SecretKey: "hubadminpw",
				S3Bucket:    "hub-artifacts",
				S3UseSSL:    true,
				JWTSecret:   "12345678901234567890123456789012",
				MasterKey:   "abcdefghijklmnopqrstuvwxyzABCDEF",
				LogLevel:    "warn",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for key, value := range tt.setEnv {
				t.Setenv(key, value)
			}

			got, err := Load()
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if got == nil {
				t.Fatalf("Load() returned nil config")
			}
			if *got != *tt.want {
				t.Fatalf("Load() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
