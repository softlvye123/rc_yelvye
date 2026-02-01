package main

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr       string
	DBPath         string
	WorkerInterval time.Duration
	MaxRetries     int
	RequestTimeout time.Duration
}

func LoadConfig() Config {
	httpAddr := getEnv("HTTP_ADDR", ":8080")
	dbPath := getEnv("DB_PATH", "./data/notify.db")
	workerInterval := getEnvDuration("WORKER_INTERVAL", 2*time.Second)
	maxRetries := getEnvInt("MAX_RETRIES", 5)
	requestTimeout := getEnvDuration("REQUEST_TIMEOUT", 30*time.Second)

	return Config{
		HTTPAddr:       httpAddr,
		DBPath:         dbPath,
		WorkerInterval: workerInterval,
		MaxRetries:     maxRetries,
		RequestTimeout: requestTimeout,
	}
}

func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return defaultVal
}

func getEnvDuration(key string, defaultVal time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return defaultVal
}
