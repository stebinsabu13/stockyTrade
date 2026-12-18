package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
	"github.com/shopspring/decimal"
)

type Config struct {
	AppEnv        string
	ServerPort    string
	LogLevel      string
	Timezone      *time.Location
	TimezoneName  string
	DBHost        string
	DBPort        string
	DBUser        string
	DBPassword    string
	DBName        string
	DBSSLMode     string
	DBMaxConns    int32
	DBMinConns    int32
	ReplayWindow  time.Duration
	BrokerageRate decimal.Decimal
	STTRate       decimal.Decimal
	GSTRate       decimal.Decimal
}

func LoadConfig() (*Config, error) {
	_ = godotenv.Load()

	tzName := getEnv("APP_TIMEZONE", "Asia/Kolkata")
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		return nil, fmt.Errorf("invalid APP_TIMEZONE %q: %w", tzName, err)
	}

	maxConns, err := parseInt32Env("DB_MAX_CONNS", 20)
	if err != nil {
		return nil, err
	}
	minConns, err := parseInt32Env("DB_MIN_CONNS", 2)
	if err != nil {
		return nil, err
	}
	replayWindowSecs, err := parseInt32Env("REPLAY_WINDOW_SECONDS", 300)
	if err != nil {
		return nil, err
	}
	if replayWindowSecs <= 0 {
		return nil, fmt.Errorf("REPLAY_WINDOW_SECONDS must be positive, got %d", replayWindowSecs)
	}

	brokerageRate, err := parseNonNegativeDecimalEnv("BROKERAGE_RATE", "0.0003")
	if err != nil {
		return nil, err
	}
	sttRate, err := parseNonNegativeDecimalEnv("STT_RATE", "0.001")
	if err != nil {
		return nil, err
	}
	gstRate, err := parseNonNegativeDecimalEnv("GST_RATE", "0.18")
	if err != nil {
		return nil, err
	}

	return &Config{
		AppEnv:        getEnv("APP_ENV", "development"),
		ServerPort:    getEnv("SERVER_PORT", "8080"),
		LogLevel:      getEnv("LOG_LEVEL", "info"),
		Timezone:      loc,
		TimezoneName:  tzName,
		DBHost:        getEnv("DB_HOST", "localhost"),
		DBPort:        getEnv("DB_PORT", "5432"),
		DBUser:        getEnv("DB_USER", "postgres"),
		DBPassword:    getEnv("DB_PASSWORD", "postgres"),
		DBName:        getEnv("DB_NAME", "assignment"),
		DBSSLMode:     getEnv("DB_SSLMODE", "disable"),
		DBMaxConns:    maxConns,
		DBMinConns:    minConns,
		ReplayWindow:  time.Duration(replayWindowSecs) * time.Second,
		BrokerageRate: brokerageRate,
		STTRate:       sttRate,
		GSTRate:       gstRate,
	}, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func parseInt32Env(key string, fallback int32) (int32, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", key, raw, err)
	}
	return int32(v), nil
}

func parseNonNegativeDecimalEnv(key, fallback string) (decimal.Decimal, error) {
	raw := getEnv(key, fallback)
	v, err := decimal.NewFromString(raw)
	if err != nil {
		return decimal.Zero, fmt.Errorf("invalid %s %q: %w", key, raw, err)
	}
	if v.IsNegative() {
		return decimal.Zero, fmt.Errorf("%s must be non-negative, got %s", key, raw)
	}
	return v, nil
}

func (c *Config) DSN() string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=%s",
		c.DBUser, c.DBPassword, c.DBHost, c.DBPort, c.DBName, c.DBSSLMode,
	)
}
