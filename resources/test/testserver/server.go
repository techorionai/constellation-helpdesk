package testserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/techorionai/constellation-platform-go/auth/introspect"
	"github.com/techorionai/constellation-platform-go/clients/events"
	clientpg "github.com/techorionai/constellation-platform-go/clients/postgres"
	clientvk "github.com/techorionai/constellation-platform-go/clients/valkey"
	platformconfig "github.com/techorionai/constellation-platform-go/config"
	"github.com/techorionai/constellation-platform-go/retention"

	"github.com/techorionai/constellation-helpdesk/internal/config"
	"github.com/techorionai/constellation-helpdesk/internal/services"
)

type settings struct {
	db        *DB
	logger    *slog.Logger
	client    string
	configure []func(*config.Config)
	clock     func() time.Time
	noACL     bool
	webFS     fs.FS
	webSet    bool
	// defaultGroup selects the consumer group helpdesk of production, with the
	// start ID 0. Without it, each server has a group of its own.
	defaultGroup bool
}

// Option changes a test server.
type Option func(*settings)

// WithDB uses an existing database, for example for a second instance.
func WithDB(db DB) Option { return func(s *settings) { s.db = &db } }

// WithLogger sets the logger of the service, for example a LogCapture.
func WithLogger(l *slog.Logger) Option { return func(s *settings) { s.logger = l } }

// WithClock sets the clock of the commands.
func WithClock(now func() time.Time) Option { return func(s *settings) { s.clock = now } }

// WithDefaultValkeyUser makes the service connect with the default user of
// Valkey, which has all rights. Without this option, the service connects with
// an ACL user that has the key pattern ~helpdesk:*, the producer selector, the
// identity read selector, the consumer selector of the email stream, and the audit
// producer selector of platform-go, as in production.
func WithDefaultValkeyUser() Option { return func(s *settings) { s.noACL = true } }

// WithWebFS gives the web UI files to the service, for example an fstest.MapFS.
func WithWebFS(f fs.FS) Option { return func(s *settings) { s.webFS, s.webSet = f, true } }

// WithDefaultInboundGroup makes the inbound consumer use the consumer group
// helpdesk with the start ID 0, as in production. Without this option, each
// server reads with a group of its own that starts at the end of the stream, so
// that the servers of other tests do not take its events (all tests share one
// stream of the email service).
func WithDefaultInboundGroup() Option { return func(s *settings) { s.defaultGroup = true } }

// WithInbound turns the inbound email path on. The service reads inbound
// messages from the local server, and it accepts mail for the addresses. The
// limits and the times are the test values: a read timeout of 5 seconds and a
// claim idle time of 10 seconds.
func WithInbound(in *InboundServer, addresses ...string) Option {
	return WithConfigure(func(c *config.Config) {
		c.Email.URL = in.URL
		c.Inbound.Addresses = strings.Join(addresses, ",")
	})
}

// WithConfigure changes the config before the service starts.
func WithConfigure(f func(*config.Config)) Option {
	return func(s *settings) { s.configure = append(s.configure, f) }
}

// TestPublicBaseURL is the public base URL in the config of a test server. The
// MCP resource URL and the link templates use it.
const TestPublicBaseURL = "http://localhost:8081"

// Server is a running helpdesk service.
type Server struct {
	App        *services.App
	Config     config.Config
	DB         DB
	ValkeyUser string
	// InboundGroup is the consumer group of the inbound path. It is only used
	// when the config has support addresses.
	InboundGroup string
	PublicURL    string
	AdminURL     string

	stopOnce sync.Once
	poolOnce sync.Once
	pool     *pgxpool.Pool
}

// Start starts the helpdesk service in the test process. It uses the client
// helpdesk of the identity fixture and a new database. The cleanup of the test
// stops it.
func (e *Env) Start(t testing.TB, opts ...Option) *Server {
	t.Helper()
	srv, err := e.StartE(t, opts...)
	if err != nil {
		t.Fatalf("testserver: start the helpdesk service: %v", err)
	}
	t.Cleanup(srv.Stop)
	if srv.Config.Inbound.Enabled() {
		e.WaitConsumerGroup(t, srv.InboundGroup)
	}
	return srv
}

// StartE is Start with an error result. It is safe to call it from a goroutine
// of a test. The caller stops the server.
func (e *Env) StartE(t testing.TB, opts ...Option) (*Server, error) {
	s := settings{client: "helpdesk"}
	for _, o := range opts {
		o(&s)
	}
	var db DB
	if s.db != nil {
		db = *s.db
	} else {
		db = e.NewDB(t)
	}
	cfg := config.Config{
		LogLevel: slog.LevelInfo,
		HTTP:     config.HTTP{Addr: "127.0.0.1:0"},
		Database: clientpg.Config{URL: db.URL, Database: db.Name, MaxConns: 10, ConnectTimeout: 5 * time.Second},
		Valkey:   clientvk.Config{Address: e.ValkeyAddress(t), Password: vkPassword, KeyPrefix: "helpdesk", DialTimeout: 5 * time.Second},
		Auth: config.Auth{
			Issuer: e.IssuerURL, RefreshInterval: time.Minute, MinRefetchInterval: time.Second,
			Leeway: 30 * time.Second, HTTPTimeout: 5 * time.Second, AllowInsecureHTTP: true,
			Introspect: config.Introspect{
				CacheTTL: 30 * time.Second, InactiveTTL: 5 * time.Second, CacheSize: 10000, InactiveCacheSize: 1000,
				MaxConcurrent: 16, MaxCallsPerSecond: 20, HTTPTimeout: 5 * time.Second, AllowInsecureHTTP: true,
				Revocation: introspect.RevocationConfig{PollInterval: 200 * time.Millisecond},
			},
		},
		PublicBaseURL: TestPublicBaseURL,
		Client:        e.ClientConfig(s.client),
		Events:        events.Config{URL: e.EventsURL, Timeout: 10 * time.Second, AllowInsecureHTTP: true},
		Email: config.Email{
			URL: e.EmailURL, Timeout: 10 * time.Second, AllowInsecureHTTP: true, From: HelpdeskFrom, FromName: "Support",
		},
		Replies: config.Replies{PollInterval: 200 * time.Millisecond, MaxAge: 2 * time.Hour, Lease: time.Minute, BatchSize: 10},
		// The SLA worker polls slowly by default. A test that needs a fast worker
		// sets a short interval with WithConfigure.
		SLA: config.SLA{PollInterval: config.MaxSLAPoll, BatchSize: 100},
	}
	e.EnsureSenderRule(t, HelpdeskFrom)
	cfg.Audit.RefusedLimitPerMinute = config.DefaultRefusedLimitPerMinute
	job := retention.Config{Interval: time.Hour, BatchSize: retention.DefaultBatchSize}
	cfg.Retention = config.Retention{Outbox: job, EventStream: job, AuditOutbox: job, AuditStream: job, InboundLog: job}
	cfg.Inbound = config.Inbound{
		MaxNewTicketsPerSenderPerHour: 20, MaxNewUnverifiedTicketsPerHour: 200,
		ReadTimeout: 5 * time.Second, ClaimIdle: 10 * time.Second,
	}
	valkeyUser := ""
	if !s.noACL {
		var pw string
		valkeyUser, pw = e.NewValkeyACLUser(t)
		cfg.Valkey.Username, cfg.Valkey.Password = valkeyUser, platformconfig.Secret(pw)
	}
	cfg.Admin.Addr = "127.0.0.1:0"
	cfg.Admin.CheckTimeout = 2 * time.Second
	cfg.Admin.DrainDelay = time.Millisecond
	cfg.Identity.URL = e.IssuerURL
	cfg.Identity.Timeout = 10 * time.Second
	cfg.Identity.AllowInsecureHTTP = true
	for _, f := range s.configure {
		f(&cfg)
	}
	logger := s.logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	svcOpts := []services.Option{services.WithLogger(logger)}
	if s.clock != nil {
		svcOpts = append(svcOpts, services.WithClock(s.clock))
	}
	if s.webSet {
		svcOpts = append(svcOpts, services.WithWebFS(s.webFS))
	}
	group := ""
	if !s.defaultGroup {
		group = e.newInboundGroup()
		svcOpts = append(svcOpts, services.WithInboundGroup(group, "$"))
	}
	app, err := services.Start(context.Background(), cfg, svcOpts...)
	if err != nil {
		return nil, err
	}
	inboundGroup := group
	if s.defaultGroup {
		inboundGroup = "helpdesk"
	}
	srv := &Server{
		App: app, Config: cfg, DB: db, ValkeyUser: valkeyUser, InboundGroup: inboundGroup,
		PublicURL: "http://" + app.PublicAddr(), AdminURL: "http://" + app.AdminAddr(),
	}
	return srv, nil
}

// Stop stops the service. It is safe to call it more than one time.
func (s *Server) Stop() {
	s.stopOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = s.App.Shutdown(ctx)
	})
}

// Ready returns the status of /readyz.
func (s *Server) Ready() int {
	resp, err := http.Get(s.AdminURL + "/readyz") //nolint:gosec,noctx // The URL is the local admin port of a test.
	if err != nil {
		return 0
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

// WaitReady waits until /readyz is 200.
func (s *Server) WaitReady(t testing.TB) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if s.Ready() == http.StatusOK {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("testserver: /readyz is %d after 90 seconds", s.Ready())
}

// Response is the answer of a request.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// JSON decodes the body into v.
func (r Response) JSON(t testing.TB, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("testserver: body %q is not JSON: %v", r.Body, err)
	}
}

// Code returns the code of a Problem body.
func (r Response) Code(t testing.TB) string {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	r.JSON(t, &p)
	return p.Code
}

// Do sends a request to the public server with a bearer token. A token ""
// sends no header.
func (s *Server) Do(t testing.TB, method, path, token string, body []byte) Response {
	t.Helper()
	return DoURL(t, method, s.PublicURL+path, token, body)
}

// DoHeaders is like Do with more request headers.
func (s *Server) DoHeaders(t testing.TB, method, path, token string, body []byte, headers map[string]string) Response {
	t.Helper()
	return doURL(t, method, s.PublicURL+path, token, body, headers)
}

// DoURL sends a request with a bearer token. A token "" sends no header.
func DoURL(t testing.TB, method, url, token string, body []byte) Response {
	t.Helper()
	return doURL(t, method, url, token, body, nil)
}

func doURL(t testing.TB, method, url, token string, body []byte, headers map[string]string) Response {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("testserver: %s %s: %v", method, url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return Response{Status: resp.StatusCode, Header: resp.Header, Body: data}
}

// DoEvents reads a path of the events service with a catalog read token of the
// client reader-svc.
func (e *Env) DoEvents(t testing.TB, path string) Response {
	t.Helper()
	return DoURL(t, http.MethodGet, e.EventsURL+path, e.Token(t, "reader-svc", "events", "events:catalog:read"), nil)
}

// LogCapture is a slog handler that keeps the records as text.
type LogCapture struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// NewLogCapture makes a logger that writes JSON records to the capture.
func NewLogCapture() (*slog.Logger, *LogCapture) {
	c := &LogCapture{}
	return slog.New(slog.NewJSONHandler(&lockedWriter{c}, &slog.HandlerOptions{Level: slog.LevelDebug})), c
}

type lockedWriter struct{ c *LogCapture }

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.c.mu.Lock()
	defer w.c.mu.Unlock()
	return w.c.buf.Write(p)
}

// Text returns all records.
func (c *LogCapture) Text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.String()
}

// Pool opens a connection pool to the database. It closes the pool at cleanup.
func (d DB) Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), string(d.URL))
	if err != nil {
		t.Fatalf("testserver: open the database %s: %v", d.Name, err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Pool returns a connection pool of the test to the database of the service.
// All calls of one server share the pool. It closes at cleanup.
func (s *Server) Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	s.poolOnce.Do(func() {
		pool, err := pgxpool.New(context.Background(), string(s.DB.URL))
		if err != nil {
			t.Fatalf("testserver: open the database %s: %v", s.DB.Name, err)
		}
		t.Cleanup(pool.Close)
		s.pool = pool
	})
	return s.pool
}
