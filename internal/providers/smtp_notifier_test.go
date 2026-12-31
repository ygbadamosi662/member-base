package providers_test

import (
	"bufio"
	"context"
	"net"
	"strconv"
	"strings"
	"testing"

	"member-base/internal/models"
	"member-base/internal/providers"
)

func TestSMTPNotifierSendChallenge(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	defer func() { _ = ln.Close() }()

	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	receivedCh := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		rw := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
		writeLine := func(s string) {
			_, _ = rw.WriteString(s + "\r\n")
			_ = rw.Flush()
		}
		writeLine("220 localhost ESMTP test")
		var body strings.Builder
		inData := false
		for {
			line, err := rw.ReadString('\n')
			if err != nil {
				break
			}
			trimmed := strings.TrimRight(line, "\r\n")
			if inData {
				if trimmed == "." {
					inData = false
					writeLine("250 OK")
					continue
				}
				body.WriteString(trimmed + "\n")
				continue
			}
			upper := strings.ToUpper(trimmed)
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				writeLine("250 localhost")
			case strings.HasPrefix(upper, "MAIL FROM:"), strings.HasPrefix(upper, "RCPT TO:"):
				writeLine("250 OK")
			case upper == "DATA":
				inData = true
				writeLine("354 End data with <CR><LF>.<CR><LF>")
			case upper == "QUIT":
				writeLine("221 Bye")
				receivedCh <- body.String()
				return
			default:
				writeLine("250 OK")
			}
		}
	}()

	notifier, err := providers.NewSMTPNotifier(providers.SMTPConfig{
		Host:          "127.0.0.1",
		Port:          port,
		From:          "noreply@memberbase.test",
		VerifyBaseURL: "https://app.memberbase.test/verify",
	})
	if err != nil {
		t.Fatalf("NewSMTPNotifier: %v", err)
	}

	ctx := context.Background()
	if err := notifier.SendChallenge(ctx, models.NotificationChannelSMS, "+2348031234567", models.AuthenticatorEmailOTP, "123456"); err == nil {
		t.Fatal("expected error for unsupported SMS channel")
	}
	if err := notifier.SendChallenge(ctx, models.NotificationChannelEmail, "bad\r\nheader@example.com", models.AuthenticatorEmailOTP, "123456"); err == nil {
		t.Fatal("expected error for header injection destination")
	}
	if err := notifier.SendChallenge(ctx, models.NotificationChannelEmail, "member@example.com", models.AuthenticatorEmailOTP, "654321"); err != nil {
		t.Fatalf("SendChallenge failed: %v", err)
	}

	msg := <-receivedCh
	if !strings.Contains(msg, "To: member@example.com") || !strings.Contains(msg, "654321") {
		t.Fatalf("unexpected SMTP message:\n%s", msg)
	}
}
