package email

import (
	"bytes"
	"context"
	"crypto/tls"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/smtp"
	"strings"
	"time"
)

//go:embed logo.png
var embeddedLogo []byte

type Mailer interface {
	SendVerificationOTP(ctx context.Context, toEmail, username, otp string) error
	IsConfigured() bool
}

type Config struct {
	ResendAPIKey string
	Host         string
	Port         string
	User         string
	Password     string
	From         string
}

type UniversalMailer struct {
	cfg        Config
	httpClient *http.Client
	resendURL  string
}

func NewMailer(cfg Config) Mailer {
	return &UniversalMailer{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		resendURL: "https://api.resend.com/emails",
	}
}

func (m *UniversalMailer) IsConfigured() bool {
	return m.cfg.ResendAPIKey != "" || (m.cfg.Host != "" && m.cfg.User != "" && m.cfg.Password != "") || (m.cfg.Host == "127.0.0.1" || m.cfg.Host == "localhost")
}

func (m *UniversalMailer) SendVerificationOTP(ctx context.Context, toEmail, username, otp string) error {
	toEmail = strings.TrimSpace(toEmail)
	if !m.IsConfigured() {
		log.Printf("[MAILER NOTICE] No email provider configured. Verification code for %s (%s): %s", username, toEmail, otp)
		return nil
	}

	from := m.cfg.From
	if from == "" {
		if m.cfg.ResendAPIKey != "" {
			from = "ChessPasant <onboarding@resend.dev>"
		} else {
			from = "ChessPasant <noreply@chess.yogeshmallik.in>"
		}
	}

	subject := fmt.Sprintf("%s is your ChessPasant verification code", otp)

	htmlBody := fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>ChessPasant Email Verification</title>
</head>
<body style="margin: 0; padding: 0; background-color: #09090b; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif; color: #fafafa;">
  <table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="background-color: #09090b; padding: 40px 10px;">
    <tr>
      <td align="center">
        <table role="presentation" width="100%%" style="max-width: 520px; background-color: #18181b; border: 1px solid #27272a; border-radius: 16px; overflow: hidden; box-shadow: 0 20px 40px rgba(0,0,0,0.6);" cellpadding="0" cellspacing="0">
          <tr>
            <td style="padding: 32px 32px 24px; text-align: center; border-bottom: 1px solid #27272a;">
              <img src="cid:chesspasant-logo" alt="ChessPasant Logo" width="56" height="56" style="display: block; margin: 0 auto 12px; border-radius: 12px; border: 1px solid #3f3f46;" />
              <h1 style="margin: 0; font-size: 24px; font-weight: 800; color: #fafafa; letter-spacing: -0.5px;">
                ChessPasant
              </h1>
              <p style="margin: 6px 0 0; font-size: 13px; color: #a1a1aa;">
                Real-Time Competitive Chess Platform
              </p>
            </td>
          </tr>
          <tr>
            <td style="padding: 32px 32px 28px;">
              <h2 style="margin: 0 0 12px; font-size: 18px; font-weight: 700; color: #fafafa;">
                Welcome, %s!
              </h2>
              <p style="margin: 0 0 24px; font-size: 14px; line-height: 1.5; color: #d4d4d8;">
                Thank you for creating an account on ChessPasant. To verify your email address and activate your account, please enter the one-time code below:
              </p>
              
              <div style="background-color: #09090b; border: 1px solid #3f3f46; border-radius: 12px; padding: 20px; text-align: center; margin-bottom: 24px;">
                <span style="font-size: 36px; font-weight: 900; letter-spacing: 10px; color: #fafafa; font-family: monospace;">
                  %s
                </span>
                <p style="margin: 8px 0 0; font-size: 12px; color: #a1a1aa;">
                  This code expires in <strong>10 minutes</strong>.
                </p>
              </div>

              <p style="margin: 0 0 8px; font-size: 13px; color: #71717a; line-height: 1.4;">
                If you did not attempt to register on ChessPasant, you can safely ignore or delete this email.
              </p>
            </td>
          </tr>
          <tr>
            <td style="background-color: #121216; padding: 20px 32px; text-align: center; border-top: 1px solid #27272a;">
              <p style="margin: 0; font-size: 11px; color: #71717a;">
                &copy; %d ChessPasant. High-Performance Chess Engine &amp; Platform.
              </p>
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`, html.EscapeString(username), otp, time.Now().Year())

	plainText := fmt.Sprintf("Welcome, %s!\n\nYour ChessPasant verification code is: %s\n\nThis code expires in 10 minutes. If you did not request this, please ignore this email.\n\n- The ChessPasant Team", username, otp)

	// 1. Resend HTTP API (Industry-standard proven solution, 100% deliverability over HTTPS)
	if m.cfg.ResendAPIKey != "" {
		return m.sendViaResend(ctx, from, toEmail, subject, htmlBody, plainText)
	}

	// 2. SMTP Transport (Gmail App Password, Brevo, SendGrid, or local relay)
	return m.sendViaSMTP(ctx, from, toEmail, subject, htmlBody, plainText)
}

func (m *UniversalMailer) sendViaResend(ctx context.Context, from, toEmail, subject, html, text string) error {
	payload := map[string]interface{}{
		"from":    from,
		"to":      []string{toEmail},
		"subject": subject,
		"html":    html,
		"text":    text,
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal resend payload: %w", err)
	}

	resendURL := m.resendURL
	if resendURL == "" {
		resendURL = "https://api.resend.com/emails"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, resendURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("failed to create resend request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+m.cfg.ResendAPIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := m.httpClient.Do(req)
	if err != nil {
		log.Printf("[RESEND ERROR] HTTP request failed: %v", err)
		return fmt.Errorf("failed to send via Resend: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		log.Printf("[RESEND ERROR] Resend returned %d: %s", resp.StatusCode, string(respBody))
		return fmt.Errorf("resend email delivery failed with status %d: %s", resp.StatusCode, string(respBody))
	}

	log.Printf("[RESEND SUCCESS] Dispatched verification code to %s", toEmail)
	return nil
}

func (m *UniversalMailer) sendViaSMTP(ctx context.Context, from, toEmail, subject, htmlBody, plainText string) error {
	relatedBoundary := "CHESSPASANT_RELATED_BOUNDARY"
	altBoundary := "CHESSPASANT_MULTIPART_BOUNDARY"
	logoB64 := base64.StdEncoding.EncodeToString(embeddedLogo)
	var wrappedLogo strings.Builder
	for i := 0; i < len(logoB64); i += 76 {
		end := i + 76
		if end > len(logoB64) {
			end = len(logoB64)
		}
		wrappedLogo.WriteString(logoB64[i:end])
		wrappedLogo.WriteString("\r\n")
	}

	msg := fmt.Sprintf("From: %s\r\n"+
		"To: %s\r\n"+
		"Subject: %s\r\n"+
		"MIME-Version: 1.0\r\n"+
		"Content-Type: multipart/related; boundary=%s\r\n\r\n"+
		"--%s\r\n"+
		"Content-Type: multipart/alternative; boundary=%s\r\n\r\n"+
		"--%s\r\n"+
		"Content-Type: text/plain; charset=UTF-8\r\n\r\n"+
		"%s\r\n\r\n"+
		"--%s\r\n"+
		"Content-Type: text/html; charset=UTF-8\r\n\r\n"+
		"%s\r\n\r\n"+
		"--%s--\r\n\r\n"+
		"--%s\r\n"+
		"Content-Type: image/png; name=\"logo.png\"\r\n"+
		"Content-Transfer-Encoding: base64\r\n"+
		"Content-ID: <chesspasant-logo>\r\n"+
		"Content-Disposition: inline; filename=\"logo.png\"\r\n\r\n"+
		"%s"+
		"--%s--\r\n",
		from, toEmail, subject, relatedBoundary,
		relatedBoundary, altBoundary,
		altBoundary, plainText,
		altBoundary, htmlBody,
		altBoundary,
		relatedBoundary, wrappedLogo.String(), relatedBoundary)

	port := m.cfg.Port
	if port == "" {
		port = "587"
	}
	addr := net.JoinHostPort(m.cfg.Host, port)

	// Direct SSL on port 465
	if port == "465" {
		tlsConfig := &tls.Config{
			ServerName: m.cfg.Host,
		}
		conn, err := tls.Dial("tcp", addr, tlsConfig)
		if err != nil {
			return fmt.Errorf("failed to dial SMTP over TLS: %w", err)
		}
		defer conn.Close()

		c, err := smtp.NewClient(conn, m.cfg.Host)
		if err != nil {
			return fmt.Errorf("failed to create SMTP client: %w", err)
		}
		defer c.Close()

		if m.cfg.User != "" && m.cfg.Password != "" {
			auth := smtp.PlainAuth("", m.cfg.User, m.cfg.Password, m.cfg.Host)
			if err := c.Auth(auth); err != nil {
				return fmt.Errorf("SMTP auth failed: %w", err)
			}
		}

		if err := c.Mail(cleanAddress(from)); err != nil {
			return err
		}
		if err := c.Rcpt(toEmail); err != nil {
			return err
		}
		w, err := c.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(msg)); err != nil {
			return err
		}
		return w.Close()
	}

	// Port 587, 25, or standard SMTP with STARTTLS
	c, err := smtp.Dial(addr)
	if err != nil {
		log.Printf("[MAILER ERROR] Failed to connect to SMTP at %s: %v", addr, err)
		return err
	}
	defer c.Close()

	if ok, _ := c.Extension("STARTTLS"); ok {
		tlsConfig := &tls.Config{
			ServerName: m.cfg.Host,
		}
		if m.cfg.Host == "127.0.0.1" || m.cfg.Host == "localhost" {
			tlsConfig.InsecureSkipVerify = true
		}
		if err := c.StartTLS(tlsConfig); err != nil {
			log.Printf("[MAILER ERROR] STARTTLS failed on %s: %v", addr, err)
			return err
		}
	}

	if m.cfg.User != "" && m.cfg.Password != "" {
		auth := smtp.PlainAuth("", m.cfg.User, m.cfg.Password, m.cfg.Host)
		if err := c.Auth(auth); err != nil {
			log.Printf("[MAILER ERROR] SMTP auth failed on %s: %v", addr, err)
			return err
		}
	}

	if err := c.Mail(cleanAddress(from)); err != nil {
		return err
	}
	if err := c.Rcpt(toEmail); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	return w.Close()
}

func cleanAddress(addr string) string {
	if start := strings.Index(addr, "<"); start != -1 {
		if end := strings.Index(addr, ">"); end != -1 && end > start {
			return addr[start+1 : end]
		}
	}
	return addr
}
