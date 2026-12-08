package config

import (
"fmt"
"os"
"strconv"
"time"

"github.com/joho/godotenv"
)

type Config struct {
AppPort            string
DBURL              string
WorkerConcurrency  int
WorkerPollInterval time.Duration
HTTPClientTimeout  time.Duration
}

func Load() (*Config, error) {
_ = godotenv.Load()

dbURL := os.Getenv("DB_URL")
if dbURL == "" {
return nil, fmt.Errorf("DB_URL wajib diisi di environment variables")
}

port := getEnvOrDefault("APP_PORT", "8080")
concurrency := getEnvAsInt("WORKER_CONCURRENCY", 10)
pollMs := getEnvAsInt("WORKER_POLL_INTERVAL_MS", 1000)
timeoutSec := getEnvAsInt("HTTP_CLIENT_TIMEOUT_SEC", 10)

return &Config{
AppPort:            port,
DBURL:              dbURL,
WorkerConcurrency:  concurrency,
WorkerPollInterval: time.Duration(pollMs) * time.Millisecond,
HTTPClientTimeout:  time.Duration(timeoutSec) * time.Second,
}, nil
}

func getEnvOrDefault(key, fallback string) string {
if val := os.Getenv(key); val != "" {
return val
}
return fallback
}

func getEnvAsInt(key string, fallback int) int {
valStr := os.Getenv(key)
if valStr == "" {
return fallback
}
val, err := strconv.Atoi(valStr)
if err != nil {
return fallback
}
return val
}