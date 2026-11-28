package auth

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

type mockMailer struct {
	lastEmail string
	lastOTP   string
	err       error
}

func (m *mockMailer) SendVerificationOTP(ctx context.Context, toEmail, username, otp string) error {
	m.lastEmail = toEmail
	m.lastOTP = otp
	return m.err
}

func (m *mockMailer) IsConfigured() bool { return true }

func TestAuthOTPAndRevocationCoverage(t *testing.T) {
	repo := newMockUserRepo()
	svc := NewService(repo, "access-secret-1234567890", "refresh-secret-1234567890")
	svc.SetRedis(nil)
	mailer := &mockMailer{}
	svc.SetMailer(mailer)

	ctx := context.Background()

	// Validation error
	if err := svc.InitiateRegistration(ctx, "", "a@b.com", "pw1234"); err == nil {
		t.Fatal("expected error for empty username")
	}

	// InitiateRegistration
	if err := svc.InitiateRegistration(ctx, "otpuser", "OTPUser@Example.com", "secret123"); err != nil {
		t.Fatalf("InitiateRegistration failed: %v", err)
	}
	if mailer.lastOTP == "" || len(mailer.lastOTP) != 6 {
		t.Fatalf("expected 6-digit OTP, got %q", mailer.lastOTP)
	}

	// ResendRegistrationOTP cooldown check, then backdate LastSentAt to test success
	if err := svc.ResendRegistrationOTP(ctx, "otpuser@example.com"); err == nil {
		t.Fatal("expected 30s cooldown error on immediate resend")
	}
	svc.mu.Lock()
	if p := svc.pendingOTPs["otpuser@example.com"]; p != nil {
		p.CreatedAt = p.CreatedAt.Add(-60 * time.Second)
	}
	svc.mu.Unlock()

	prevOTP := mailer.lastOTP
	if err := svc.ResendRegistrationOTP(ctx, "otpuser@example.com"); err != nil {
		t.Fatalf("ResendRegistrationOTP failed after cooldown: %v", err)
	}
	if len(mailer.lastOTP) != 6 {
		t.Fatalf("expected resent 6-digit OTP, got %q (prev %q)", mailer.lastOTP, prevOTP)
	}
	if err := svc.ResendRegistrationOTP(ctx, "unknown@example.com"); err == nil {
		t.Fatal("expected error resending for unknown email")
	}

	// VerifyRegistrationOTP wrong OTP
	if _, _, err := svc.VerifyRegistrationOTP(ctx, "otpuser@example.com", "000000"); err == nil {
		t.Fatal("expected error for wrong OTP")
	}

	// VerifyRegistrationOTP success
	u, tokens, err := svc.VerifyRegistrationOTP(ctx, "otpuser@example.com", mailer.lastOTP)
	if err != nil || u == nil || tokens == nil || tokens.AccessToken == "" {
		t.Fatalf("VerifyRegistrationOTP failed: u=%v tokens=%v err=%v", u, tokens, err)
	}

	// Duplicate InitiateRegistration
	if err := svc.InitiateRegistration(ctx, "otpuser", "other@example.com", "secret123"); !errors.Is(err, ErrUserAlreadyExists) {
		t.Fatalf("expected ErrUserAlreadyExists for username, got %v", err)
	}
	if err := svc.InitiateRegistration(ctx, "otheruser", "otpuser@example.com", "secret123"); !errors.Is(err, ErrUserAlreadyExists) {
		t.Fatalf("expected ErrUserAlreadyExists for email, got %v", err)
	}

	// Logout & RevokeUserSessions
	svc.Logout(ctx, tokens.AccessToken, tokens.RefreshToken)
	if _, err := svc.ValidateAccessToken(tokens.AccessToken); err == nil {
		t.Fatal("expected revoked access token to fail validation")
	}
	svc.RevokeUserSessions(ctx, u.ID.Hex())

	// generateSecureOTP sanity
	otp := generateSecureOTP()
	if len(otp) != 6 {
		t.Fatalf("generateSecureOTP failed: otp=%q", otp)
	}

	// Mailer failure rollback check
	mailer.err = errors.New("smtp down")
	if err := svc.InitiateRegistration(ctx, "failuser", "fail@example.com", "secret123"); err == nil {
		t.Fatal("expected mailer error")
	}

	// Redis-backed OTP & revocation paths with minimal local RESP mock
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				r := bufio.NewReader(conn)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if strings.HasPrefix(line, "*") {
						// Drain RESP array args
						var n int
						for _, ch := range strings.TrimSpace(line[1:]) {
							n = n*10 + int(ch-'0')
						}
						var cmd string
						for i := 0; i < n; i++ {
							l1, _ := r.ReadString('\n')
							_ = l1
							l2, _ := r.ReadString('\n')
							if i == 0 {
								cmd = strings.ToUpper(strings.TrimSpace(l2))
							}
						}
						switch cmd {
						case "HELLO":
							_, _ = conn.Write([]byte("-ERR unknown command\r\n"))
						case "PING":
							_, _ = conn.Write([]byte("+PONG\r\n"))
						case "GET":
							_, _ = conn.Write([]byte("$-1\r\n"))
						case "EXISTS", "DEL", "SADD", "EXPIRE":
							_, _ = conn.Write([]byte(":1\r\n"))
						case "SMEMBERS":
							_, _ = conn.Write([]byte("*0\r\n"))
						default:
							_, _ = conn.Write([]byte("+OK\r\n"))
						}
					}
				}
			}(c)
		}
	}()

	rdb := redis.NewClient(&redis.Options{Addr: ln.Addr().String(), Protocol: 2})
	defer rdb.Close()
	svc.SetRedis(rdb)
	mailer.err = nil
	_ = svc.InitiateRegistration(ctx, "redisuser", "redis@example.com", "secret123")
	_, _ = svc.getPending(ctx, "redis@example.com")
	svc.deletePending(ctx, "redis@example.com")
	svc.RevokeUserSessions(ctx, u.ID.Hex())
	_ = svc.isTokenRevoked(ctx, "jti-1", u.ID.Hex(), time.Now())
}
