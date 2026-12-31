package providers

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"member-base/internal/models"
	"member-base/internal/services/establishment"
)

var _ establishment.ChallengeNotifier = (*SMTPNotifier)(nil)

// SMTPConfig configures the SMTP email ChallengeNotifier.
type SMTPConfig struct {
	Host          string
	Port          int
	Username      string
	Password      string
	From          string
	VerifyBaseURL string
}

// SMTPNotifier delivers email OTPs and verification links over SMTP.
type SMTPNotifier struct {
	cfg SMTPConfig
}

// NewSMTPNotifier creates a new SMTP-backed ChallengeNotifier.
func NewSMTPNotifier(cfg SMTPConfig) (*SMTPNotifier, error) {
	cfg.Host = strings.TrimSpace(cfg.Host)
	cfg.From = strings.TrimSpace(cfg.From)
	if cfg.Host == "" {
		return nil, fmt.Errorf("smtp host is required")
	}
	if cfg.Port <= 0 {
		cfg.Port = 587
	}
	if cfg.From == "" {
		cfg.From = cfg.Username
	}
	if cfg.From == "" {
		return nil, fmt.Errorf("smtp from address is required")
	}
	return &SMTPNotifier{cfg: cfg}, nil
}

// SendChallenge delivers an OTP code or verification link to an email destination.
func (n *SMTPNotifier) SendChallenge(
	ctx context.Context,
	channel models.NotificationChannel,
	destination string,
	authType models.AuthenticatorType,
	secretCodeOrToken string,
) error {
	if channel != models.NotificationChannelEmail {
		return fmt.Errorf("smtp notifier does not support channel %q", channel)
	}
	dest := strings.TrimSpace(destination)
	if dest == "" || strings.ContainsAny(dest, "\r\n") {
		return fmt.Errorf("invalid email destination")
	}

	subject, body := n.formatMessage(authType, secretCodeOrToken)
	msg := strings.Join([]string{
		fmt.Sprintf("From: %s", n.cfg.From),
		fmt.Sprintf("To: %s", dest),
		fmt.Sprintf("Subject: %s", subject),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		body,
	}, "\r\n")

	addr := fmt.Sprintf("%s:%d", n.cfg.Host, n.cfg.Port)
	dialCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		dialCtx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	var conn net.Conn
	var err error
	if n.cfg.Port == 465 {
		d := &tls.Dialer{
			NetDialer: &net.Dialer{},
			Config:    &tls.Config{ServerName: n.cfg.Host, MinVersion: tls.VersionTLS12},
		}
		conn, err = d.DialContext(dialCtx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(dialCtx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("dial smtp %s: %w", addr, err)
	}

	client, err := smtp.NewClient(conn, n.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("create smtp client: %w", err)
	}
	defer func() { _ = client.Close() }()

	if n.cfg.Port != 465 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: n.cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
				return fmt.Errorf("smtp starttls: %w", err)
			}
		}
	}

	if n.cfg.Username != "" {
		auth := smtp.PlainAuth("", n.cfg.Username, n.cfg.Password, n.cfg.Host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}

	if err := client.Mail(n.cfg.From); err != nil {
		return fmt.Errorf("smtp MAIL FROM: %w", err)
	}
	if err := client.Rcpt(dest); err != nil {
		return fmt.Errorf("smtp RCPT TO: %w", err)
	}
	wc, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp DATA: %w", err)
	}
	if _, err := wc.Write([]byte(msg)); err != nil {
		_ = wc.Close()
		return fmt.Errorf("smtp write body: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("smtp close data: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("smtp quit: %w", err)
	}
	return nil
}

func (n *SMTPNotifier) formatMessage(authType models.AuthenticatorType, secret string) (string, string) {
	switch authType {
	case models.AuthenticatorEmailVerificationLink:
		linkText := secret
		if base := strings.TrimSpace(n.cfg.VerifyBaseURL); base != "" {
			if u, err := url.Parse(base); err == nil {
				q := u.Query()
				q.Set("token", secret)
				u.RawQuery = q.Encode()
				linkText = u.String()
			}
		}
		return "Your verification link", fmt.Sprintf("Use the following verification link to continue:\n\n%s\n\nIf you did not request this, you can safely ignore this email.", linkText)
	default:
		return "Your verification code", fmt.Sprintf("Your verification code is: %s\n\nThis code expires in 5 minutes.", secret)
	}
}
