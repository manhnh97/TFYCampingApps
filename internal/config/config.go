package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

const DefaultUserAgent = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_3 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.3 Mobile/15E148 Safari/604.1"

type Config struct {
	DatabaseURL     string
	BotToken        string
	AdminUserID     int64
	PollInterval    time.Duration
	FetchWorkers    int
	UserAgent       string
	ShutdownTimeout time.Duration
	HealthAddr      string
	WatchLimit      int
}

func Load() (Config, error) {
	// A missing .env is normal in Docker, where the environment is already set.
	_ = godotenv.Load()
	cfg := Config{
		DatabaseURL:     databaseURL(),
		BotToken:        firstEnv("BOT_TOKEN", "TELEGRAM_BOT_TOKEN"),
		PollInterval:    60 * time.Second,
		FetchWorkers:    4,
		UserAgent:       DefaultUserAgent,
		ShutdownTimeout: 15 * time.Second,
		HealthAddr:      firstEnv("HEALTH_ADDR"),
		WatchLimit:      500,
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DB_USER and DB_PASS are required")
	}
	if cfg.BotToken == "" {
		return Config{}, errors.New("BOT_TOKEN is required")
	}
	if strings.Contains(cfg.BotToken, "\n") || strings.Contains(cfg.BotToken, " ") {
		return Config{}, errors.New("BOT_TOKEN is invalid")
	}
	adminID, err := strconv.ParseInt(firstEnv("ADMIN_USER_ID"), 10, 64)
	if err != nil || adminID <= 0 {
		return Config{}, errors.New("ADMIN_USER_ID must be one Telegram user id")
	}
	cfg.AdminUserID = adminID
	if raw := strings.TrimSpace(firstEnv("CHECK_EVERY", "POLL_INTERVAL")); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < 30*time.Second || d > 24*time.Hour {
			return Config{}, errors.New("CHECK_EVERY must be 30s to 24h")
		}
		cfg.PollInterval = d
	}
	if raw := strings.TrimSpace(firstEnv("WORKERS", "FETCH_WORKERS")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 8 {
			return Config{}, errors.New("WORKERS must be 1 to 8")
		}
		cfg.FetchWorkers = n
	}
	if raw := strings.TrimSpace(firstEnv("USER_AGENT", "TFY_USER_AGENT")); raw != "" {
		if strings.ContainsAny(raw, "\r\n") {
			return Config{}, errors.New("USER_AGENT is invalid")
		}
		cfg.UserAgent = raw
	}
	if raw := strings.TrimSpace(os.Getenv("SHUTDOWN_TIMEOUT")); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < time.Second || d > 2*time.Minute {
			return Config{}, errors.New("SHUTDOWN_TIMEOUT must be 1s to 2m")
		}
		cfg.ShutdownTimeout = d
	}
	return cfg, nil
}

func databaseURL() string {
	if url := firstEnv("DATABASE_URL"); url != "" {
		return url
	}
	user := firstEnv("DB_USER")
	pass := firstEnv("DB_PASS", "DB_PASSWORD")
	host := firstEnv("DB_HOST")
	if host == "" {
		host = "localhost"
	}
	port := firstEnv("DB_PORT")
	if port == "" {
		port = "5432"
	}
	name := firstEnv("DB_NAME")
	if name == "" {
		name = "testflighty_db"
	}
	if user == "" || pass == "" {
		return ""
	}
	return "postgres://" + user + ":" + pass + "@" + host + ":" + port + "/" + name
}

func firstEnv(names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			return value
		}
	}
	return ""
}

func (c Config) IsAdmin(id int64) bool {
	return id == c.AdminUserID
}
