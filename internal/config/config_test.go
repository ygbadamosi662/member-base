package config_test

import (
	"encoding/base64"
	"encoding/hex"
	"testing"

	"member-base/internal/config"
)

func TestParseEncryptionKeyAndLoad(t *testing.T) {
	if k, err := config.ParseEncryptionKey(""); err != nil || k != nil {
		t.Fatalf("expected nil key for empty string, got %v err=%v", k, err)
	}

	raw32 := "12345678901234567890123456789012"
	if k, err := config.ParseEncryptionKey(raw32); err != nil || len(k) != 32 {
		t.Fatalf("expected 32-byte raw key, got len=%d err=%v", len(k), err)
	}
	if k, err := config.ParseEncryptionKey(hex.EncodeToString([]byte(raw32))); err != nil || string(k) != raw32 {
		t.Fatalf("expected 32-byte hex key, got err=%v", err)
	}
	if k, err := config.ParseEncryptionKey(base64.StdEncoding.EncodeToString([]byte(raw32))); err != nil || string(k) != raw32 {
		t.Fatalf("expected 32-byte base64 key, got err=%v", err)
	}
	if _, err := config.ParseEncryptionKey("too-short"); err == nil {
		t.Fatal("expected error for invalid key length")
	}

	t.Setenv("APP_ENV", "production")
	t.Setenv("TOTP_ENCRYPTION_KEY", "")
	if _, err := config.Load(); err == nil {
		t.Fatal("expected error when APP_ENV=production without TOTP_ENCRYPTION_KEY")
	}

	t.Setenv("APP_ENV", "production")
	t.Setenv("TOTP_ENCRYPTION_KEY", hex.EncodeToString([]byte(raw32)))
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_PORT", "587")
	t.Setenv("GOOGLE_CLIENT_ID", "123.apps.googleusercontent.com")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(cfg.TOTPEncryptionKey) != 32 || cfg.SMTPHost != "smtp.example.com" || cfg.SMTPPort != 587 || cfg.GoogleClientID == "" {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}
}
