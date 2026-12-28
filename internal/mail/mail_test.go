package mail

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"strings"
	"testing"
	"time"
)

// testServer is a minimal SMTP server on localhost with a self-signed certificate.
type testServer struct {
	port     int
	roots    *x509.CertPool
	starttls bool
	got      chan string // sign-in line, envelope and data of each delivered mail
}

func newTestServer(t *testing.T, starttls bool) *testServer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"}, DNSNames: []string{"localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	s := &testServer{roots: x509.NewCertPool(), starttls: starttls, got: make(chan string, 1)}
	s.roots.AddCert(cert)
	tlsCfg := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	s.port = ln.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(c, tlsCfg)
		}
	}()
	return s
}

func (s *testServer) serve(c net.Conn, tlsCfg *tls.Config) {
	defer func() { _ = c.Close() }()
	r := bufio.NewReader(c)
	say := func(line string) { _, _ = io.WriteString(c, line+"\r\n") }
	say("220 localhost")
	secure := false
	var log strings.Builder
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		switch cmd := strings.ToUpper(strings.Fields(line)[0]); cmd {
		case "EHLO":
			if s.starttls && !secure {
				say("250-localhost")
				say("250 STARTTLS")
			} else {
				say("250-localhost")
				say("250 AUTH PLAIN")
			}
		case "STARTTLS":
			say("220 go")
			tc := tls.Server(c, tlsCfg)
			if tc.Handshake() != nil {
				return
			}
			c, r, secure = tc, bufio.NewReader(tc), true
		case "AUTH", "MAIL", "RCPT":
			log.WriteString(line)
			say("250 ok")
			if cmd == "AUTH" {
				continue
			}
		case "DATA":
			say("354 go")
			for {
				l, err := r.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				log.WriteString(l)
			}
			say("250 ok")
			s.got <- log.String()
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func sender(t *testing.T, s *testServer) *SMTP {
	t.Helper()
	m, err := NewSMTP(Config{Host: "localhost", Port: s.port, From: "Omerta <omerta@example.test>"})
	if err != nil {
		t.Fatal(err)
	}
	m.rootCAs = s.roots
	return m
}

func TestSendRequiresTLS(t *testing.T) {
	plain := newTestServer(t, false)
	if err := sender(t, plain).Send(context.Background(), "sam@example.test", "s", "b"); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("must refuse an unencrypted server: %v", err)
	}
	untrusted := newTestServer(t, true)
	m := sender(t, untrusted)
	m.rootCAs = x509.NewCertPool()
	if err := m.Send(context.Background(), "sam@example.test", "s", "b"); err == nil {
		t.Fatal("must refuse an untrusted certificate")
	}
}

func TestSendInvite(t *testing.T) {
	s := newTestServer(t, true)
	subject, body := Invite("de", "Jörg\r\nBcc: other@example.test", "https://omerta.example.test/invite#abc=def")
	if err := sender(t, s).Send(context.Background(), "Sam <sam@example.test>", subject, body); err != nil {
		t.Fatal(err)
	}
	raw := <-s.got
	_, data, _ := strings.Cut(raw, "RCPT TO:<sam@example.test>\r\n")
	msg, err := netmail.ReadMessage(strings.NewReader(data))
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, raw)
	}
	if msg.Header.Get("Bcc") != "" {
		t.Fatal("a name must not add headers")
	}
	got, _ := io.ReadAll(quotedprintable.NewReader(msg.Body))
	if !strings.Contains(string(got), "https://omerta.example.test/invite#abc=def") || !strings.Contains(string(got), "Jörg Bcc:") {
		t.Fatalf("body = %s", got)
	}
}

func TestTexts(t *testing.T) {
	if Lang("de-DE,de;q=0.9") != "de" || Lang("fr") != "en" || Lang("") != "en" {
		t.Error("language selection")
	}
	for _, lang := range []string{"de", "en"} {
		for _, kind := range []string{NoticeDevicePaired, NoticePasswordChanged, NoticeRemoved, NoticeSSOConnected} {
			s, b := Notice(lang, kind, "X")
			if s == "" || strings.Contains(b, "%!") {
				t.Errorf("%s %s: %q %q", lang, kind, s, b)
			}
		}
	}
	for _, bad := range []string{"", "x", "a@b\r\nBcc: c@d"} {
		if _, err := ParseRecipient(bad); err == nil {
			t.Errorf("recipient %q accepted", bad)
		}
	}
}
