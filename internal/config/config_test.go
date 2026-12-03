package config_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/config"
)

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("HELPDESK_DATABASE__URL", "postgres://u:p@localhost:5432/helpdesk?sslmode=disable")
	t.Setenv("HELPDESK_DATABASE__NAME", "helpdesk")
	t.Setenv("HELPDESK_VALKEY__ADDRESS", "localhost:6379")
	t.Setenv("HELPDESK_VALKEY__KEY_PREFIX", "helpdesk")
	t.Setenv("HELPDESK_AUTH__ISSUER", "https://id.example.com")
	t.Setenv("HELPDESK_CLIENT__ID", "helpdesk")
	t.Setenv("HELPDESK_CLIENT__KEY_ID", "k1")
	t.Setenv("HELPDESK_CLIENT__PRIVATE_KEY", "pem")
	t.Setenv("HELPDESK_CLIENT__ISSUER", "https://id.example.com")
	t.Setenv("HELPDESK_IDENTITY__URL", "https://id.example.com")
	t.Setenv("HELPDESK_EVENTS__URL", "https://events.example.com")
	t.Setenv("HELPDESK_PUBLIC_BASE_URL", "https://helpdesk.example.com")
	t.Setenv("HELPDESK_EMAIL__URL", "https://email.example.com")
	t.Setenv("HELPDESK_EMAIL__FROM", "support@example.com")
}

// U15: a bad value of the email client or of the reply worker stops the start
// with an error that names the variable.
func TestU15_EmailAndRepliesConfig(t *testing.T) {
	cases := []struct{ name, value string }{
		{"HELPDESK_EMAIL__URL", ""},
		{"HELPDESK_EMAIL__FROM", ""},
		{"HELPDESK_EMAIL__FROM", "not an address"},
		{"HELPDESK_EMAIL__FROM", "Support <support@example.com>"},
		{"HELPDESK_EMAIL__FROM_NAME", "Line\nFeed"},
		{"HELPDESK_EMAIL__FROM_NAME", strings.Repeat("a", 101)},
		{"HELPDESK_EMAIL__TIMEOUT", "500ms"},
		{"HELPDESK_REPLIES__POLL_INTERVAL", "50ms"},
		{"HELPDESK_REPLIES__POLL_INTERVAL", "2m"},
		{"HELPDESK_REPLIES__MAX_AGE", "5m"},
		{"HELPDESK_REPLIES__MAX_AGE", "25h"},
		{"HELPDESK_REPLIES__LEASE", "20s"},
		{"HELPDESK_REPLIES__BATCH_SIZE", "0"},
		{"HELPDESK_REPLIES__BATCH_SIZE", "101"},
	}
	for _, tc := range cases {
		t.Run(tc.name+"="+tc.value, func(t *testing.T) {
			setRequired(t)
			t.Setenv(tc.name, tc.value)
			_, err := config.Load()
			want := tc.name[len(config.Prefix):]
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("error = %v, want the variable %s", err, tc.name)
			}
		})
	}
	t.Run("lease must be larger than the email timeout", func(t *testing.T) {
		setRequired(t)
		t.Setenv("HELPDESK_EMAIL__TIMEOUT", "45s")
		t.Setenv("HELPDESK_REPLIES__LEASE", "40s")
		_, err := config.Load()
		if err == nil || !strings.Contains(err.Error(), "REPLIES__LEASE") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("defaults", func(t *testing.T) {
		setRequired(t)
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Email.FromName != "Support" || cfg.Email.Timeout != 10*time.Second || cfg.Replies.PollInterval != 2*time.Second ||
			cfg.Replies.MaxAge != 2*time.Hour || cfg.Replies.Lease != 60*time.Second || cfg.Replies.BatchSize != 10 {
			t.Fatalf("defaults = %+v %+v", cfg.Email, cfg.Replies)
		}
	})
}

// U6: a bad value gives an error that names the variable. The audiences are
// the constant helpdesk, with or without the audience variables.
func TestU6_Config(t *testing.T) {
	setRequired(t)

	cases := []struct{ name, value string }{
		{"HELPDESK_AUDIT__REFUSED_LIMIT_PER_MINUTE", "0"},
		{"HELPDESK_AUDIT__REFUSED_LIMIT_PER_MINUTE", "10001"},
		{"HELPDESK_DATABASE__MAX_CONNS", "4"},
		{"HELPDESK_DATABASE__MAX_CONNS", "7"},
		{"HELPDESK_AUTH__INTROSPECT__CACHE_TTL", "120s"},
		{"HELPDESK_AUTH__INTROSPECT__CACHE_TTL", "500ms"},
		{"HELPDESK_AUTH__INTROSPECT__REVOCATION__POLL_INTERVAL", "100ms"},
		{"HELPDESK_AUTH__INTROSPECT__REVOCATION__POLL_INTERVAL", "11s"},
		{"HELPDESK_RETENTION__OUTBOX__INTERVAL", "10s"},
		{"HELPDESK_RETENTION__AUDIT_STREAM__BATCH_SIZE", "0"},
		{"HELPDESK_HTTP__TRUSTED_PROXIES", "not-a-prefix"},
	}
	for _, tc := range cases {
		t.Run(tc.name+"="+tc.value, func(t *testing.T) {
			setRequired(t)
			t.Setenv(tc.name, tc.value)
			_, err := config.Load()
			// A retention error names the group of the variables with a wildcard.
			want := tc.name[len(config.Prefix):]
			if strings.HasPrefix(want, "RETENTION__") {
				want = want[:strings.LastIndex(want, "__")] + "__*"
			}
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("error = %v, want the variable %s", err, tc.name)
			}
		})
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Auth.JWT().Audience != "helpdesk" || cfg.Auth.IntrospectConfig().Audience != "helpdesk" {
		t.Fatalf("audiences = %q and %q", cfg.Auth.JWT().Audience, cfg.Auth.IntrospectConfig().Audience)
	}
	if cfg.Database.MaxConns < config.MinMaxConns {
		t.Fatalf("the default pool size = %d, want %d or more", cfg.Database.MaxConns, config.MinMaxConns)
	}
	if cfg.Audit.RefusedLimitPerMinute != 60 || cfg.Auth.Introspect.CacheTTL != 30*time.Second {
		t.Fatalf("defaults: refused limit = %d, cache = %s", cfg.Audit.RefusedLimitPerMinute, cfg.Auth.Introspect.CacheTTL)
	}
	if cfg.Auth.IntrospectConfig().Issuer != "https://id.example.com" {
		t.Fatalf("the introspection issuer defaults to the JWT issuer, got %q", cfg.Auth.IntrospectConfig().Issuer)
	}

	// The variables for the audiences have no effect.
	t.Setenv("HELPDESK_AUTH__AUDIENCE", "identity")
	t.Setenv("HELPDESK_AUTH__INTROSPECT__AUDIENCE", "identity")
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Auth.JWT().Audience != "helpdesk" || cfg.Auth.IntrospectConfig().Audience != "helpdesk" {
		t.Fatalf("audiences = %q and %q, want helpdesk", cfg.Auth.JWT().Audience, cfg.Auth.IntrospectConfig().Audience)
	}
}

func TestIntrospectOverrides(t *testing.T) {
	setRequired(t)
	t.Setenv("HELPDESK_AUTH__INTROSPECT__ISSUER", "https://other.example.com")
	t.Setenv("HELPDESK_AUTH__INTROSPECT__URL", "https://identity.internal/oauth/introspect")
	t.Setenv("HELPDESK_AUTH__INTROSPECT__CACHE_TTL", "60s")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	ic := cfg.Auth.IntrospectConfig()
	if ic.Issuer != "https://other.example.com" || ic.IntrospectURL != "https://identity.internal/oauth/introspect" || ic.CacheTTL != time.Minute {
		t.Fatalf("introspect config = %+v", ic)
	}
}

func TestMissingVariable(t *testing.T) {
	setRequired(t)
	if err := os.Unsetenv("HELPDESK_AUTH__ISSUER"); err != nil {
		t.Fatal(err)
	}
	_, err := config.Load()
	if err == nil || !strings.Contains(err.Error(), "AUTH__ISSUER") {
		t.Fatalf("error = %v", err)
	}
}

func TestMissingEventsURL(t *testing.T) {
	setRequired(t)
	if err := os.Unsetenv("HELPDESK_EVENTS__URL"); err != nil {
		t.Fatal(err)
	}
	_, err := config.Load()
	if err == nil || !strings.Contains(err.Error(), "EVENTS__URL") {
		t.Fatalf("error = %v", err)
	}
}

// U1: the public base URL and the allowed origins of the MCP endpoint.
func TestU1_MCPConfig(t *testing.T) {
	bad := []string{
		"",
		"http://example.com",
		"https://helpdesk.example.com/",
		"https://helpdesk.example.com/helpdesk",
		"https://helpdesk.example.com/a/../b",
		"https://user@helpdesk.example.com",
		"https://helpdesk.example.com?x=1",
		"HTTPS://helpdesk.example.com",
		"https://Helpdesk.Example.com",
		"https://..",
		"https://helpdesk..example.com",
		"https://-helpdesk.example.com",
		"https://helpdesk.example.com:99999",
		"https://helpdesk.example.com:0",
		"https://helpdesk.example.com:",
		"http://localhost:99999",
	}
	for _, v := range bad {
		t.Run("base URL "+v, func(t *testing.T) {
			setRequired(t)
			t.Setenv("HELPDESK_PUBLIC_BASE_URL", v)
			_, err := config.Load()
			if err == nil || !strings.Contains(err.Error(), "PUBLIC_BASE_URL") {
				t.Fatalf("error = %v, want the variable HELPDESK_PUBLIC_BASE_URL", err)
			}
		})
	}
	for _, v := range []string{"https://helpdesk.example.com", "http://localhost:8081"} {
		t.Run("base URL "+v, func(t *testing.T) {
			setRequired(t)
			t.Setenv("HELPDESK_PUBLIC_BASE_URL", v)
			cfg, err := config.Load()
			if err != nil || cfg.PublicBaseURL != v {
				t.Fatalf("config = %q, error = %v", cfg.PublicBaseURL, err)
			}
		})
	}

	t.Run("origins not set", func(t *testing.T) {
		setRequired(t)
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		if list, err := cfg.MCP.OriginList(); err != nil || len(list) != 0 {
			t.Fatalf("origins = %v, error = %v", list, err)
		}
	})
	t.Run("two origins", func(t *testing.T) {
		setRequired(t)
		t.Setenv("HELPDESK_MCP__ALLOWED_ORIGINS", "https://a.example.com, http://localhost:3000")
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		list, err := cfg.MCP.OriginList()
		if err != nil || len(list) != 2 || list[0] != "https://a.example.com" || list[1] != "http://localhost:3000" {
			t.Fatalf("origins = %v, error = %v", list, err)
		}
	})
	t.Run("origin case is normalized", func(t *testing.T) {
		setRequired(t)
		t.Setenv("HELPDESK_MCP__ALLOWED_ORIGINS", "HTTPS://A.Example.com")
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		list, err := cfg.MCP.OriginList()
		if err != nil || len(list) != 1 || list[0] != "https://a.example.com" {
			t.Fatalf("origins = %v, error = %v", list, err)
		}
	})
	for _, v := range []string{
		"https://a.example.com/path", "a.example.com", "https://a.example.com,", "https://u@a.example.com",
		"https://..", "https://a.example.com:99999", "https://a.example.com:0", "https://a..example.com",
	} {
		t.Run("bad origin "+v, func(t *testing.T) {
			setRequired(t)
			t.Setenv("HELPDESK_MCP__ALLOWED_ORIGINS", v)
			_, err := config.Load()
			if err == nil || !strings.Contains(err.Error(), "MCP__ALLOWED_ORIGINS") {
				t.Fatalf("error = %v, want the variable HELPDESK_MCP__ALLOWED_ORIGINS", err)
			}
		})
	}
}

// U2: the poll interval of the revocation listener has the default 1 s and the
// range 200 ms to 10 s.
func TestU2_RevocationPollInterval(t *testing.T) {
	setRequired(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Auth.Introspect.Revocation.PollInterval; got != time.Second {
		t.Fatalf("default = %s, want 1s", got)
	}
	const name = "HELPDESK_AUTH__INTROSPECT__REVOCATION__POLL_INTERVAL"
	for _, ok := range []string{"200ms", "10s"} {
		t.Setenv(name, ok)
		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("%s: %v", ok, err)
		}
		want, _ := time.ParseDuration(ok)
		if got := cfg.Auth.Introspect.Revocation.PollInterval; got != want {
			t.Fatalf("%s: poll interval = %s, want %s", ok, got, want)
		}
	}
	for _, bad := range []string{"100ms", "11s"} {
		t.Setenv(name, bad)
		_, err := config.Load()
		if err == nil || !strings.Contains(err.Error(), name+": must be from 200ms to 10s") {
			t.Fatalf("%s: error = %v, want the variable name and the range", bad, err)
		}
		if n := strings.Count(err.Error(), "POLL_INTERVAL"); n != 1 {
			t.Fatalf("%s: the error repeats the variable name (%d times): %v", bad, n, err)
		}
	}
}

// U13: the client ID of the UI has a default.
func TestU13_UIClientIDDefault(t *testing.T) {
	setRequired(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.ClientID != "helpdesk-ui" {
		t.Fatalf("client ID = %q", cfg.UI.ClientID)
	}
	t.Setenv("HELPDESK_UI__CLIENT_ID", "other")
	cfg, err = config.Load()
	if err != nil || cfg.UI.ClientID != "other" {
		t.Fatalf("client ID = %q, error = %v", cfg.UI.ClientID, err)
	}
}

// U14: an issuer that is not an http or https URL fails the load.
func TestU14_IssuerScheme(t *testing.T) {
	setRequired(t)
	t.Setenv("HELPDESK_AUTH__ISSUER", "ftp://id.example.com")
	_, err := config.Load()
	if err == nil || !strings.Contains(err.Error(), "HELPDESK_AUTH__ISSUER") {
		t.Fatalf("error = %v", err)
	}
}

// InboundU15: a bad value of the inbound config stops the start with an error
// that names the variable. A value on the border starts.
func TestInboundU15_Config(t *testing.T) {
	bad := []struct{ name, value string }{
		{"HELPDESK_INBOUND__ADDRESSES", "not an address"},
		{"HELPDESK_INBOUND__ADDRESSES", "support@example.com,Support <support@example.com>"},
		{"HELPDESK_INBOUND__ADDRESSES", "support@example.com,"},
		{"HELPDESK_INBOUND__MAX_NEW_TICKETS_PER_SENDER_PER_HOUR", "0"},
		{"HELPDESK_INBOUND__MAX_NEW_TICKETS_PER_SENDER_PER_HOUR", "1001"},
		{"HELPDESK_INBOUND__MAX_NEW_UNVERIFIED_TICKETS_PER_HOUR", "0"},
		{"HELPDESK_INBOUND__MAX_NEW_UNVERIFIED_TICKETS_PER_HOUR", "100001"},
		{"HELPDESK_INBOUND__READ_TIMEOUT", "4s"},
		{"HELPDESK_INBOUND__READ_TIMEOUT", "301s"},
		{"HELPDESK_INBOUND__CLAIM_IDLE", "9s"},
		{"HELPDESK_INBOUND__CLAIM_IDLE", "1h1m"},
		{"HELPDESK_RETENTION__INBOUND_LOG__PERIOD", "71h"},
	}
	for _, tc := range bad {
		t.Run(tc.name+"="+tc.value, func(t *testing.T) {
			setRequired(t)
			t.Setenv(tc.name, tc.value)
			_, err := config.Load()
			want := tc.name[len(config.Prefix):]
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("error = %v, want the variable %s", err, tc.name)
			}
		})
	}
	t.Run("claim idle must be 2 times the read timeout", func(t *testing.T) {
		setRequired(t)
		t.Setenv("HELPDESK_INBOUND__CLAIM_IDLE", "100s")
		_, err := config.Load()
		if err == nil || !strings.Contains(err.Error(), "HELPDESK_INBOUND__CLAIM_IDLE") {
			t.Fatalf("error = %v, want HELPDESK_INBOUND__CLAIM_IDLE", err)
		}
		t.Setenv("HELPDESK_INBOUND__CLAIM_IDLE", "120s")
		if _, err := config.Load(); err != nil {
			t.Fatalf("a claim idle time of 2 times the read timeout must start: %v", err)
		}
	})
	good := []struct{ name, value string }{
		{"HELPDESK_INBOUND__ADDRESSES", "support@example.com, Help@Example.com"},
		{"HELPDESK_INBOUND__MAX_NEW_TICKETS_PER_SENDER_PER_HOUR", "1"},
		{"HELPDESK_INBOUND__MAX_NEW_TICKETS_PER_SENDER_PER_HOUR", "1000"},
		{"HELPDESK_INBOUND__MAX_NEW_UNVERIFIED_TICKETS_PER_HOUR", "1"},
		{"HELPDESK_INBOUND__MAX_NEW_UNVERIFIED_TICKETS_PER_HOUR", "100000"},
		{"HELPDESK_INBOUND__READ_TIMEOUT", "5s"},
		{"HELPDESK_INBOUND__READ_TIMEOUT", "5m"},
		{"HELPDESK_RETENTION__INBOUND_LOG__PERIOD", "72h"},
	}
	for _, tc := range good {
		t.Run("ok "+tc.name+"="+tc.value, func(t *testing.T) {
			setRequired(t)
			t.Setenv(tc.name, tc.value)
			// A read timeout of 5 minutes needs a claim idle time of 10 minutes,
			// which is the default.
			cfg, err := config.Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if tc.name == "HELPDESK_INBOUND__ADDRESSES" {
				list, err := cfg.Inbound.AddressList()
				if err != nil || len(list) != 2 || list[1] != "help@example.com" || !cfg.Inbound.Enabled() {
					t.Fatalf("addresses = %v, %v", list, err)
				}
			}
		})
	}
	t.Run("defaults", func(t *testing.T) {
		setRequired(t)
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		in := cfg.Inbound
		if in.Enabled() || in.MaxNewTicketsPerSenderPerHour != 20 || in.MaxNewUnverifiedTicketsPerHour != 200 ||
			in.ReadTimeout != time.Minute || in.ClaimIdle != 10*time.Minute {
			t.Fatalf("inbound defaults = %+v", in)
		}
	})
}

// U12: a bad value of the SLA worker stops the start with an error that names the
// variable.
func TestU12_SLAConfig(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		bad         bool
	}{
		{"HELPDESK_SLA__POLL_INTERVAL", "4s", true},
		{"HELPDESK_SLA__POLL_INTERVAL", "5s", false},
		{"HELPDESK_SLA__POLL_INTERVAL", "5m", false},
		{"HELPDESK_SLA__POLL_INTERVAL", "301s", true},
		{"HELPDESK_SLA__BATCH_SIZE", "0", true},
		{"HELPDESK_SLA__BATCH_SIZE", "1", false},
		{"HELPDESK_SLA__BATCH_SIZE", "1000", false},
		{"HELPDESK_SLA__BATCH_SIZE", "1001", true},
	} {
		t.Run(tc.name+"="+tc.value, func(t *testing.T) {
			setRequired(t)
			t.Setenv(tc.name, tc.value)
			_, err := config.Load()
			if !tc.bad {
				if err != nil {
					t.Fatalf("error = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.name[len(config.Prefix):]) {
				t.Fatalf("error = %v, want the variable %s", err, tc.name)
			}
		})
	}
	t.Run("defaults", func(t *testing.T) {
		setRequired(t)
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.SLA.PollInterval != 30*time.Second || cfg.SLA.BatchSize != 100 {
			t.Fatalf("defaults = %+v", cfg.SLA)
		}
	})
}
