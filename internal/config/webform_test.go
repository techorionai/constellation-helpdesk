package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/techorionai/constellation-helpdesk/internal/config"
)

const goodKey = "0123456789abcdef0123456789abcdef"

// U11: the web form config. The web form is off by default. With the web form
// on, the key is required and has 32 bytes or more. Each range is checked at the
// limits and out of range, and an error names the variable.
func TestWebFormU11_Config(t *testing.T) {
	t.Run("off by default with no key", func(t *testing.T) {
		setRequired(t)
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.WebForm.Enabled || cfg.WebForm.ChallengeMaxNumber != 100000 || cfg.WebForm.ChallengeTTL.String() != "10m0s" ||
			cfg.WebForm.ChallengeIPLimitPerMinute != 30 || cfg.WebForm.SubmitIPLimitPerHour != 10 ||
			cfg.WebForm.MaxNewTicketsPerSenderPerHour != 5 || cfg.WebForm.MaxNewTicketsPerHour != 200 || cfg.WebForm.AllowedOrigins != "" {
			t.Fatalf("defaults = %+v", cfg.WebForm)
		}
	})
	keyCases := []struct{ name, key string }{
		{"no key", ""},
		{"key of 31 bytes", strings.Repeat("k", 31)},
	}
	for _, tc := range keyCases {
		t.Run(tc.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("HELPDESK_WEBFORM__ENABLED", "true")
			if tc.key != "" {
				t.Setenv("HELPDESK_WEBFORM__CHALLENGE_KEY", tc.key)
			}
			_, err := config.Load()
			if err == nil || !strings.Contains(err.Error(), "HELPDESK_WEBFORM__CHALLENGE_KEY") {
				t.Fatalf("error = %v, want the variable HELPDESK_WEBFORM__CHALLENGE_KEY", err)
			}
			if err != nil && tc.key != "" && strings.Contains(err.Error(), tc.key) {
				t.Fatalf("the error has the key: %v", err)
			}
		})
	}
	t.Run("key of 32 bytes and key file", func(t *testing.T) {
		setRequired(t)
		t.Setenv("HELPDESK_WEBFORM__ENABLED", "true")
		t.Setenv("HELPDESK_WEBFORM__CHALLENGE_KEY", goodKey)
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.WebForm.ChallengeKey.Reveal() != goodKey || strings.Contains(cfg.WebForm.ChallengeKey.String(), goodKey) {
			t.Fatal("the key is wrong or not hidden")
		}
		t.Setenv("HELPDESK_WEBFORM__CHALLENGE_KEY", "")
		path := filepath.Join(t.TempDir(), "key")
		if err := os.WriteFile(path, []byte(goodKey), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("HELPDESK_WEBFORM__CHALLENGE_KEY_FILE", path)
		cfg, err = config.Load()
		if err != nil || cfg.WebForm.ChallengeKey.Reveal() != goodKey {
			t.Fatalf("key from file: %v", err)
		}
	})
	ranges := []struct {
		name      string
		bad, good []string
	}{
		{"HELPDESK_WEBFORM__CHALLENGE_MAX_NUMBER", []string{"999", "10000001", "0"}, []string{"1000", "10000000"}},
		{"HELPDESK_WEBFORM__CHALLENGE_TTL", []string{"59s", "1h1s"}, []string{"1m", "1h"}},
		{"HELPDESK_WEBFORM__CHALLENGE_IP_LIMIT_PER_MINUTE", []string{"0", "10001"}, []string{"1", "10000"}},
		{"HELPDESK_WEBFORM__SUBMIT_IP_LIMIT_PER_HOUR", []string{"0", "10001"}, []string{"1", "10000"}},
		{"HELPDESK_WEBFORM__MAX_NEW_TICKETS_PER_SENDER_PER_HOUR", []string{"0", "1001"}, []string{"1", "1000"}},
		{"HELPDESK_WEBFORM__MAX_NEW_TICKETS_PER_HOUR", []string{"0", "100001"}, []string{"1", "100000"}},
		{"HELPDESK_WEBFORM__ALLOWED_ORIGINS", []string{"shop.example.com", "https://shop.example.com/path", "https://a.example.com,"},
			[]string{"https://shop.example.com", "https://a.example.com, http://localhost:3000"}},
	}
	for _, r := range ranges {
		for _, v := range r.bad {
			t.Run(r.name+"="+v, func(t *testing.T) {
				setRequired(t)
				t.Setenv(r.name, v)
				_, err := config.Load()
				if err == nil || !strings.Contains(err.Error(), r.name) {
					t.Fatalf("error = %v, want the variable %s", err, r.name)
				}
			})
		}
		for _, v := range r.good {
			t.Run(r.name+"="+v+" is valid", func(t *testing.T) {
				setRequired(t)
				t.Setenv(r.name, v)
				if _, err := config.Load(); err != nil {
					t.Fatalf("error = %v", err)
				}
			})
		}
	}
}

// U17: the organization name of the web form page. An empty name uses the sender
// name of the email. The name has 1 to 100 characters and no control character.
func TestWebFormU17_OrgName(t *testing.T) {
	t.Run("empty uses the sender name", func(t *testing.T) {
		setRequired(t)
		t.Setenv("HELPDESK_EMAIL__FROM_NAME", "Acme Mail")
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.WebFormOrgName(); got != "Acme Mail" {
			t.Fatalf("name = %q", got)
		}
	})
	t.Run("100 characters", func(t *testing.T) {
		setRequired(t)
		name := strings.Repeat("a", 100)
		t.Setenv("HELPDESK_WEBFORM__ORG_NAME", name)
		cfg, err := config.Load()
		if err != nil || cfg.WebFormOrgName() != name {
			t.Fatalf("name = %q, error = %v", cfg.WebFormOrgName(), err)
		}
	})
	for name, v := range map[string]string{"101 characters": strings.Repeat("a", 101), "control character": "Acme\x07"} {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("HELPDESK_WEBFORM__ORG_NAME", v)
			_, err := config.Load()
			if err == nil || !strings.Contains(err.Error(), "HELPDESK_WEBFORM__ORG_NAME") {
				t.Fatalf("error = %v, want the variable HELPDESK_WEBFORM__ORG_NAME", err)
			}
		})
	}
}
