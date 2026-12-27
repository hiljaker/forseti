package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"APP_ENV", "PORT", "API_PORT", "RUN_WORKER", "LOG_LEVEL", "SHUTDOWN_TIMEOUT", "SESSION_TTL",
		"DATABASE_URL", "DB_MAX_CONNS", "IMPORT_MAX_BYTES", "WEBHOOK_MAX_BYTES",
		"WEBHOOK_SECRET_ALPHA", "WEBHOOK_SECRET_BETA", "WORKER_METRICS_ADDR",
		"MIGRATE_DATABASE_URL",
		"LATE_DATA_MATERIAL_AMOUNT_MINOR", "LATE_DATA_MATERIAL_PERCENT_BPS", "LATE_DATA_MATERIAL_RECORD_COUNT",
		"RABBITMQ_URL", "ALLOWED_ORIGINS", "TRUSTED_PROXIES", "API_RATE_LIMIT_PER_MINUTE", "REGISTRATION_ENABLED",
		"S3_ENDPOINT", "S3_BUCKET", "S3_REGION", "S3_ACCESS_KEY", "S3_SECRET_KEY",
		"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_HEADERS",
	} {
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
	if cfg.RunWorker {
		t.Error("RunWorker = true, want false by default")
	}
	if cfg.LogLevel != LogLevelInfo {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, LogLevelInfo)
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("ShutdownTimeout = %s, want 10s", cfg.ShutdownTimeout)
	}
	if cfg.SessionTTL != defaultSessionTTL {
		t.Errorf("SessionTTL = %s, want %s", cfg.SessionTTL, defaultSessionTTL)
	}
	if cfg.DatabaseURL != defaultDevelopmentDatabaseURL {
		t.Errorf("DatabaseURL = %q, want %q", cfg.DatabaseURL, defaultDevelopmentDatabaseURL)
	}
	if cfg.MigrateDatabaseURL != defaultDevelopmentDatabaseURL {
		t.Errorf("MigrateDatabaseURL = %q, want fallback %q", cfg.MigrateDatabaseURL, defaultDevelopmentDatabaseURL)
	}
	if cfg.DBMaxConns != defaultDBMaxConns {
		t.Errorf("DBMaxConns = %d, want %d", cfg.DBMaxConns, defaultDBMaxConns)
	}
	if cfg.ImportMaxBytes != defaultImportMaxBytes {
		t.Errorf("ImportMaxBytes = %d, want %d", cfg.ImportMaxBytes, defaultImportMaxBytes)
	}
	if cfg.WebhookMaxBytes != defaultWebhookMaxBytes {
		t.Errorf("WebhookMaxBytes = %d, want %d", cfg.WebhookMaxBytes, defaultWebhookMaxBytes)
	}
	if len(cfg.WebhookSecrets) != 0 {
		t.Errorf("WebhookSecrets = %v, want empty", cfg.WebhookSecrets)
	}
	if cfg.WorkerMetricsAddr != defaultWorkerMetricsAddr {
		t.Errorf("WorkerMetricsAddr = %q, want %q", cfg.WorkerMetricsAddr, defaultWorkerMetricsAddr)
	}
	if cfg.S3Configured() {
		t.Error("S3Configured() = true, want false")
	}
	if len(cfg.AllowedOrigins) != 0 || len(cfg.TrustedProxies) != 0 {
		t.Errorf("AllowedOrigins = %v, TrustedProxies = %v, want empty", cfg.AllowedOrigins, cfg.TrustedProxies)
	}
	if cfg.APIRateLimitPerMinute != defaultAPIRateLimitPerMinute {
		t.Errorf("APIRateLimitPerMinute = %d, want %d", cfg.APIRateLimitPerMinute, defaultAPIRateLimitPerMinute)
	}
	if !cfg.RegistrationEnabled {
		t.Error("RegistrationEnabled = false, want true by default")
	}
	if cfg.RabbitMQURL != "" {
		t.Errorf("RabbitMQURL = %q, want empty", cfg.RabbitMQURL)
	}
	if cfg.OTELExporterEndpoint != "" {
		t.Errorf("OTELExporterEndpoint = %q, want empty", cfg.OTELExporterEndpoint)
	}
}

func TestLoadOverrides(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "PRODUCTION")
	t.Setenv("PORT", "9090")
	t.Setenv("RUN_WORKER", "true")
	t.Setenv("LOG_LEVEL", "WARN")
	t.Setenv("SHUTDOWN_TIMEOUT", "5s")
	t.Setenv("SESSION_TTL", "12h")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db:5432/forsetti?sslmode=require")
	t.Setenv("MIGRATE_DATABASE_URL", "postgres://user:pass@db-direct:5432/forsetti?sslmode=require")
	t.Setenv("DB_MAX_CONNS", "25")
	t.Setenv("IMPORT_MAX_BYTES", "1048576")
	t.Setenv("WEBHOOK_MAX_BYTES", "2097152")
	t.Setenv("WEBHOOK_SECRET_ALPHA", "alpha-secret-with-at-least-32-chars")
	t.Setenv("WEBHOOK_SECRET_BETA", "beta-secret-with-at-least-32-chars")
	t.Setenv("WORKER_METRICS_ADDR", ":9191")
	t.Setenv("RABBITMQ_URL", "amqps://user:pass@rabbit.example.test/vhost")
	t.Setenv("ALLOWED_ORIGINS", "https://Dashboard.Example.Test/,https://preview.example.test,https://dashboard.example.test")
	t.Setenv("TRUSTED_PROXIES", "10.0.0.0/8,192.168.1.10")
	t.Setenv("API_RATE_LIMIT_PER_MINUTE", "120")
	t.Setenv("REGISTRATION_ENABLED", "false")
	t.Setenv("S3_ENDPOINT", "https://account.r2.cloudflarestorage.com")
	t.Setenv("S3_BUCKET", "forsetti-raw")
	t.Setenv("S3_REGION", "auto")
	t.Setenv("S3_ACCESS_KEY", "access-key")
	t.Setenv("S3_SECRET_KEY", "secret-key")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://otlp.example.test/otlp")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "Authorization=Bearer token")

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
	if !cfg.RunWorker {
		t.Error("RunWorker = false, want true")
	}
	if cfg.LogLevel != LogLevelWarn {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, LogLevelWarn)
	}
	if cfg.ShutdownTimeout != 5*time.Second {
		t.Errorf("ShutdownTimeout = %s, want 5s", cfg.ShutdownTimeout)
	}
	if cfg.SessionTTL != 12*time.Hour {
		t.Errorf("SessionTTL = %s, want 12h", cfg.SessionTTL)
	}
	if cfg.DatabaseURL != "postgres://user:pass@db:5432/forsetti?sslmode=require" {
		t.Errorf("DatabaseURL = %q, want override", cfg.DatabaseURL)
	}
	if cfg.MigrateDatabaseURL != "postgres://user:pass@db-direct:5432/forsetti?sslmode=require" {
		t.Errorf("MigrateDatabaseURL = %q, want override", cfg.MigrateDatabaseURL)
	}
	if cfg.DBMaxConns != 25 {
		t.Errorf("DBMaxConns = %d, want 25", cfg.DBMaxConns)
	}
	if cfg.ImportMaxBytes != 1048576 {
		t.Errorf("ImportMaxBytes = %d, want 1048576", cfg.ImportMaxBytes)
	}
	if cfg.WebhookMaxBytes != 2097152 {
		t.Errorf("WebhookMaxBytes = %d, want 2097152", cfg.WebhookMaxBytes)
	}
	if cfg.WebhookSecrets["alpha"] != "alpha-secret-with-at-least-32-chars" {
		t.Errorf("WebhookSecrets[alpha] not loaded")
	}
	if cfg.WebhookSecrets["beta"] != "beta-secret-with-at-least-32-chars" {
		t.Errorf("WebhookSecrets[beta] not loaded")
	}
	if cfg.WorkerMetricsAddr != ":9191" {
		t.Errorf("WorkerMetricsAddr = %q, want :9191", cfg.WorkerMetricsAddr)
	}
	if cfg.RabbitMQURL != "amqps://user:pass@rabbit.example.test/vhost" {
		t.Errorf("RabbitMQURL = %q, want override", cfg.RabbitMQURL)
	}
	if len(cfg.AllowedOrigins) != 2 || cfg.AllowedOrigins[0] != "https://dashboard.example.test" || cfg.AllowedOrigins[1] != "https://preview.example.test" {
		t.Errorf("AllowedOrigins = %v, want normalized unique origins", cfg.AllowedOrigins)
	}
	if len(cfg.TrustedProxies) != 2 || cfg.TrustedProxies[0] != "10.0.0.0/8" || cfg.TrustedProxies[1] != "192.168.1.10" {
		t.Errorf("TrustedProxies = %v", cfg.TrustedProxies)
	}
	if cfg.APIRateLimitPerMinute != 120 {
		t.Errorf("APIRateLimitPerMinute = %d, want 120", cfg.APIRateLimitPerMinute)
	}
	if cfg.RegistrationEnabled {
		t.Error("RegistrationEnabled = true, want false override")
	}
	if !cfg.S3Configured() {
		t.Error("S3Configured() = false, want true")
	}
	if cfg.S3Region != "auto" {
		t.Errorf("S3Region = %q, want auto", cfg.S3Region)
	}
	if cfg.OTELExporterEndpoint != "https://otlp.example.test/otlp" {
		t.Errorf("OTELExporterEndpoint = %q, want override", cfg.OTELExporterEndpoint)
	}
	if cfg.OTELExporterHeaders != "Authorization=Bearer token" {
		t.Errorf("OTELExporterHeaders = %q, want override", cfg.OTELExporterHeaders)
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
		{name: "run worker not boolean", key: "RUN_WORKER", value: "sometimes"},
		{name: "port not number", key: "PORT", value: "abc"},
		{name: "port too low", key: "PORT", value: "0"},
		{name: "port too high", key: "PORT", value: "70000"},
		{name: "log level", key: "LOG_LEVEL", value: "verbose"},
		{name: "shutdown duration", key: "SHUTDOWN_TIMEOUT", value: "abc"},
		{name: "shutdown zero", key: "SHUTDOWN_TIMEOUT", value: "0s"},
		{name: "session ttl duration", key: "SESSION_TTL", value: "abc"},
		{name: "session ttl zero", key: "SESSION_TTL", value: "0s"},
		{name: "session ttl negative", key: "SESSION_TTL", value: "-1h"},
		{name: "db max conns not number", key: "DB_MAX_CONNS", value: "abc"},
		{name: "db max conns zero", key: "DB_MAX_CONNS", value: "0"},
		{name: "db max conns negative", key: "DB_MAX_CONNS", value: "-1"},
		{name: "import max bytes not number", key: "IMPORT_MAX_BYTES", value: "abc"},
		{name: "import max bytes zero", key: "IMPORT_MAX_BYTES", value: "0"},
		{name: "import max bytes negative", key: "IMPORT_MAX_BYTES", value: "-1"},
		{name: "webhook max bytes not number", key: "WEBHOOK_MAX_BYTES", value: "abc"},
		{name: "webhook max bytes zero", key: "WEBHOOK_MAX_BYTES", value: "0"},
		{name: "webhook secret too short", key: "WEBHOOK_SECRET_ALPHA", value: "short"},
		{name: "worker metrics addr", key: "WORKER_METRICS_ADDR", value: "not-a-port"},
		{name: "rabbitmq scheme", key: "RABBITMQ_URL", value: "http://rabbit.example.test"},
		{name: "allowed origins invalid", key: "ALLOWED_ORIGINS", value: "not-an-origin"},
		{name: "allowed origins path", key: "ALLOWED_ORIGINS", value: "https://dashboard.example.test/path"},
		{name: "trusted proxies invalid", key: "TRUSTED_PROXIES", value: "not-an-ip"},
		{name: "registration enabled not boolean", key: "REGISTRATION_ENABLED", value: "sometimes"},
		{name: "api rate limit not number", key: "API_RATE_LIMIT_PER_MINUTE", value: "abc"},
		{name: "api rate limit negative", key: "API_RATE_LIMIT_PER_MINUTE", value: "-1"},
		{name: "s3 endpoint invalid", key: "S3_ENDPOINT", value: "not-a-url"},
		{name: "otel endpoint invalid", key: "OTEL_EXPORTER_OTLP_ENDPOINT", value: "not-a-url"},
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

func TestLoadMigrateDatabaseURLFallback(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_URL", "postgres://user:pass@pooler:5432/forsetti?sslmode=require")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.MigrateDatabaseURL != cfg.DatabaseURL {
		t.Errorf("MigrateDatabaseURL = %q, want %q", cfg.MigrateDatabaseURL, cfg.DatabaseURL)
	}
}

func TestLoadProductionRequiresDatabaseURL(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "production")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want error")
	}
}

func TestLoadProductionRequiresAllowedOrigins(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db:5432/forsetti?sslmode=require")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want error for missing ALLOWED_ORIGINS")
	}
}

func TestWebhookSecretValidationDoesNotLeakSecret(t *testing.T) {
	clearEnv(t)
	secret := "short-secret-value-do-not-leak"
	t.Setenv("WEBHOOK_SECRET_ALPHA", secret)

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want short secret validation error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("validation error leaks secret value: %v", err)
	}
}

func TestLoadPartialS3Config(t *testing.T) {
	clearEnv(t)
	t.Setenv("S3_ENDPOINT", "https://account.r2.cloudflarestorage.com")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want error")
	}
}

func TestSlogLevel(t *testing.T) {
	tests := map[LogLevel]slog.Level{
		LogLevelDebug: slog.LevelDebug,
		LogLevelInfo:  slog.LevelInfo,
		LogLevelWarn:  slog.LevelWarn,
		LogLevelError: slog.LevelError,
	}

	for level, want := range tests {
		if got := level.SlogLevel(); got != want {
			t.Errorf("%q.SlogLevel() = %s, want %s", level, got, want)
		}
	}
}

func TestHTTPAddr(t *testing.T) {
	cfg := Config{HTTPPort: 8081}
	if got := cfg.HTTPAddr(); got != ":8081" {
		t.Errorf("HTTPAddr() = %q, want %q", got, ":8081")
	}
}
