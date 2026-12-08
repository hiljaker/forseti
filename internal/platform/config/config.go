package config

import (
	"fmt"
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
	defaultDevelopmentDatabaseURL = "postgres://forseti:forseti@localhost:5432/forseti?sslmode=disable"
	defaultDBMaxConns             = 10
)

type Config struct {
	AppEnv          AppEnv
	HTTPPort        int
	LogLevel        LogLevel
	ShutdownTimeout time.Duration
	DatabaseURL     string
	DBMaxConns      int32
}

// Load membaca environment, menerapkan default, lalu memvalidasi hasilnya.
// File .env tidak dibaca otomatis; gunakan shell/Compose untuk memuatnya.
func Load() (Config, error) {
	cfg := Config{
		AppEnv:          AppEnvDevelopment,
		HTTPPort:        8080,
		LogLevel:        LogLevelInfo,
		ShutdownTimeout: 10 * time.Second,
		DBMaxConns:      defaultDBMaxConns,
	}

	if value := strings.TrimSpace(os.Getenv("APP_ENV")); value != "" {
		cfg.AppEnv = AppEnv(strings.ToLower(value))
	}
	if value := strings.TrimSpace(os.Getenv("LOG_LEVEL")); value != "" {
		cfg.LogLevel = LogLevel(strings.ToLower(value))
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

	cfg.DatabaseURL = strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if cfg.DatabaseURL == "" {
		if cfg.AppEnv == AppEnvProduction {
			return Config{}, fmt.Errorf("DATABASE_URL is required when APP_ENV=production")
		}
		cfg.DatabaseURL = defaultDevelopmentDatabaseURL
	}

	if value := strings.TrimSpace(os.Getenv("DB_MAX_CONNS")); value != "" {
		maxConns, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return Config{}, fmt.Errorf("DB_MAX_CONNS must be an integer: %q", value)
		}
		cfg.DBMaxConns = int32(maxConns)
	}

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

	if c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}

	if c.DBMaxConns < 1 {
		return fmt.Errorf("DB_MAX_CONNS must be greater than zero: %d", c.DBMaxConns)
	}

	return nil
}

func (c Config) HTTPAddr() string {
	return ":" + strconv.Itoa(c.HTTPPort)
}
