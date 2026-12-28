package config

import "testing"

func TestRegistrationMode(t *testing.T) {
	for _, c := range []struct {
		mode, disable string
		inviteOnly    bool
	}{
		{"", "", true}, {"invite", "false", true}, {"open", "", false}, {"open", "true", true}, {"", "false", true},
	} {
		t.Setenv("OMERTA_REGISTRATION", c.mode)
		t.Setenv("OMERTA_DISABLE_REGISTRATION", c.disable)
		cfg, err := Load()
		if err != nil || cfg.DisableRegistration != c.inviteOnly {
			t.Errorf("mode=%q disable=%q: invite-only=%v (err %v), want %v", c.mode, c.disable, cfg.DisableRegistration, err, c.inviteOnly)
		}
	}
	t.Setenv("OMERTA_REGISTRATION", "sometimes")
	if _, err := Load(); err == nil {
		t.Error("unknown mode must fail")
	}
}

func TestMailNeedsPublicURL(t *testing.T) {
	t.Setenv("OMERTA_SMTP_HOST", "smtp.example.test")
	t.Setenv("OMERTA_SMTP_FROM", "omerta@example.test")
	if _, err := Load(); err == nil {
		t.Fatal("mailed links need OMERTA_PUBLIC_URL")
	}
	t.Setenv("OMERTA_PUBLIC_URL", "https://omerta.example.test/")
	cfg, err := Load()
	if err != nil || cfg.PublicURL != "https://omerta.example.test" || cfg.SMTPPort != 587 {
		t.Fatalf("cfg = %+v, %v", cfg, err)
	}
	t.Setenv("OMERTA_PUBLIC_URL", "omerta.example.test")
	if _, err := Load(); err == nil {
		t.Fatal("an address without scheme must fail")
	}
}

func TestOIDCNeedsClientAndPublicURL(t *testing.T) {
	t.Setenv("OMERTA_OIDC_ISSUER", "https://id.example.test/")
	if _, err := Load(); err == nil {
		t.Fatal("client id and public URL are required")
	}
	t.Setenv("OMERTA_OIDC_CLIENT_ID", "omerta")
	t.Setenv("OMERTA_PUBLIC_URL", "https://omerta.example.test/")
	cfg, err := Load()
	if err != nil || cfg.OIDCIssuer != "https://id.example.test/" || cfg.OIDCName != "SSO" || cfg.OIDCAutoRegister {
		t.Fatalf("cfg %+v, err %v", cfg, err)
	}
}
