package config

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds runtime configuration for MemberBase.
type Config struct {
	AppEnv               string
	HTTPPort             string
	TOTPEncryptionKey    []byte
	SMTPHost             string
	SMTPPort             int
	SMTPUsername         string
	SMTPPassword         string
	SMTPFrom             string
	EmailVerifyBaseURL   string
	GoogleClientID       string
}

// Load reads configuration from .env (if present) and environment variables.
func Load() (Config, error) {
	_ = godotenv.Load(".env")

	appEnv := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if appEnv == "" {
		appEnv = "development"
	}

	httpPort := strings.TrimSpace(os.Getenv("HTTP_PORT"))
	if httpPort == "" {
		httpPort = "8080"
	}

	totpKey, err := ParseEncryptionKey(os.Getenv("TOTP_ENCRYPTION_KEY"))
	if err != nil {
		return Config{}, fmt.Errorf("TOTP_ENCRYPTION_KEY: %w", err)
	}
	if appEnv == "production" && len(totpKey) == 0 {
		return Config{}, fmt.Errorf("TOTP_ENCRYPTION_KEY is required when APP_ENV=production")
	}

	smtpPort := 587
	if rawPort := strings.TrimSpace(os.Getenv("SMTP_PORT")); rawPort != "" {
		p, err := strconv.Atoi(rawPort)
		if err != nil || p <= 0 || p > 65535 {
			return Config{}, fmt.Errorf("invalid SMTP_PORT %q", rawPort)
		}
		smtpPort = p
	}

	return Config{
		AppEnv:             appEnv,
		HTTPPort:           httpPort,
		TOTPEncryptionKey:  totpKey,
		SMTPHost:           strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:           smtpPort,
		SMTPUsername:       strings.TrimSpace(os.Getenv("SMTP_USERNAME")),
		SMTPPassword:       os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:           strings.TrimSpace(os.Getenv("SMTP_FROM")),
		EmailVerifyBaseURL: strings.TrimSpace(os.Getenv("EMAIL_VERIFICATION_BASE_URL")),
		GoogleClientID:     strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")),
	}, nil
}

// ParseEncryptionKey parses an AES-256 key from a 32-byte raw string, 64-char hex, or base64 encoding.
// Returns nil, nil when raw is empty.
func ParseEncryptionKey(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	if len(trimmed) == 32 {
		return []byte(trimmed), nil
	}
	if len(trimmed) == 64 {
		if b, err := hex.DecodeString(trimmed); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	if b, err := base64.StdEncoding.DecodeString(trimmed); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(trimmed); err == nil && len(b) == 32 {
		return b, nil
	}
	return nil, fmt.Errorf("must decode to exactly 32 bytes (raw 32 chars, 64-char hex, or base64)")
}
