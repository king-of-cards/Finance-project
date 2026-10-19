package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	// Postgres (kept during the migration, remove once BigQuery is live)
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	JWTSecret      string
	JWTExpiryHours int

	// BigQuery
	BigQueryProjectID     string
	BQAppDataset          string
	BQDestDataset         string
	BQLocation            string
	GoogleCredentialsFile string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnv("DB_PORT", "5432"),
		DBUser:     mustEnv("DB_USER"),
		DBPassword: mustEnv("DB_PASSWORD"),
		DBName:     mustEnv("DB_NAME"),
		DBSSLMode:  getEnv("DB_SSLMODE", "require"),

		JWTSecret:      mustEnv("JWT_SECRET"),
		JWTExpiryHours: getEnvInt("JWT_EXPIRY_HOURS", 24),

		BigQueryProjectID:     mustEnv("BIGQUERY_PROJECT_ID"),
		BQAppDataset:          mustEnv("BQ_APP_DATASET"),
		BQDestDataset:         getEnv("BQ_DEST_DATASET", ""),
		BQLocation:            getEnv("BQ_LOCATION", "asia-south1"),
		GoogleCredentialsFile: mustEnv("GOOGLE_APPLICATION_CREDENTIALS"),
	}

	// Resolve the key file to an absolute path so it works no matter
	// which directory the binary or the tests run from.
	if p := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"); p != "" {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, fmt.Errorf("resolving credentials path: %w", err)
		}
		if _, err := os.Stat(abs); err != nil {
			return nil, fmt.Errorf("credentials file %q: %w", abs, err)
		}
		cfg.GoogleCredentialsFile = abs
	}

	return cfg, nil
}

// DSN builds the Postgres connection string pgx expects.
// Remove together with the Postgres fields after the migration.
func (c *Config) DSN() string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=%s",
		c.DBUser, c.DBPassword, c.DBHost, c.DBPort, c.DBName, c.DBSSLMode,
	)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		panic(fmt.Sprintf("required environment variable %q is not set", key))
	}
	return v
}
