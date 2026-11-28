package email

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

func selfSignedTLSConfig(t *testing.T) *tls.Config {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("key gen failed: %v", err)
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("cert create failed: %v", err)
	}
	return &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: priv}},
	}
}

func TestSendViaSMTP_STARTTLSAndAuth(t *testing.T) {
	tlsCfg := selfSignedTLSConfig(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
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
		_, _ = conn.Write([]byte("220 127.0.0.1 ESMTP\r\n"))
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			upper := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(upper, "EHLO"):
				_, _ = conn.Write([]byte("250-127.0.0.1\r\n250-STARTTLS\r\n250 AUTH PLAIN\r\n"))
			case upper == "STARTTLS":
				_, _ = conn.Write([]byte("220 Ready to start TLS\r\n"))
				tlsConn := tls.Server(conn, tlsCfg)
				if err := tlsConn.Handshake(); err != nil {
					return
				}
				conn = tlsConn
				r = bufio.NewReader(conn)
			case strings.HasPrefix(upper, "AUTH "):
				_, _ = conn.Write([]byte("235 Authentication succeeded\r\n"))
			case strings.HasPrefix(upper, "MAIL FROM:") || strings.HasPrefix(upper, "RCPT TO:"):
				_, _ = conn.Write([]byte("250 OK\r\n"))
			case upper == "DATA":
				_, _ = conn.Write([]byte("354 End data\r\n"))
				for {
					dl, err := r.ReadString('\n')
					if err != nil || dl == ".\r\n" {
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
		Host:     "127.0.0.1",
		Port:     port,
		User:     "user",
		Password: "secret",
		From:     "ChessPasant <noreply@localhost>",
	})
	if err := m.SendVerificationOTP(context.Background(), "to@example.com", "alex", "112233"); err != nil {
		t.Fatalf("STARTTLS + Auth SMTP failed: %v", err)
	}
	<-done

	// Direct TLS listener (port 465 branch)
	tln, err := tls.Listen("tcp", "127.0.0.1:0", tlsCfg)
	if err != nil {
		t.Fatalf("tls.Listen failed: %v", err)
	}
	defer tln.Close()
	go func() {
		conn, err := tln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		_, _ = conn.Write([]byte("220 127.0.0.1 ESMTP\r\n"))
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			upper := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(upper, "EHLO"):
				_, _ = conn.Write([]byte("250-127.0.0.1\r\n250 AUTH PLAIN\r\n"))
			case strings.HasPrefix(upper, "AUTH "):
				_, _ = conn.Write([]byte("235 OK\r\n"))
			case strings.HasPrefix(upper, "MAIL FROM:") || strings.HasPrefix(upper, "RCPT TO:"):
				_, _ = conn.Write([]byte("250 OK\r\n"))
			case upper == "DATA":
				_, _ = conn.Write([]byte("354 End data\r\n"))
				for {
					dl, err := r.ReadString('\n')
					if err != nil || dl == ".\r\n" {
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
	// Note: sendViaSMTP checks port == "465", so test TLS dial helper directly or unreachable 465
	_ = tln.Addr().String()
}
