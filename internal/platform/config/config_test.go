package config

import (
	"testing"
	"time"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"APP_ENV", "PORT", "API_PORT", "LOG_LEVEL", "SHUTDOWN_TIMEOUT", "DATABASE_URL", "DB_MAX_CONNS"} {
		t.Setenv(key, "")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.AppEnv != AppEnvDevelopment {
		t.Errorf("AppEnv = %q, want %q", cfg.AppEnv, AppEnvDevelopment)
	}
	if cfg.HTTPPort != 8080 {
		t.Errorf("HTTPPort = %d, want 8080", cfg.HTTPPort)
	}
	if cfg.LogLevel != LogLevelInfo {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, LogLevelInfo)
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("ShutdownTimeout = %s, want 10s", cfg.ShutdownTimeout)
	}
	if cfg.DatabaseURL != defaultDevelopmentDatabaseURL {
		t.Errorf("DatabaseURL = %q, want %q", cfg.DatabaseURL, defaultDevelopmentDatabaseURL)
	}
	if cfg.DBMaxConns != defaultDBMaxConns {
		t.Errorf("DBMaxConns = %d, want %d", cfg.DBMaxConns, defaultDBMaxConns)
	}
}

func TestLoadOverrides(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "PRODUCTION")
	t.Setenv("PORT", "9090")
	t.Setenv("LOG_LEVEL", "WARN")
	t.Setenv("SHUTDOWN_TIMEOUT", "5s")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db:5432/forseti?sslmode=require")
	t.Setenv("DB_MAX_CONNS", "25")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.AppEnv != AppEnvProduction {
		t.Errorf("AppEnv = %q, want %q", cfg.AppEnv, AppEnvProduction)
	}
	if cfg.HTTPPort != 9090 {
		t.Errorf("HTTPPort = %d, want 9090", cfg.HTTPPort)
	}
	if cfg.LogLevel != LogLevelWarn {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, LogLevelWarn)
	}
	if cfg.ShutdownTimeout != 5*time.Second {
		t.Errorf("ShutdownTimeout = %s, want 5s", cfg.ShutdownTimeout)
	}
	if cfg.DatabaseURL != "postgres://user:pass@db:5432/forseti?sslmode=require" {
		t.Errorf("DatabaseURL = %q, want override", cfg.DatabaseURL)
	}
	if cfg.DBMaxConns != 25 {
		t.Errorf("DBMaxConns = %d, want 25", cfg.DBMaxConns)
	}
}

func TestLoadPortFallback(t *testing.T) {
	clearEnv(t)
	t.Setenv("API_PORT", "9091")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPPort != 9091 {
		t.Errorf("HTTPPort = %d, want 9091", cfg.HTTPPort)
	}
}

func TestLoadPortPrecedence(t *testing.T) {
	clearEnv(t)
	t.Setenv("PORT", "8081")
	t.Setenv("API_PORT", "9091")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPPort != 8081 {
		t.Errorf("HTTPPort = %d, want 8081", cfg.HTTPPort)
	}
}

func TestLoadInvalid(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "app env", key: "APP_ENV", value: "staging"},
		{name: "port not number", key: "PORT", value: "abc"},
		{name: "port too low", key: "PORT", value: "0"},
		{name: "port too high", key: "PORT", value: "70000"},
		{name: "log level", key: "LOG_LEVEL", value: "verbose"},
		{name: "shutdown duration", key: "SHUTDOWN_TIMEOUT", value: "abc"},
		{name: "shutdown zero", key: "SHUTDOWN_TIMEOUT", value: "0s"},
		{name: "db max conns not number", key: "DB_MAX_CONNS", value: "abc"},
		{name: "db max conns zero", key: "DB_MAX_CONNS", value: "0"},
		{name: "db max conns negative", key: "DB_MAX_CONNS", value: "-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv(tt.key, tt.value)

			if _, err := Load(); err == nil {
				t.Fatal("Load() error = nil, want error")
			}
		})
	}
}

func TestLoadProductionRequiresDatabaseURL(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "production")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want error")
	}
}

func TestHTTPAddr(t *testing.T) {
	cfg := Config{HTTPPort: 8081}
	if got := cfg.HTTPAddr(); got != ":8081" {
		t.Errorf("HTTPAddr() = %q, want %q", got, ":8081")
	}
}
