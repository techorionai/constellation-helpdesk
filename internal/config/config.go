// Package config holds the configuration of the helpdesk service. The values
// come from environment variables with the prefix HELPDESK_.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/techorionai/constellation-platform-go/auth/clientcred"
	"github.com/techorionai/constellation-platform-go/auth/introspect"
	"github.com/techorionai/constellation-platform-go/auth/jwt"
	"github.com/techorionai/constellation-platform-go/clientinfo"
	"github.com/techorionai/constellation-platform-go/clients/events"
	"github.com/techorionai/constellation-platform-go/clients/identity"
	clientpg "github.com/techorionai/constellation-platform-go/clients/postgres"
	clientvk "github.com/techorionai/constellation-platform-go/clients/valkey"
	platformconfig "github.com/techorionai/constellation-platform-go/config"
	"github.com/techorionai/constellation-platform-go/health"
	"github.com/techorionai/constellation-platform-go/retention"
)

// Prefix is the prefix of all environment variables of the service.
const Prefix = "HELPDESK_"

// Audience is the audience of the access tokens and of the API tokens that the
// service accepts. The operator cannot change it.
const Audience = "helpdesk"

// Limits of the pool, of the refused limit, and of the introspection cache.
const (
	// MinMaxConns is the smallest pool size. The migrations take 2
	// connections, each retention tick takes 2, and the two relays, the API,
	// and the checks need others.
	MinMaxConns = 8
	// MaxRefusedLimitPerMinute is the largest refused limit.
	MaxRefusedLimitPerMinute = 10000
	// DefaultRefusedLimitPerMinute is the default refused limit.
	DefaultRefusedLimitPerMinute = 60
	// MinIntrospectCacheTTL and MaxIntrospectCacheTTL are the limits of the
	// cache time of an active API token (VISION section 6.3.1).
	MinIntrospectCacheTTL = time.Second
	MaxIntrospectCacheTTL = 60 * time.Second
)

// Default periods of the retention jobs.
const (
	// DefaultEventRetentionPeriod is the default period of the outbox and of
	// the event stream.
	DefaultEventRetentionPeriod = 72 * time.Hour
	// DefaultAuditRetentionPeriod is the default period of the audit outbox
	// and of the audit stream.
	DefaultAuditRetentionPeriod = 7 * 24 * time.Hour
)

// HTTP is the config of the public listener.
type HTTP struct {
	Addr string `env:"ADDR" envDefault:":8080"`
	// TrustedProxies is a comma list of CIDR prefixes of the own reverse
	// proxies. The default is empty, so the service ignores X-Forwarded-For.
	TrustedProxies string `env:"TRUSTED_PROXIES"`
}

// TrustedProxyPrefixes parses TrustedProxies.
func (h HTTP) TrustedProxyPrefixes() ([]netip.Prefix, error) {
	cfg, err := clientinfo.ParseTrustedProxies(strings.TrimSpace(h.TrustedProxies))
	if err != nil {
		return nil, err
	}
	return cfg.TrustedProxies, nil
}

// MCP is the config of the MCP endpoint.
type MCP struct {
	// AllowedOrigins is a comma list of origins that the endpoint accepts in the
	// Origin header. The default is empty.
	AllowedOrigins string `env:"ALLOWED_ORIGINS"`
}

// OriginList parses AllowedOrigins. Each item is an origin: a scheme, a host,
// and no path, query, fragment, or user info.
func (m MCP) OriginList() ([]string, error) {
	raw := strings.TrimSpace(m.AllowedOrigins)
	if raw == "" {
		return nil, nil
	}
	var out []string
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		u, err := url.Parse(item)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Hostname() == "" ||
			u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.Opaque != "" ||
			strings.ContainsAny(item, "?#") {
			return nil, errors.New("each item must be an origin with a scheme and a host, and no path, query, fragment, or user info")
		}
		out = append(out, item)
	}
	return out, nil
}

var (
	httpsHostPattern = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]{1,5})?$`)
	localhostPattern = regexp.MustCompile(`^localhost(:[0-9]{1,5})?$`)
)

// CheckPublicBaseURL checks the public base URL. It must be https, or http on
// localhost for development. It has no path, no query, no fragment, and no user
// info. A slash at the end is an error.
func CheckPublicBaseURL(raw string) error {
	if raw == "" {
		return errors.New("is required")
	}
	u, err := url.Parse(raw)
	if err != nil || strings.ContainsAny(raw, "?#") || u.User != nil || u.Opaque != "" || u.Path != "" || u.RawPath != "" {
		return errors.New("must be a URL with no path, no query, no fragment, and no user info")
	}
	switch {
	case u.Scheme == "https" && httpsHostPattern.MatchString(u.Host):
	case u.Scheme == "http" && localhostPattern.MatchString(u.Host):
	default:
		return errors.New("must start with https://, or with http://localhost for development")
	}
	return nil
}

// Retention is the config of the retention jobs. A job with no period uses the
// default period of its kind.
type Retention struct {
	Outbox      retention.Config `envPrefix:"OUTBOX__"`
	EventStream retention.Config `envPrefix:"EVENT_STREAM__"`
	AuditOutbox retention.Config `envPrefix:"AUDIT_OUTBOX__"`
	AuditStream retention.Config `envPrefix:"AUDIT_STREAM__"`
}

// Audit is the config of the audit entries.
type Audit struct {
	// RefusedLimitPerMinute is the maximum number of entries of refused
	// requests for each principal in one minute.
	RefusedLimitPerMinute int `env:"REFUSED_LIMIT_PER_MINUTE" envDefault:"60"`
}

// Introspect is the config of the verifier of personal API tokens. It has the
// fields of auth/introspect.Config except Audience. The audience is the
// constant Audience. The issuer is optional: an empty value means the issuer
// of the JWT verifier.
type Introspect struct {
	Issuer            string        `env:"ISSUER"`
	IntrospectURL     string        `env:"URL"`
	CacheTTL          time.Duration `env:"CACHE_TTL" envDefault:"30s"`
	InactiveTTL       time.Duration `env:"INACTIVE_TTL" envDefault:"5s"`
	CacheSize         int           `env:"CACHE_SIZE" envDefault:"10000"`
	InactiveCacheSize int           `env:"INACTIVE_CACHE_SIZE" envDefault:"1000"`
	MaxConcurrent     int           `env:"MAX_CONCURRENT" envDefault:"16"`
	MaxCallsPerSecond int           `env:"MAX_CALLS_PER_SECOND" envDefault:"20"`
	HTTPTimeout       time.Duration `env:"HTTP_TIMEOUT" envDefault:"5s"`
	AllowInsecureHTTP bool          `env:"ALLOW_INSECURE_HTTP" envDefault:"false"`
}

// Auth is the config of the token verifiers. It has the fields of
// auth/jwt.Config except Audience, and the config of the introspection. The
// audience is the constant Audience.
type Auth struct {
	Issuer             string        `env:"ISSUER,required"`
	JWKSURL            string        `env:"JWKS_URL"`
	RefreshInterval    time.Duration `env:"REFRESH_INTERVAL" envDefault:"10m"`
	MinRefetchInterval time.Duration `env:"MIN_REFETCH_INTERVAL" envDefault:"30s"`
	Leeway             time.Duration `env:"LEEWAY" envDefault:"30s"`
	HTTPTimeout        time.Duration `env:"HTTP_TIMEOUT" envDefault:"5s"`
	AllowInsecureHTTP  bool          `env:"ALLOW_INSECURE_HTTP" envDefault:"false"`
	Introspect         Introspect    `envPrefix:"INTROSPECT__"`
}

// JWT returns the config of the JWT verifier, with the audience of the service.
func (a Auth) JWT() jwt.Config {
	return jwt.Config{
		Issuer:             a.Issuer,
		Audience:           Audience,
		JWKSURL:            a.JWKSURL,
		RefreshInterval:    a.RefreshInterval,
		MinRefetchInterval: a.MinRefetchInterval,
		Leeway:             a.Leeway,
		HTTPTimeout:        a.HTTPTimeout,
		AllowInsecureHTTP:  a.AllowInsecureHTTP,
	}
}

// IntrospectConfig returns the config of the introspection verifier, with the
// audience of the service.
func (a Auth) IntrospectConfig() introspect.Config {
	i := a.Introspect
	issuer := i.Issuer
	if issuer == "" {
		issuer = a.Issuer
	}
	return introspect.Config{
		Issuer:            issuer,
		IntrospectURL:     i.IntrospectURL,
		Audience:          Audience,
		CacheTTL:          i.CacheTTL,
		InactiveTTL:       i.InactiveTTL,
		CacheSize:         i.CacheSize,
		InactiveCacheSize: i.InactiveCacheSize,
		MaxConcurrent:     i.MaxConcurrent,
		MaxCallsPerSecond: i.MaxCallsPerSecond,
		HTTPTimeout:       i.HTTPTimeout,
		AllowInsecureHTTP: i.AllowInsecureHTTP,
	}
}

// Config is the configuration of the service.
type Config struct {
	LogLevel slog.Level `env:"LOG_LEVEL" envDefault:"INFO"`
	HTTP     HTTP       `envPrefix:"HTTP__"`
	// PublicBaseURL is the public URL of the service. The MCP resource URL and
	// the link templates use it.
	PublicBaseURL string            `env:"PUBLIC_BASE_URL,required"`
	MCP           MCP               `envPrefix:"MCP__"`
	Admin         health.Config     `envPrefix:"ADMIN__"`
	Database      clientpg.Config   `envPrefix:"DATABASE__"`
	Valkey        clientvk.Config   `envPrefix:"VALKEY__"`
	Auth          Auth              `envPrefix:"AUTH__"`
	Client        clientcred.Config `envPrefix:"CLIENT__"`
	Identity      identity.Config   `envPrefix:"IDENTITY__"`
	Events        events.Config     `envPrefix:"EVENTS__"`
	Audit         Audit             `envPrefix:"AUDIT__"`
	Retention     Retention         `envPrefix:"RETENTION__"`
}

// Load reads the environment and checks the values.
func Load() (Config, error) {
	var cfg Config
	if err := platformconfig.Load(Prefix, &cfg); err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks the values that the loader cannot check.
func (c Config) Validate() error {
	var errs []error
	if _, err := c.HTTP.TrustedProxyPrefixes(); err != nil {
		errs = append(errs, fmt.Errorf("%sHTTP__TRUSTED_PROXIES: %w", Prefix, err))
	}
	if err := CheckPublicBaseURL(c.PublicBaseURL); err != nil {
		errs = append(errs, fmt.Errorf("%sPUBLIC_BASE_URL: %w", Prefix, err))
	}
	if _, err := c.MCP.OriginList(); err != nil {
		errs = append(errs, fmt.Errorf("%sMCP__ALLOWED_ORIGINS: %w", Prefix, err))
	}
	if c.Database.MaxConns < MinMaxConns {
		errs = append(errs, fmt.Errorf("%sDATABASE__MAX_CONNS: must be %d or more", Prefix, MinMaxConns))
	}
	if c.Audit.RefusedLimitPerMinute < 1 || c.Audit.RefusedLimitPerMinute > MaxRefusedLimitPerMinute {
		errs = append(errs, fmt.Errorf("%sAUDIT__REFUSED_LIMIT_PER_MINUTE: must be from 1 to %d", Prefix, MaxRefusedLimitPerMinute))
	}
	if ttl := c.Auth.Introspect.CacheTTL; ttl < MinIntrospectCacheTTL || ttl > MaxIntrospectCacheTTL {
		errs = append(errs, fmt.Errorf("%sAUTH__INTROSPECT__CACHE_TTL: must be from %s to %s", Prefix, MinIntrospectCacheTTL, MaxIntrospectCacheTTL))
	}
	for _, j := range []struct {
		name string
		cfg  retention.Config
	}{
		{"OUTBOX", c.Retention.Outbox},
		{"EVENT_STREAM", c.Retention.EventStream},
		{"AUDIT_OUTBOX", c.Retention.AuditOutbox},
		{"AUDIT_STREAM", c.Retention.AuditStream},
	} {
		if err := j.cfg.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("%sRETENTION__%s__*: %w", Prefix, j.name, err))
		}
	}
	return errors.Join(errs...)
}
