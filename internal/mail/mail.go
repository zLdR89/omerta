// Package mail sends Omerta's few optional mails (invites, password resets, security
// notices) over SMTP. The connection is always encrypted, and no mail contains financial
// data (Plan 17, ADR-0012).
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

const (
	implicitTLSPort = 465
	sendTimeout     = 15 * time.Second
)

// Config is the SMTP account mails are sent with.
type Config struct {
	Host     string
	Port     int // 465 uses TLS from the start, every other port requires STARTTLS
	Username string
	Password string `json:"-"`
	From     string // address, or `Name <address>`
}

// Sender delivers a plain-text mail to one recipient.
type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

// SMTP is the Sender for a mail server.
type SMTP struct {
	cfg     Config
	from    *netmail.Address
	rootCAs *x509.CertPool // nil: the system's
}

// NewSMTP validates cfg.
func NewSMTP(cfg Config) (*SMTP, error) {
	cfg.Host = strings.TrimSpace(cfg.Host)
	if cfg.Host == "" {
		return nil, errors.New("SMTP host is required")
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return nil, fmt.Errorf("invalid SMTP port %d", cfg.Port)
	}
	from, err := netmail.ParseAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("invalid sender address: %w", err)
	}
	return &SMTP{cfg: cfg, from: from}, nil
}

// ParseRecipient checks a single recipient address and returns it bare.
func ParseRecipient(raw string) (string, error) {
	a, err := netmail.ParseAddress(strings.TrimSpace(raw))
	if err != nil || strings.ContainsAny(a.Address, "\r\n") {
		return "", errors.New("invalid email address")
	}
	return a.Address, nil
}

// Send delivers one mail. It never falls back to an unencrypted connection.
func (s *SMTP) Send(ctx context.Context, to, subject, body string) error {
	rcpt, err := ParseRecipient(to)
	if err != nil {
		return err
	}
	msg, err := s.message(rcpt, subject, body, time.Now())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	tlsCfg := &tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12, RootCAs: s.rootCAs}
	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	var conn net.Conn
	if s.cfg.Port == implicitTLSPort {
		conn, err = (&tls.Dialer{Config: tlsCfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("connect to mail server: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		return fmt.Errorf("mail server greeting: %w", err)
	}
	defer func() { _ = c.Close() }()
	if s.cfg.Port != implicitTLSPort {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("mail server offers no STARTTLS; refusing to send unencrypted")
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("start TLS: %w", err)
		}
	}
	if s.cfg.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)); err != nil {
			return fmt.Errorf("mail server sign-in: %w", err)
		}
	}
	if err := c.Mail(s.from.Address); err != nil {
		return fmt.Errorf("sender refused: %w", err)
	}
	if err := c.Rcpt(rcpt); err != nil {
		return fmt.Errorf("recipient refused: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail refused: %w", err)
	}
	return c.Quit()
}

func (s *SMTP) message(to, subject, body string, now time.Time) ([]byte, error) {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	_, domain, _ := strings.Cut(s.from.Address, "@")
	var b bytes.Buffer
	for _, h := range [][2]string{
		{"From", s.from.String()},
		{"To", (&netmail.Address{Address: to}).String()},
		{"Subject", mime.QEncoding.Encode("utf-8", oneLine(subject))},
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", "<" + hex.EncodeToString(id) + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		b.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	b.WriteString("\r\n")
	w := quotedprintable.NewWriter(&b)
	if _, err := w.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n"))); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// oneLine keeps user-chosen names from adding lines to a mail.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
