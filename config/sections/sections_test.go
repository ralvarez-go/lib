package sections_test

import (
	"strings"
	"testing"

	"go.ralva.dev/lib/config/sections"
)

func TestIdentityValidate(t *testing.T) {
	t.Parallel()

	valid := sections.Identity{
		URL:          "https://identity.example",
		ClientID:     "client",
		ClientSecret: "secret",
	}
	tests := []struct {
		cfg  *sections.Identity
		name string
		want string
	}{
		{name: "valid", cfg: &valid},
		{name: "missing url", cfg: &sections.Identity{}, want: "identity.url is required"},
		{name: "relative url", cfg: &sections.Identity{URL: "/identity"}, want: "absolute http(s) URL"},
		{
			name: "bad protocol",
			cfg:  &sections.Identity{URL: valid.URL, Protocol: "http2", ClientID: "c", ClientSecret: "s"},
			want: "identity.protocol",
		},
		{
			name: "bad token url",
			cfg: &sections.Identity{
				URL: valid.URL, TokenURL: "not a url", ClientID: "c", ClientSecret: "s",
			},
			want: "identity.token_url",
		},
		{
			name: "missing account",
			cfg:  &sections.Identity{URL: valid.URL},
			want: "identity.client_id is required",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.cfg.Validate()
			if tt.want == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}

				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Validate() = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestIdentityWithDefaults(t *testing.T) {
	t.Parallel()

	got := sections.Identity{ApplicationID: "  app-id  "}.WithDefaults("ralvafi")
	if got.Audience != "ralvafi" {
		t.Errorf("Audience = %q, want ralvafi", got.Audience)
	}
	if got.ApplicationID != "app-id" {
		t.Errorf("ApplicationID = %q, want app-id", got.ApplicationID)
	}

	kept := sections.Identity{Audience: "other"}.WithDefaults("ralvafi")
	if kept.Audience != "other" {
		t.Errorf("Audience = %q, want other", kept.Audience)
	}
}

func TestNATSValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		cfg      sections.NATS
		name     string
		want     string
		notifier bool
	}{
		{name: "off"},
		{
			name:     "events without notifier",
			cfg:      sections.NATS{Events: sections.BusNATS},
			notifier: false,
			want:     "needs the notifier",
		},
		{
			name:     "events with notifier but no connection",
			cfg:      sections.NATS{Events: sections.BusNATS},
			notifier: true,
			want:     "nats.url, nats.user and nats.password_file are required",
		},
		{
			name:     "events complete",
			cfg:      sections.NATS{Events: sections.BusNATS, URL: "nats://nats:4222", User: "u", PasswordFile: "/p"},
			notifier: true,
		},
		{name: "bad events", cfg: sections.NATS{Events: "amqp"}, want: "nats.events"},
		{name: "bad audit sink", cfg: sections.NATS{AuditSink: "file"}, want: "nats.audit_sink"},
		{
			name: "audit needs connection",
			cfg:  sections.NATS{AuditSink: sections.BusNATS},
			want: "nats.url, nats.user and nats.password_file are required",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.cfg.Validate(tt.notifier)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}

				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Validate() = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestNATSValidateAudit(t *testing.T) {
	t.Parallel()

	cfg := sections.NATS{AuditSink: sections.BusNATS}
	if err := cfg.ValidateAudit("finance-platform"); err != nil {
		t.Fatalf("ValidateAudit() = %v, want nil", err)
	}
	if err := cfg.ValidateAudit("Finance Platform"); err == nil {
		t.Fatal("ValidateAudit() = nil, want an error for a code with capitals and a space")
	}
}

func TestNotifierValidateAndWithIdentity(t *testing.T) {
	t.Parallel()

	if err := (sections.Notifier{}).Validate(); err != nil {
		t.Fatalf("disabled Validate() = %v, want nil", err)
	}

	id := sections.Identity{
		URL: "https://identity.example", ClientID: "id-client", ClientSecret: "id-secret", Audience: "app",
	}
	n := sections.Notifier{URL: "https://notifier.example"}.WithIdentity(id)
	if n.ClientID != "id-client" || n.ClientSecret != "id-secret" {
		t.Errorf("client = %q/%q, want the identity account", n.ClientID, n.ClientSecret)
	}
	if n.TokenURL != "https://identity.example/oauth/token" {
		t.Errorf("TokenURL = %q, want the identity token endpoint", n.TokenURL)
	}
	if n.Application != "app" {
		t.Errorf("Application = %q, want app", n.Application)
	}
	if err := n.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}

	if err := (sections.Notifier{URL: "https://notifier.example"}).Validate(); err == nil {
		t.Fatal("Validate() = nil, want missing token/account errors")
	}
	bad := sections.Notifier{ //nolint:gosec // dummy test fixture for Validate()
		URL:          "https://notifier.example",
		GRPCURL:      "nope",
		TokenURL:     "https://i/t",
		ClientID:     "c",
		ClientSecret: "s",
	}
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "notifier.grpc_url") {
		t.Fatalf("Validate() = %v, want a grpc_url error", err)
	}
}

func TestSMTPValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want string
		cfg  sections.SMTP
	}{
		{name: "disabled"},
		{
			name: "valid",
			cfg: sections.SMTP{
				Host: "smtp.example", Port: 587, From: "app@example.com", Username: "u", Password: "p",
			},
		},
		{name: "bad port", cfg: sections.SMTP{Host: "smtp.example", From: "app@example.com"}, want: "smtp.port"},
		{
			name: "bad from",
			cfg:  sections.SMTP{Host: "smtp.example", Port: 587, From: "nope", Username: "u", Password: "p"},
			want: "smtp.from",
		},
		{
			name: "missing credentials",
			cfg:  sections.SMTP{Host: "smtp.example", Port: 587, From: "app@example.com"},
			want: "smtp.username and smtp.password",
		},
		{
			name: "bad tls",
			cfg: sections.SMTP{
				Host: "smtp.example", Port: 587, From: "app@example.com", Username: "u", Password: "p", TLS: "ssl",
			},
			want: "smtp.tls",
		},
		{
			name: "tls none refused remotely",
			cfg:  sections.SMTP{Host: "smtp.example", Port: 25, From: "app@example.com", TLS: sections.SMTPTLSNone},
			want: "smtp.tls=none is refused",
		},
		{
			name: "tls none on mailpit",
			cfg:  sections.SMTP{Host: "mailpit", Port: 1025, From: "app@example.com", TLS: sections.SMTPTLSNone},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.cfg.Validate()
			if tt.want == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}

				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Validate() = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestIsLocalSMTPHost(t *testing.T) {
	t.Parallel()

	for _, host := range []string{"localhost", "127.0.0.1", "::1", "mailpit", "mail.local", "smtp.internal"} {
		if !sections.IsLocalSMTPHost(host) {
			t.Errorf("IsLocalSMTPHost(%q) = false, want true", host)
		}
	}
	for _, host := range []string{"smtp.example.com", "10.0.0.5"} {
		if sections.IsLocalSMTPHost(host) {
			t.Errorf("IsLocalSMTPHost(%q) = true, want false", host)
		}
	}
}

func TestWebPushValidate(t *testing.T) {
	t.Parallel()

	if err := (sections.WebPush{}).Validate(); err != nil {
		t.Fatalf("empty Validate() = %v, want nil", err)
	}
	half := sections.WebPush{PublicKey: "pub"}
	if err := half.Validate(); err == nil {
		t.Fatal("Validate() = nil, want a half-configured keypair error")
	}
	if err := half.ValidateWith(true); err != nil {
		t.Fatalf("ValidateWith(notifier) = %v, want nil for a public key alone", err)
	}
	missingSubject := sections.WebPush{PublicKey: "pub", PrivateKey: "priv"}
	if err := missingSubject.Validate(); err == nil || !strings.Contains(err.Error(), "push.subject") {
		t.Fatalf("Validate() = %v, want a subject error", err)
	}
	complete := sections.WebPush{PublicKey: "pub", PrivateKey: "priv", Subject: "mailto:a@b.c"}
	if err := complete.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
}

func TestValkeyEnabled(t *testing.T) {
	t.Parallel()

	if (sections.Valkey{}).Enabled() {
		t.Error("empty Valkey is enabled")
	}
	if !(sections.Valkey{DSN: "redis://localhost:6379/0"}).Enabled() {
		t.Error("Valkey with a DSN is not enabled")
	}
}

func TestIdentityEffectiveTokenURL(t *testing.T) {
	t.Parallel()

	if got := (sections.Identity{URL: "https://id.example/"}).EffectiveTokenURL(); got != "https://id.example/oauth/token" {
		t.Errorf("derived EffectiveTokenURL() = %q", got)
	}
	explicit := sections.Identity{ //nolint:gosec // dummy test fixture URL
		URL:      "https://id.example/",
		TokenURL: "https://tok.example/t",
	}
	if got := explicit.EffectiveTokenURL(); got != "https://tok.example/t" {
		t.Errorf("explicit EffectiveTokenURL() = %q", got)
	}
	if got := (sections.Identity{}).EffectiveTokenURL(); got != "" {
		t.Errorf("empty EffectiveTokenURL() = %q, want empty", got)
	}
}

func TestPostgresPoolDefaultsAndValidate(t *testing.T) {
	t.Parallel()

	got := (sections.PostgresPool{}).WithDefaults()
	if got.MaxConns != sections.DefaultDBMaxConns || got.MinConns != sections.DefaultDBMinConns {
		t.Fatalf("WithDefaults() conns = %+v", got)
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
	if err := (sections.PostgresPool{MaxConns: 2, MinConns: 5}).Validate(); err == nil {
		t.Fatal("Validate() = nil, want min > max error")
	}
	if err := (sections.PostgresPool{MaxConnLifetime: -1}).Validate(); err == nil {
		t.Fatal("Validate() = nil, want negative lifetime error")
	}
}

func TestHTTPTimeoutsValidate(t *testing.T) {
	t.Parallel()

	if err := (sections.HTTPTimeouts{}).Validate(); err != nil {
		t.Fatalf("zero Validate() = %v, want nil", err)
	}
	if err := (sections.HTTPTimeouts{ReadTimeout: -1}).Validate(); err == nil {
		t.Fatal("Validate() = nil, want negative timeout error")
	}
}
