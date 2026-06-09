package config

import (
	"fmt"
	"github.com/joho/godotenv"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port, DatabaseURL, JWTSecret, CardPGPKey, CardHMACSecret, LogLevel string
	SMTPEnabled                                                        bool
	SMTPHost, SMTPUser, SMTPPass, SMTPFrom                             string
	SMTPPort                                                           int
	SchedulerInterval                                                  time.Duration
}

func Load() (*Config, error) {
	_ = godotenv.Load()
	p, _ := strconv.Atoi(get("SMTP_PORT", "587"))
	en, _ := strconv.ParseBool(get("SMTP_ENABLED", "false"))
	d, err := time.ParseDuration(get("SCHEDULER_INTERVAL", "12h"))
	if err != nil {
		return nil, err
	}
	c := &Config{get("APP_PORT", "8080"), os.Getenv("DATABASE_URL"), os.Getenv("JWT_SECRET"), os.Getenv("CARD_PGP_KEY"), os.Getenv("CARD_HMAC_SECRET"), get("LOG_LEVEL", "info"), en, get("SMTP_HOST", ""), get("SMTP_USER", ""), get("SMTP_PASS", ""), get("SMTP_FROM", ""), p, d}
	if c.DatabaseURL == "" || c.JWTSecret == "" || c.CardPGPKey == "" || c.CardHMACSecret == "" {
		return nil, fmt.Errorf("DATABASE_URL, JWT_SECRET, CARD_PGP_KEY and CARD_HMAC_SECRET are required")
	}
	return c, nil
}
func get(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
