package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config holds everything the server reads from the environment (.env).
// Postgres and BigQuery settings are gone: the app now uses MySQL only.
type Config struct {
	// MySQL (AWS RDS)
	MySQLHost     string
	MySQLPort     string
	MySQLUser     string
	MySQLPassword string
	MySQLDB       string
	MySQLTLS      string // "preferred" (default), "true", "skip-verify" or "false"

	JWTSecret      string
	JWTExpiryHours int

	// HTTP port the API listens on
	Port string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		MySQLHost:     getEnv("MYSQL_HOST", "localhost"),
		MySQLPort:     getEnv("MYSQL_PORT", "3306"),
		MySQLUser:     mustEnv("MYSQL_USER"),
		MySQLPassword: mustEnv("MYSQL_PASSWORD"),
		MySQLDB:       mustEnv("MYSQL_DB"),
		MySQLTLS:      getEnv("MYSQL_TLS", "preferred"),

		JWTSecret:      mustEnv("JWT_SECRET"),
		JWTExpiryHours: getEnvInt("JWT_EXPIRY_HOURS", 24),

		Port: getEnv("PORT", "8080"),
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return n
	}
	return fallback
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		panic(fmt.Sprintf("required environment variable %q is not set", key))
	}
	return v
}
