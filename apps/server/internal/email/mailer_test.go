package email

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIsConfiguredAndCleanAddress(t *testing.T) {
	if NewMailer(Config{}).IsConfigured() {
		t.Fatal("empty config should not be configured")
	}
	if !NewMailer(Config{ResendAPIKey: "re_123"}).IsConfigured() {
		t.Fatal("resend key should mark mailer configured")
	}
	if !NewMailer(Config{Host: "smtp.example.com", User: "u", Password: "p"}).IsConfigured() {
		t.Fatal("full SMTP creds should mark mailer configured")
	}
	if !NewMailer(Config{Host: "localhost"}).IsConfigured() {
		t.Fatal("localhost SMTP should mark mailer configured")
	}
	if !NewMailer(Config{Host: "127.0.0.1"}).IsConfigured() {
		t.Fatal("127.0.0.1 SMTP should mark mailer configured")
	}

	if got := cleanAddress("ChessPasant <noreply@chesspasant.in>"); got != "noreply@chesspasant.in" {
		t.Fatalf("unexpected cleanAddress: %q", got)
	}
	if got := cleanAddress("plain@example.com"); got != "plain@example.com" {
		t.Fatalf("unexpected plain cleanAddress: %q", got)
	}
}

func TestSendVerificationOTP_Unconfigured(t *testing.T) {
	m := NewMailer(Config{})
	if err := m.SendVerificationOTP(context.Background(), " user@example.com ", "alex", "123456"); err != nil {
		t.Fatalf("unconfigured mailer should log and return nil, got %v", err)
	}
}

func TestSendVerificationOTP_ResendPaths(t *testing.T) {
	var captured map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer re_test_key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &captured)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"email_1"}`))
	}))
	defer srv.Close()

	m := NewMailer(Config{ResendAPIKey: "re_test_key"}).(*UniversalMailer)
	m.resendURL = srv.URL

	err := m.SendVerificationOTP(context.Background(), "alex@example.com", "<script>alert(1)</script>", "654321")
	if err != nil {
		t.Fatalf("expected resend success, got %v", err)
	}
	htmlStr, _ := captured["html"].(string)
	if strings.Contains(htmlStr, "<script>") {
		t.Fatalf("expected username to be HTML-escaped, got: %s", htmlStr)
	}
	if !strings.Contains(htmlStr, "&lt;script&gt;") {
		t.Fatalf("expected escaped script tag in HTML body")
	}

	// Error status >= 400
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad"}`))
	}))
	defer errSrv.Close()
	m.resendURL = errSrv.URL
	if err := m.SendVerificationOTP(context.Background(), "alex@example.com", "alex", "654321"); err == nil {
		t.Fatal("expected error on 400 from resend")
	}

	// Transport error
	m.resendURL = "http://127.0.0.1:1"
	if err := m.SendVerificationOTP(context.Background(), "alex@example.com", "alex", "654321"); err == nil {
		t.Fatal("expected transport error on unreachable resend URL")
	}
}

func TestSendVerificationOTP_SMTPSuccessAndErrors(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer ln.Close()

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		_, _ = conn.Write([]byte("220 localhost ESMTP\r\n"))
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			upper := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(upper, "EHLO") || strings.HasPrefix(upper, "HELO"):
				_, _ = conn.Write([]byte("250-localhost\r\n250 OK\r\n"))
			case strings.HasPrefix(upper, "MAIL FROM:") || strings.HasPrefix(upper, "RCPT TO:"):
				_, _ = conn.Write([]byte("250 OK\r\n"))
			case upper == "DATA":
				_, _ = conn.Write([]byte("354 End data\r\n"))
				for {
					dataLine, err := r.ReadString('\n')
					if err != nil || dataLine == ".\r\n" {
						break
					}
				}
				_, _ = conn.Write([]byte("250 Queued\r\n"))
			case upper == "QUIT":
				_, _ = conn.Write([]byte("221 Bye\r\n"))
				return
			default:
				_, _ = conn.Write([]byte("250 OK\r\n"))
			}
		}
	}()

	_, port, _ := net.SplitHostPort(ln.Addr().String())
	m := NewMailer(Config{
		Host: "127.0.0.1",
		Port: port,
	})
	if err := m.SendVerificationOTP(context.Background(), "user@example.com", "alex", "999888"); err != nil {
		t.Fatalf("expected local SMTP send to succeed, got %v", err)
	}
	<-done

	// Unreachable SMTP port 587/custom
	badMailer := NewMailer(Config{Host: "127.0.0.1", Port: "1"})
	if err := badMailer.SendVerificationOTP(context.Background(), "user@example.com", "alex", "999888"); err == nil {
		t.Fatal("expected error for unreachable SMTP port")
	}

	// Unreachable SSL port 465
	sslMailer := NewMailer(Config{Host: "127.0.0.1", Port: "465", User: "u", Password: "p"})
	if err := sslMailer.SendVerificationOTP(context.Background(), "user@example.com", "alex", "999888"); err == nil {
		t.Fatal("expected error for unreachable SSL SMTP port 465")
	}
}
