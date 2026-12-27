package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type AppEnv string

const (
	AppEnvDevelopment AppEnv = "development"
	AppEnvTest        AppEnv = "test"
	AppEnvProduction  AppEnv = "production"
)

type LogLevel string

const (
	LogLevelDebug LogLevel = "debug"
	LogLevelInfo  LogLevel = "info"
	LogLevelWarn  LogLevel = "warn"
	LogLevelError LogLevel = "error"
)

const (
	defaultDevelopmentDatabaseURL  = "postgres://forsetti:forsetti@localhost:5432/forsetti?sslmode=disable" // #nosec G101 -- local development default, not a production secret
	defaultDBMaxConns              = 10
	defaultSessionTTL              = 24 * time.Hour
	defaultImportMaxBytes          = 100 << 20
	defaultWebhookMaxBytes         = 1 << 20
	defaultManualMatchThreshold    = 0
	defaultExceptionCriticalAmount = 100_000_000
	defaultExceptionHighAmount     = 10_000_000
	defaultExceptionVarianceTol    = 0
	defaultLateDataMaterialAmount  = 10_000_000
	defaultLateDataMaterialBps     = 100
	defaultLateDataMaterialRecords = 10
	defaultWorkerMetricsAddr       = ":9091"
	defaultAPIRateLimitPerMinute   = 600
	webhookSecretPrefix            = "WEBHOOK_SECRET_"
)

type Config struct {
	AppEnv                            AppEnv
	HTTPPort                          int
	RunWorker                         bool
	LogLevel                          LogLevel
	ShutdownTimeout                   time.Duration
	SessionTTL                        time.Duration
	DatabaseURL                       string
	MigrateDatabaseURL                string
	DBMaxConns                        int32
	ImportMaxBytes                    int64
	WebhookMaxBytes                   int64
	WebhookSecrets                    map[string]string
	AllowedOrigins                    []string
	TrustedProxies                    []string
	APIRateLimitPerMinute             int
	RegistrationEnabled               bool
	ManualMatchApprovalThresholdMinor int64
	ExceptionCriticalAmountMinor      int64
	ExceptionHighAmountMinor          int64
	ExceptionVarianceToleranceMinor   int64
	LateDataMaterialAmountMinor       int64
	LateDataMaterialPercentBps        int64
	LateDataMaterialRecordCount       int
	WorkerMetricsAddr                 string
	RabbitMQURL                       string
	S3Endpoint                        string
	S3Bucket                          string
	S3Region                          string
	S3AccessKey                       string
	S3SecretKey                       string
	OTELExporterEndpoint              string
	OTELExporterHeaders               string
}

// Load membaca environment, menerapkan default, lalu memvalidasi hasilnya.
// File .env tidak dibaca otomatis; gunakan shell/Compose untuk memuatnya.
func Load() (Config, error) {
	cfg := Config{
		AppEnv:                            AppEnvDevelopment,
		HTTPPort:                          8080,
		LogLevel:                          LogLevelInfo,
		ShutdownTimeout:                   10 * time.Second,
		SessionTTL:                        defaultSessionTTL,
		DBMaxConns:                        defaultDBMaxConns,
		ImportMaxBytes:                    defaultImportMaxBytes,
		WebhookMaxBytes:                   defaultWebhookMaxBytes,
		WebhookSecrets:                    make(map[string]string),
		APIRateLimitPerMinute:             defaultAPIRateLimitPerMinute,
		RegistrationEnabled:               true,
		ManualMatchApprovalThresholdMinor: defaultManualMatchThreshold,
		ExceptionCriticalAmountMinor:      defaultExceptionCriticalAmount,
		ExceptionHighAmountMinor:          defaultExceptionHighAmount,
		ExceptionVarianceToleranceMinor:   defaultExceptionVarianceTol,
		LateDataMaterialAmountMinor:       defaultLateDataMaterialAmount,
		LateDataMaterialPercentBps:        defaultLateDataMaterialBps,
		LateDataMaterialRecordCount:       defaultLateDataMaterialRecords,
		WorkerMetricsAddr:                 defaultWorkerMetricsAddr,
	}

	if value := strings.TrimSpace(os.Getenv("APP_ENV")); value != "" {
		cfg.AppEnv = AppEnv(strings.ToLower(value))
	}
	if value := strings.TrimSpace(os.Getenv("LOG_LEVEL")); value != "" {
		cfg.LogLevel = LogLevel(strings.ToLower(value))
	}

	if value := strings.TrimSpace(os.Getenv("RUN_WORKER")); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("RUN_WORKER must be a boolean: %q", value)
		}
		cfg.RunWorker = parsed
	}

	portValue := strings.TrimSpace(os.Getenv("PORT"))
	if portValue == "" {
		portValue = strings.TrimSpace(os.Getenv("API_PORT"))
	}
	if portValue != "" {
		port, err := strconv.Atoi(portValue)
		if err != nil {
			return Config{}, fmt.Errorf("PORT must be an integer: %q", portValue)
		}
		cfg.HTTPPort = port
	}

	if value := strings.TrimSpace(os.Getenv("SHUTDOWN_TIMEOUT")); value != "" {
		timeout, err := time.ParseDuration(value)
		if err != nil {
			return Config{}, fmt.Errorf("SHUTDOWN_TIMEOUT must be a duration: %q", value)
		}
		cfg.ShutdownTimeout = timeout
	}

	if value := strings.TrimSpace(os.Getenv("SESSION_TTL")); value != "" {
		ttl, err := time.ParseDuration(value)
		if err != nil {
			return Config{}, fmt.Errorf("SESSION_TTL must be a duration: %q", value)
		}
		cfg.SessionTTL = ttl
	}

	cfg.DatabaseURL = strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if cfg.DatabaseURL == "" {
		if cfg.AppEnv == AppEnvProduction {
			return Config{}, fmt.Errorf("DATABASE_URL is required when APP_ENV=production")
		}
		cfg.DatabaseURL = defaultDevelopmentDatabaseURL
	}

	cfg.MigrateDatabaseURL = strings.TrimSpace(os.Getenv("MIGRATE_DATABASE_URL"))
	if cfg.MigrateDatabaseURL == "" {
		cfg.MigrateDatabaseURL = cfg.DatabaseURL
	}

	if value := strings.TrimSpace(os.Getenv("DB_MAX_CONNS")); value != "" {
		maxConns, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return Config{}, fmt.Errorf("DB_MAX_CONNS must be an integer: %q", value)
		}
		cfg.DBMaxConns = int32(maxConns)
	}

	if value := strings.TrimSpace(os.Getenv("WORKER_METRICS_ADDR")); value != "" {
		cfg.WorkerMetricsAddr = value
	}

	if value := strings.TrimSpace(os.Getenv("IMPORT_MAX_BYTES")); value != "" {
		maxBytes, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("IMPORT_MAX_BYTES must be an integer: %q", value)
		}
		cfg.ImportMaxBytes = maxBytes
	}

	if value := strings.TrimSpace(os.Getenv("WEBHOOK_MAX_BYTES")); value != "" {
		maxBytes, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("WEBHOOK_MAX_BYTES must be an integer: %q", value)
		}
		cfg.WebhookMaxBytes = maxBytes
	}

	if value := strings.TrimSpace(os.Getenv("MANUAL_MATCH_APPROVAL_THRESHOLD_MINOR")); value != "" {
		threshold, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("MANUAL_MATCH_APPROVAL_THRESHOLD_MINOR must be an integer: %q", value)
		}
		cfg.ManualMatchApprovalThresholdMinor = threshold
	}
	if value := strings.TrimSpace(os.Getenv("EXCEPTION_CRITICAL_AMOUNT_MINOR")); value != "" {
		threshold, err := strconv.ParseInt(value, 10, 64)
		if err != nil || threshold < 0 {
			return Config{}, fmt.Errorf("EXCEPTION_CRITICAL_AMOUNT_MINOR must be a non-negative integer: %q", value)
		}
		cfg.ExceptionCriticalAmountMinor = threshold
	}
	if value := strings.TrimSpace(os.Getenv("EXCEPTION_HIGH_AMOUNT_MINOR")); value != "" {
		threshold, err := strconv.ParseInt(value, 10, 64)
		if err != nil || threshold < 0 {
			return Config{}, fmt.Errorf("EXCEPTION_HIGH_AMOUNT_MINOR must be a non-negative integer: %q", value)
		}
		cfg.ExceptionHighAmountMinor = threshold
	}
	if value := strings.TrimSpace(os.Getenv("EXCEPTION_VARIANCE_TOLERANCE_MINOR")); value != "" {
		threshold, err := strconv.ParseInt(value, 10, 64)
		if err != nil || threshold < 0 {
			return Config{}, fmt.Errorf("EXCEPTION_VARIANCE_TOLERANCE_MINOR must be a non-negative integer: %q", value)
		}
		cfg.ExceptionVarianceToleranceMinor = threshold
	}
	if value := strings.TrimSpace(os.Getenv("LATE_DATA_MATERIAL_AMOUNT_MINOR")); value != "" {
		threshold, err := strconv.ParseInt(value, 10, 64)
		if err != nil || threshold < 0 {
			return Config{}, fmt.Errorf("LATE_DATA_MATERIAL_AMOUNT_MINOR must be a non-negative integer: %q", value)
		}
		cfg.LateDataMaterialAmountMinor = threshold
	}
	if value := strings.TrimSpace(os.Getenv("LATE_DATA_MATERIAL_PERCENT_BPS")); value != "" {
		threshold, err := strconv.ParseInt(value, 10, 64)
		if err != nil || threshold < 0 {
			return Config{}, fmt.Errorf("LATE_DATA_MATERIAL_PERCENT_BPS must be a non-negative integer: %q", value)
		}
		cfg.LateDataMaterialPercentBps = threshold
	}
	if value := strings.TrimSpace(os.Getenv("LATE_DATA_MATERIAL_RECORD_COUNT")); value != "" {
		threshold, err := strconv.Atoi(value)
		if err != nil || threshold < 1 {
			return Config{}, fmt.Errorf("LATE_DATA_MATERIAL_RECORD_COUNT must be a positive integer: %q", value)
		}
		cfg.LateDataMaterialRecordCount = threshold
	}
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if !ok || !strings.HasPrefix(key, webhookSecretPrefix) {
			continue
		}
		providerCode := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(key, webhookSecretPrefix)))
		secret := strings.TrimSpace(value)
		if providerCode == "" || secret == "" {
			continue
		}
		cfg.WebhookSecrets[providerCode] = secret
	}

	if raw := strings.TrimSpace(os.Getenv("ALLOWED_ORIGINS")); raw != "" {
		origins, err := parseAllowedOrigins(raw)
		if err != nil {
			return Config{}, err
		}
		cfg.AllowedOrigins = origins
	}
	if raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES")); raw != "" {
		proxies, err := parseTrustedProxies(raw)
		if err != nil {
			return Config{}, err
		}
		cfg.TrustedProxies = proxies
	}
	if value := strings.TrimSpace(os.Getenv("API_RATE_LIMIT_PER_MINUTE")); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return Config{}, fmt.Errorf("API_RATE_LIMIT_PER_MINUTE must be an integer: %q", value)
		}
		cfg.APIRateLimitPerMinute = parsed
	}
	if value := strings.TrimSpace(os.Getenv("REGISTRATION_ENABLED")); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("REGISTRATION_ENABLED must be a boolean: %q", value)
		}
		cfg.RegistrationEnabled = parsed
	}

	cfg.RabbitMQURL = strings.TrimSpace(os.Getenv("RABBITMQ_URL"))
	cfg.S3Endpoint = strings.TrimSpace(os.Getenv("S3_ENDPOINT"))
	cfg.S3Bucket = strings.TrimSpace(os.Getenv("S3_BUCKET"))
	cfg.S3Region = strings.TrimSpace(os.Getenv("S3_REGION"))
	cfg.S3AccessKey = strings.TrimSpace(os.Getenv("S3_ACCESS_KEY"))
	cfg.S3SecretKey = strings.TrimSpace(os.Getenv("S3_SECRET_KEY"))
	cfg.OTELExporterEndpoint = strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	cfg.OTELExporterHeaders = strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_HEADERS"))

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) Validate() error {
	switch c.AppEnv {
	case AppEnvDevelopment, AppEnvTest, AppEnvProduction:
	default:
		return fmt.Errorf("APP_ENV must be one of development, test, production: %q", c.AppEnv)
	}

	if c.HTTPPort < 1 || c.HTTPPort > 65535 {
		return fmt.Errorf("HTTP port must be between 1 and 65535: %d", c.HTTPPort)
	}

	switch c.LogLevel {
	case LogLevelDebug, LogLevelInfo, LogLevelWarn, LogLevelError:
	default:
		return fmt.Errorf("LOG_LEVEL must be one of debug, info, warn, error: %q", c.LogLevel)
	}

	if c.ShutdownTimeout <= 0 {
		return fmt.Errorf("SHUTDOWN_TIMEOUT must be greater than zero: %s", c.ShutdownTimeout)
	}

	if c.SessionTTL <= 0 {
		return fmt.Errorf("SESSION_TTL must be greater than zero: %s", c.SessionTTL)
	}

	if c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}

	if c.MigrateDatabaseURL == "" {
		return fmt.Errorf("MIGRATE_DATABASE_URL is required")
	}

	if c.DBMaxConns < 1 {
		return fmt.Errorf("DB_MAX_CONNS must be greater than zero: %d", c.DBMaxConns)
	}

	if c.ImportMaxBytes < 1 {
		return fmt.Errorf("IMPORT_MAX_BYTES must be greater than zero: %d", c.ImportMaxBytes)
	}

	if c.WebhookMaxBytes < 1 {
		return fmt.Errorf("WEBHOOK_MAX_BYTES must be greater than zero: %d", c.WebhookMaxBytes)
	}
	if c.APIRateLimitPerMinute < 0 {
		return fmt.Errorf("API_RATE_LIMIT_PER_MINUTE must not be negative: %d", c.APIRateLimitPerMinute)
	}
	if c.AppEnv == AppEnvProduction && len(c.AllowedOrigins) == 0 {
		return fmt.Errorf("ALLOWED_ORIGINS is required when APP_ENV=production")
	}
	for _, origin := range c.AllowedOrigins {
		if _, ok := normalizeAllowedOrigin(origin); !ok {
			return fmt.Errorf("ALLOWED_ORIGINS contains invalid origin: %q", origin)
		}
	}
	for _, proxy := range c.TrustedProxies {
		if !validTrustedProxy(proxy) {
			return fmt.Errorf("TRUSTED_PROXIES contains invalid IP/CIDR: %q", proxy)
		}
	}
	if c.ManualMatchApprovalThresholdMinor < 0 {
		return fmt.Errorf("MANUAL_MATCH_APPROVAL_THRESHOLD_MINOR must not be negative: %d", c.ManualMatchApprovalThresholdMinor)
	}
	if c.LateDataMaterialAmountMinor < 0 || c.LateDataMaterialPercentBps < 0 || c.LateDataMaterialRecordCount < 1 {
		return fmt.Errorf("late data materiality thresholds are invalid")
	}
	for providerCode, secret := range c.WebhookSecrets {
		if len(secret) < 32 {
			return fmt.Errorf("WEBHOOK_SECRET_%s must be at least 32 characters", strings.ToUpper(providerCode))
		}
	}

	if c.WorkerMetricsAddr != "" {
		if _, _, err := net.SplitHostPort(c.WorkerMetricsAddr); err != nil {
			return fmt.Errorf("WORKER_METRICS_ADDR must be host:port: %q", c.WorkerMetricsAddr)
		}
	}

	if c.RabbitMQURL != "" {
		parsed, err := url.Parse(c.RabbitMQURL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "amqp" && parsed.Scheme != "amqps") {
			return fmt.Errorf("RABBITMQ_URL must be an amqp or amqps URL")
		}
	}

	s3Required := []string{c.S3Endpoint, c.S3Bucket, c.S3AccessKey, c.S3SecretKey}
	s3Set := 0
	for _, value := range s3Required {
		if value != "" {
			s3Set++
		}
	}
	if s3Set > 0 && s3Set < len(s3Required) {
		return fmt.Errorf("S3_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY, and S3_SECRET_KEY must be set together")
	}
	if c.S3Endpoint != "" {
		parsed, err := url.Parse(c.S3Endpoint)
		if err != nil || parsed.Host == "" {
			return fmt.Errorf("S3_ENDPOINT must be a valid URL")
		}
	}

	if c.OTELExporterEndpoint != "" {
		parsed, err := url.Parse(c.OTELExporterEndpoint)
		if err != nil || parsed.Host == "" {
			return fmt.Errorf("OTEL_EXPORTER_OTLP_ENDPOINT must be a valid URL")
		}
	}

	return nil
}

func (c Config) S3Configured() bool {
	return c.S3Endpoint != "" && c.S3Bucket != "" && c.S3AccessKey != "" && c.S3SecretKey != ""
}

func parseAllowedOrigins(raw string) ([]string, error) {
	seen := make(map[string]struct{})
	origins := make([]string, 0)
	for _, part := range strings.Split(raw, ",") {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}
		normalized, ok := normalizeAllowedOrigin(value)
		if !ok {
			return nil, fmt.Errorf("ALLOWED_ORIGINS contains invalid origin: %q", value)
		}
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		origins = append(origins, normalized)
	}
	return origins, nil
}

func normalizeAllowedOrigin(raw string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", false
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return "", false
	}
	return strings.ToLower(parsed.Scheme + "://" + parsed.Host), true
}

func parseTrustedProxies(raw string) ([]string, error) {
	proxies := make([]string, 0)
	for _, part := range strings.Split(raw, ",") {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}
		if !validTrustedProxy(value) {
			return nil, fmt.Errorf("TRUSTED_PROXIES contains invalid IP/CIDR: %q", value)
		}
		proxies = append(proxies, value)
	}
	return proxies, nil
}

func validTrustedProxy(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	if strings.Contains(value, "/") {
		_, _, err := net.ParseCIDR(value)
		return err == nil
	}
	return net.ParseIP(value) != nil
}

func (l LogLevel) SlogLevel() slog.Level {
	switch l {
	case LogLevelDebug:
		return slog.LevelDebug
	case LogLevelWarn:
		return slog.LevelWarn
	case LogLevelError:
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func (c Config) HTTPAddr() string {
	return ":" + strconv.Itoa(c.HTTPPort)
}
