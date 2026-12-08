// Package config holds the configuration of the helpdesk service. The values
// come from environment variables with the prefix HELPDESK_.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/techorionai/constellation-platform-go/auth/clientcred"
	"github.com/techorionai/constellation-platform-go/auth/introspect"
	"github.com/techorionai/constellation-platform-go/auth/jwt"
	"github.com/techorionai/constellation-platform-go/clientinfo"
	"github.com/techorionai/constellation-platform-go/clients/email"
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

// Limits of the email client and of the reply worker.
const (
	MinEmailTimeout     = time.Second
	MaxEmailTimeout     = 60 * time.Second
	MaxFromNameLength   = 100
	MinRepliesPoll      = 100 * time.Millisecond
	MaxRepliesPoll      = time.Minute
	MinRepliesMaxAge    = 10 * time.Minute
	MaxRepliesMaxAge    = 24 * time.Hour
	MinRepliesLease     = 30 * time.Second
	MaxRepliesLease     = 10 * time.Minute
	MinRepliesBatchSize = 1
	MaxRepliesBatchSize = 100

	MinSLAPoll      = 5 * time.Second
	MaxSLAPoll      = 5 * time.Minute
	MinSLABatchSize = 1
	MaxSLABatchSize = 1000
)

// Limits of the inbound email path.
const (
	MinInboundSenderLimit     = 1
	MaxInboundSenderLimit     = 1000
	MinInboundUnverifiedLimit = 1
	MaxInboundUnverifiedLimit = 100000
	MinInboundReadTimeout     = 5 * time.Second
	MaxInboundReadTimeout     = 5 * time.Minute
	MinInboundClaimIdle       = 10 * time.Second
	MaxInboundClaimIdle       = time.Hour
	// MaxInboundAddresses is the largest number of support addresses.
	MaxInboundAddresses = 100
	// MinInboundLogPeriod is the smallest period of the job inbound_log. The
	// stream of the email service keeps an event for 72 hours, and the log row of
	// a message must stay while the stream can deliver the event again.
	MinInboundLogPeriod = 72 * time.Hour
	// DefaultInboundLogPeriod is the default period of the job inbound_log.
	DefaultInboundLogPeriod = 7 * 24 * time.Hour
)

// Inbound is the config of the inbound email path (plan 033). An empty
// address list turns the path off.
type Inbound struct {
	// Addresses is a comma list of the support addresses. The service processes
	// a message only if an envelope recipient is in the list.
	Addresses string `env:"ADDRESSES"`
	// MaxNewTicketsPerSenderPerHour is the largest number of new tickets of one
	// sender in one hour.
	MaxNewTicketsPerSenderPerHour int `env:"MAX_NEW_TICKETS_PER_SENDER_PER_HOUR" envDefault:"20"`
	// MaxNewUnverifiedTicketsPerHour is the largest number of new tickets of
	// unverified senders in one hour.
	MaxNewUnverifiedTicketsPerHour int `env:"MAX_NEW_UNVERIFIED_TICKETS_PER_HOUR" envDefault:"200"`
	// ReadTimeout is the time limit of one read of an inbound message.
	ReadTimeout time.Duration `env:"READ_TIMEOUT" envDefault:"60s"`
	// ClaimIdle is the idle time after which a pending event can be claimed by
	// another consumer. It is 2 times ReadTimeout or more.
	ClaimIdle time.Duration `env:"CLAIM_IDLE" envDefault:"10m"`
}

// Limits of the web form (plan 014).
const (
	MinWebFormKeyLength        = 32
	MinWebFormMaxNumber        = 1000
	MaxWebFormMaxNumber        = 10000000
	MinWebFormChallengeTTL     = time.Minute
	MaxWebFormChallengeTTL     = time.Hour
	MinWebFormIPLimit          = 1
	MaxWebFormIPLimit          = 10000
	MinWebFormSenderLimit      = 1
	MaxWebFormSenderLimit      = 1000
	MinWebFormGlobalLimit      = 1
	MaxWebFormGlobalLimit      = 100000
	DefaultWebFormMaxNumber    = 100000
	DefaultWebFormChallengeTTL = 10 * time.Minute
)

// WebForm is the config of the public web form (plan 014). The web form is off
// by default.
type WebForm struct {
	Enabled bool `env:"ENABLED" envDefault:"false"`
	// ChallengeKey is the key of the HMAC of the challenges. All instances use the
	// same key. It is required when the web form is on.
	ChallengeKey platformconfig.Secret `env:"CHALLENGE_KEY" envFile:"true"`
	// ChallengeMaxNumber is the highest number of a challenge.
	ChallengeMaxNumber int `env:"CHALLENGE_MAX_NUMBER" envDefault:"100000"`
	// ChallengeTTL is the life of a challenge.
	ChallengeTTL time.Duration `env:"CHALLENGE_TTL" envDefault:"10m"`
	// ChallengeIPLimitPerMinute is the limit of the challenges of one client IP.
	ChallengeIPLimitPerMinute int `env:"CHALLENGE_IP_LIMIT_PER_MINUTE" envDefault:"30"`
	// SubmitIPLimitPerHour is the limit of the submissions of one client IP.
	SubmitIPLimitPerHour int `env:"SUBMIT_IP_LIMIT_PER_HOUR" envDefault:"10"`
	// MaxNewTicketsPerSenderPerHour is the limit of the new web tickets of one
	// email address in one hour.
	MaxNewTicketsPerSenderPerHour int `env:"MAX_NEW_TICKETS_PER_SENDER_PER_HOUR" envDefault:"5"`
	// MaxNewTicketsPerHour is the limit of all new web tickets in one hour.
	MaxNewTicketsPerHour int `env:"MAX_NEW_TICKETS_PER_HOUR" envDefault:"200"`
	// AllowedOrigins is a comma list of the origins for CORS. The default is
	// empty.
	AllowedOrigins string `env:"ALLOWED_ORIGINS"`
	// OrgName is the organization name that the public page shows above the
	// title. When it is empty, the page uses the sender name of the email
	// (Email.FromName).
	OrgName string `env:"ORG_NAME"`
}

// WebFormOrgName returns the organization name for the public web form page.
func (c Config) WebFormOrgName() string {
	if c.WebForm.OrgName != "" {
		return c.WebForm.OrgName
	}
	return c.Email.FromName
}

// OriginList parses AllowedOrigins with the rules of the origin list of the MCP
// endpoint.
func (w WebForm) OriginList() ([]string, error) {
	return MCP{AllowedOrigins: w.AllowedOrigins}.OriginList()
}

// AddressList parses Addresses. Each address is lower case and has no display
// name. An empty value gives an empty list.
func (i Inbound) AddressList() ([]string, error) {
	raw := strings.TrimSpace(i.Addresses)
	if raw == "" {
		return nil, nil
	}
	var out []string
	seen := map[string]bool{}
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if err := checkFromAddress(item); err != nil {
			return nil, errors.New("each item must be one email address with no name")
		}
		key := strings.ToLower(item)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	if len(out) > MaxInboundAddresses {
		return nil, fmt.Errorf("at most %d addresses", MaxInboundAddresses)
	}
	return out, nil
}

// Enabled tells whether the inbound path is on.
func (i Inbound) Enabled() bool { return strings.TrimSpace(i.Addresses) != "" }

// Email is the config of the email service client. The URL and the sender
// address are required.
type Email struct {
	// URL is the base URL of the email service.
	URL string `env:"URL"`
	// Timeout is the time limit of one request to the email service.
	Timeout time.Duration `env:"TIMEOUT" envDefault:"10s"`
	// AllowInsecureHTTP lets URL use http. Use it for local tests only.
	AllowInsecureHTTP bool `env:"ALLOW_INSECURE_HTTP" envDefault:"false"`
	// From is the sender address of each reply. A sender rule of the app helpdesk
	// in the email service must allow it.
	From string `env:"FROM"`
	// FromName is the display name of the sender.
	FromName string `env:"FROM_NAME" envDefault:"Support"`
}

// ClientConfig returns the config of the email client.
func (e Email) ClientConfig() email.Config {
	return email.Config{URL: e.URL, Timeout: e.Timeout, AllowInsecureHTTP: e.AllowInsecureHTTP}
}

// Replies is the config of the reply worker.
type Replies struct {
	// PollInterval is the time between two claims of due replies.
	PollInterval time.Duration `env:"POLL_INTERVAL" envDefault:"2s"`
	// MaxAge is the age of a pending reply after which it fails with expired.
	MaxAge time.Duration `env:"MAX_AGE" envDefault:"2h"`
	// Lease is the time that a claimed reply stays hidden from other workers. It
	// must be larger than the timeout of the email client.
	Lease time.Duration `env:"LEASE" envDefault:"60s"`
	// BatchSize is the largest number of replies of one claim.
	BatchSize int `env:"BATCH_SIZE" envDefault:"10"`
}

// SLA is the config of the SLA worker.
type SLA struct {
	// PollInterval is the time between two claims of due targets.
	PollInterval time.Duration `env:"POLL_INTERVAL" envDefault:"30s"`
	// BatchSize is the largest number of due targets of one claim.
	BatchSize int `env:"BATCH_SIZE" envDefault:"100"`
}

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
		// The Origin header of a browser has a scheme and a host in lower case.
		// A value in other case would never match, so it is normalized.
		item = lowerOrigin(item)
		u, err := url.Parse(item)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Hostname() == "" ||
			u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.Opaque != "" ||
			strings.ContainsAny(item, "?#") || checkHost(u) != nil {
			return nil, errors.New("each item must be an origin with a scheme and a valid host and port, and no path, query, fragment, or user info")
		}
		out = append(out, item)
	}
	return out, nil
}

// lowerOrigin returns an origin with the scheme and the host in lower case. The
// text that does not have the form scheme://host stays as it is.
func lowerOrigin(item string) string {
	scheme, rest, found := strings.Cut(item, "://")
	if !found {
		return item
	}
	return strings.ToLower(scheme) + "://" + strings.ToLower(rest)
}

// checkHost checks the host and the port of a URL. A host name has labels of 1
// to 63 characters: lower case letters, digits, and hyphens, with no hyphen at
// the start or at the end. An IP address is also valid. A port is a number from
// 1 to 65535.
func checkHost(u *url.URL) error {
	host := u.Hostname()
	if host == "" || strings.HasSuffix(u.Host, ":") {
		return errors.New("the host or the port is empty")
	}
	if _, err := netip.ParseAddr(host); err != nil {
		if len(host) > 253 {
			return errors.New("the host is too long")
		}
		for _, label := range strings.Split(host, ".") {
			if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return errors.New("the host is not valid")
			}
			for _, r := range label {
				if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
					return errors.New("the host is not valid")
				}
			}
		}
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return errors.New("the port is not valid")
		}
	}
	return nil
}

// CheckPublicBaseURL checks the public base URL. It must be https, or http on
// localhost for development. The scheme and the host are in lower case. The host
// and the port are valid. It has no path, no query, no fragment, and no user
// info. A slash at the end is an error.
func CheckPublicBaseURL(raw string) error {
	if raw == "" {
		return errors.New("is required")
	}
	u, err := url.Parse(raw)
	if err != nil || strings.ContainsAny(raw, "?#") || u.User != nil || u.Opaque != "" || u.Path != "" || u.RawPath != "" {
		return errors.New("must be a URL with no path, no query, no fragment, and no user info")
	}
	if raw != lowerOrigin(raw) {
		return errors.New("must have the scheme and the host in lower case")
	}
	if err := checkHost(u); err != nil {
		return err
	}
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && u.Hostname() == "localhost":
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
	// InboundLog is the job that deletes the rows of the processed log of the
	// inbound email path. Its default period is DefaultInboundLogPeriod.
	InboundLog retention.Config `envPrefix:"INBOUND_LOG__"`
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
	// Revocation is the config of the listener of the revoke events of API
	// tokens.
	Revocation introspect.RevocationConfig `envPrefix:"REVOCATION__"`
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

// DefaultUIClientID is the default ID of the public client of the web UI.
const DefaultUIClientID = "helpdesk-ui"

// UI is the config of the web UI.
type UI struct {
	// ClientID is the ID of the public client of the UI in identity.
	ClientID string `env:"CLIENT_ID" envDefault:"helpdesk-ui"`
}

// CheckIssuerURL checks that the issuer is an absolute http or https URL. The
// CSP and /config.json use it.
func CheckIssuerURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("not a URL: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("must be an absolute http or https URL")
	}
	return nil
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
	UI            UI                `envPrefix:"UI__"`
	Client        clientcred.Config `envPrefix:"CLIENT__"`
	Identity      identity.Config   `envPrefix:"IDENTITY__"`
	Events        events.Config     `envPrefix:"EVENTS__"`
	Email         Email             `envPrefix:"EMAIL__"`
	Replies       Replies           `envPrefix:"REPLIES__"`
	SLA           SLA               `envPrefix:"SLA__"`
	Inbound       Inbound           `envPrefix:"INBOUND__"`
	WebForm       WebForm           `envPrefix:"WEBFORM__"`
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
	if err := CheckIssuerURL(c.Auth.Issuer); err != nil {
		errs = append(errs, fmt.Errorf("%sAUTH__ISSUER: %w", Prefix, err))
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
	if err := c.Auth.Introspect.Revocation.Validate(); err != nil {
		// The library error names only the end of the variable, so the text here
		// gives the full name and the range, and does not repeat the library text.
		errs = append(errs, fmt.Errorf("%sAUTH__INTROSPECT__REVOCATION__POLL_INTERVAL: must be from 200ms to 10s", Prefix))
	}
	for _, j := range []struct {
		name string
		cfg  retention.Config
	}{
		{"OUTBOX", c.Retention.Outbox},
		{"EVENT_STREAM", c.Retention.EventStream},
		{"AUDIT_OUTBOX", c.Retention.AuditOutbox},
		{"AUDIT_STREAM", c.Retention.AuditStream},
		{"INBOUND_LOG", c.Retention.InboundLog},
	} {
		if err := j.cfg.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("%sRETENTION__%s__*: %w", Prefix, j.name, err))
		}
	}
	errs = append(errs, c.validateEmail()...)
	errs = append(errs, c.validateSLA()...)
	errs = append(errs, c.validateInbound()...)
	errs = append(errs, c.validateWebForm()...)
	return errors.Join(errs...)
}

// validateWebForm checks the config of the web form. Each error names the
// variable. The checks of the numbers run also when the web form is off, so a
// wrong value does not wait for the day of the switch.
func (c Config) validateWebForm() []error {
	var errs []error
	w := c.WebForm
	if _, err := w.OriginList(); err != nil {
		errs = append(errs, fmt.Errorf("%sWEBFORM__ALLOWED_ORIGINS: %w", Prefix, err))
	}
	if w.OrgName != "" {
		if err := checkFromName(w.OrgName); err != nil {
			errs = append(errs, fmt.Errorf("%sWEBFORM__ORG_NAME: %w", Prefix, err))
		}
	}
	if w.Enabled && len(w.ChallengeKey.Reveal()) < MinWebFormKeyLength {
		errs = append(errs, fmt.Errorf("%sWEBFORM__CHALLENGE_KEY: must have %d bytes or more when the web form is on", Prefix, MinWebFormKeyLength))
	}
	ranges := []struct {
		name     string
		v        int
		min, max int
	}{
		{"CHALLENGE_MAX_NUMBER", w.ChallengeMaxNumber, MinWebFormMaxNumber, MaxWebFormMaxNumber},
		{"CHALLENGE_IP_LIMIT_PER_MINUTE", w.ChallengeIPLimitPerMinute, MinWebFormIPLimit, MaxWebFormIPLimit},
		{"SUBMIT_IP_LIMIT_PER_HOUR", w.SubmitIPLimitPerHour, MinWebFormIPLimit, MaxWebFormIPLimit},
		{"MAX_NEW_TICKETS_PER_SENDER_PER_HOUR", w.MaxNewTicketsPerSenderPerHour, MinWebFormSenderLimit, MaxWebFormSenderLimit},
		{"MAX_NEW_TICKETS_PER_HOUR", w.MaxNewTicketsPerHour, MinWebFormGlobalLimit, MaxWebFormGlobalLimit},
	}
	for _, r := range ranges {
		if r.v < r.min || r.v > r.max {
			errs = append(errs, fmt.Errorf("%sWEBFORM__%s: must be from %d to %d", Prefix, r.name, r.min, r.max))
		}
	}
	if w.ChallengeTTL < MinWebFormChallengeTTL || w.ChallengeTTL > MaxWebFormChallengeTTL {
		errs = append(errs, fmt.Errorf("%sWEBFORM__CHALLENGE_TTL: must be from %s to %s", Prefix, MinWebFormChallengeTTL, MaxWebFormChallengeTTL))
	}
	return errs
}

// validateInbound checks the config of the inbound email path. Each error names
// the variable.
func (c Config) validateInbound() []error {
	var errs []error
	in := c.Inbound
	if _, err := in.AddressList(); err != nil {
		errs = append(errs, fmt.Errorf("%sINBOUND__ADDRESSES: %w", Prefix, err))
	}
	if n := in.MaxNewTicketsPerSenderPerHour; n < MinInboundSenderLimit || n > MaxInboundSenderLimit {
		errs = append(errs, fmt.Errorf("%sINBOUND__MAX_NEW_TICKETS_PER_SENDER_PER_HOUR: must be from %d to %d",
			Prefix, MinInboundSenderLimit, MaxInboundSenderLimit))
	}
	if n := in.MaxNewUnverifiedTicketsPerHour; n < MinInboundUnverifiedLimit || n > MaxInboundUnverifiedLimit {
		errs = append(errs, fmt.Errorf("%sINBOUND__MAX_NEW_UNVERIFIED_TICKETS_PER_HOUR: must be from %d to %d",
			Prefix, MinInboundUnverifiedLimit, MaxInboundUnverifiedLimit))
	}
	readOK := in.ReadTimeout >= MinInboundReadTimeout && in.ReadTimeout <= MaxInboundReadTimeout
	if !readOK {
		errs = append(errs, fmt.Errorf("%sINBOUND__READ_TIMEOUT: must be from %s to %s",
			Prefix, MinInboundReadTimeout, MaxInboundReadTimeout))
	}
	switch {
	case in.ClaimIdle < MinInboundClaimIdle || in.ClaimIdle > MaxInboundClaimIdle:
		errs = append(errs, fmt.Errorf("%sINBOUND__CLAIM_IDLE: must be from %s to %s",
			Prefix, MinInboundClaimIdle, MaxInboundClaimIdle))
	case readOK && in.ClaimIdle < 2*in.ReadTimeout:
		errs = append(errs, fmt.Errorf("%sINBOUND__CLAIM_IDLE: must be 2 times %sINBOUND__READ_TIMEOUT or more", Prefix, Prefix))
	}
	if p := c.Retention.InboundLog.Period; p != 0 && p < MinInboundLogPeriod {
		errs = append(errs, fmt.Errorf("%sRETENTION__INBOUND_LOG__PERIOD: must be %s or more", Prefix, MinInboundLogPeriod))
	}
	return errs
}

// validateEmail checks the config of the email client and of the reply worker.
// Each error names the variable.
func (c Config) validateEmail() []error {
	var errs []error
	if strings.TrimSpace(c.Email.URL) == "" {
		errs = append(errs, fmt.Errorf("%sEMAIL__URL: is required", Prefix))
	}
	if err := checkFromAddress(c.Email.From); err != nil {
		errs = append(errs, fmt.Errorf("%sEMAIL__FROM: %w", Prefix, err))
	}
	if err := checkFromName(c.Email.FromName); err != nil {
		errs = append(errs, fmt.Errorf("%sEMAIL__FROM_NAME: %w", Prefix, err))
	}
	if t := c.Email.Timeout; t < MinEmailTimeout || t > MaxEmailTimeout {
		errs = append(errs, fmt.Errorf("%sEMAIL__TIMEOUT: must be from %s to %s", Prefix, MinEmailTimeout, MaxEmailTimeout))
	}
	r := c.Replies
	if r.PollInterval < MinRepliesPoll || r.PollInterval > MaxRepliesPoll {
		errs = append(errs, fmt.Errorf("%sREPLIES__POLL_INTERVAL: must be from %s to %s", Prefix, MinRepliesPoll, MaxRepliesPoll))
	}
	if r.MaxAge < MinRepliesMaxAge || r.MaxAge > MaxRepliesMaxAge {
		errs = append(errs, fmt.Errorf("%sREPLIES__MAX_AGE: must be from %s to %s", Prefix, MinRepliesMaxAge, MaxRepliesMaxAge))
	}
	if r.Lease < MinRepliesLease || r.Lease > MaxRepliesLease {
		errs = append(errs, fmt.Errorf("%sREPLIES__LEASE: must be from %s to %s", Prefix, MinRepliesLease, MaxRepliesLease))
	} else if r.Lease <= c.Email.Timeout {
		errs = append(errs, fmt.Errorf("%sREPLIES__LEASE: must be larger than %sEMAIL__TIMEOUT", Prefix, Prefix))
	}
	if r.BatchSize < MinRepliesBatchSize || r.BatchSize > MaxRepliesBatchSize {
		errs = append(errs, fmt.Errorf("%sREPLIES__BATCH_SIZE: must be from %d to %d", Prefix, MinRepliesBatchSize, MaxRepliesBatchSize))
	}
	return errs
}

// validateSLA checks the config of the SLA worker. Each error names the
// variable.
func (c Config) validateSLA() []error {
	var errs []error
	if p := c.SLA.PollInterval; p < MinSLAPoll || p > MaxSLAPoll {
		errs = append(errs, fmt.Errorf("%sSLA__POLL_INTERVAL: must be from %s to %s", Prefix, MinSLAPoll, MaxSLAPoll))
	}
	if n := c.SLA.BatchSize; n < MinSLABatchSize || n > MaxSLABatchSize {
		errs = append(errs, fmt.Errorf("%sSLA__BATCH_SIZE: must be from %d to %d", Prefix, MinSLABatchSize, MaxSLABatchSize))
	}
	return errs
}

// checkFromAddress checks that the sender is one plain email address.
func checkFromAddress(v string) error {
	if strings.TrimSpace(v) == "" {
		return errors.New("is required")
	}
	a, err := mail.ParseAddress(v)
	if err != nil || a.Name != "" || a.Address != v || strings.ContainsAny(v, "<> \t\r\n") {
		return errors.New("must be one email address with no name")
	}
	return nil
}

// checkFromName checks the display name of the sender: 1 to 100 characters and
// no control character.
func checkFromName(v string) error {
	n := utf8.RuneCountInString(v)
	if n < 1 || n > MaxFromNameLength || !utf8.ValidString(v) {
		return fmt.Errorf("must have from 1 to %d characters", MaxFromNameLength)
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return errors.New("must have no control character")
		}
	}
	return nil
}
