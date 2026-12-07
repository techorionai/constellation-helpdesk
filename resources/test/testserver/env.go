// Package testserver starts the helpdesk service in the test process, with live
// PostgreSQL and Valkey containers, the identity image, and the events image of
// the platform. Import it from test code only.
package testserver

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"text/template"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	mobycontainer "github.com/moby/moby/api/types/container"
	mobynetwork "github.com/moby/moby/api/types/network"
	"github.com/techorionai/constellation-platform-go/auth/clientcred"
	platformconfig "github.com/techorionai/constellation-platform-go/config"
	"github.com/techorionai/constellation-platform-go/resources/test/containers"
	streamsvalkey "github.com/techorionai/constellation-platform-go/streams/valkey"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcvalkey "github.com/testcontainers/testcontainers-go/modules/valkey"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
	valkeygo "github.com/valkey-io/valkey-go"
)

// The images of the tests. They are the same as in the Compose install of
// constellation-deploy. The audit service does not run in the tests. The tests
// read the audit stream of the helpdesk service.
const (
	PostgresImage = "postgres:18.7-alpine"
	ValkeyImage   = "valkey/valkey:9.0.7-alpine"
	IdentityImage = "ghcr.io/techorionai/constellation-identity:0.9.1"
	EventsImage   = "ghcr.io/techorionai/constellation-events:0.2.1"
)

// Passwords of the throwaway containers.
const (
	pgPassword = "pgpass"
	vkPassword = "vkpass"
)

// Client is a service client of the identity fixture.
type Client struct {
	ID    string
	App   string
	Roles []string
	// KeyID and PEM are the signing key of the client.
	KeyID string
	PEM   string
	// JWK is the public key for the clients file.
	x, y string
}

// Clients of the identity fixture. The client events publishes the manifest of
// the events service. It has no role, because the implicit role
// identity:service gives it the right to publish. The client helpdesk is the
// client of the service under test. It needs the role events:producer to
// register its event types. The other clients call the API of the service.
var clientSpecs = []Client{
	{ID: "events", App: "events"},
	{ID: "email", App: "email", Roles: []string{"events:producer"}},
	{ID: "helpdesk", App: "helpdesk", Roles: []string{"events:producer", "email:sender", "email:inbound_reader"}},
	{ID: "admin-svc", App: "admin", Roles: []string{"email:admin"}},
	{ID: "agent-svc", App: "agent", Roles: []string{"helpdesk:support_agent"}},
	{ID: "viewer-svc", App: "viewer", Roles: []string{"helpdesk:viewer"}},
	{ID: "sla-admin-svc", App: "sla_admin", Roles: []string{"helpdesk:admin"}},
	{ID: "reader-svc", App: "reader", Roles: []string{"events:reader"}},
	{ID: "noroles-svc", App: "noroles"},
}

// Env holds the containers and the identity fixture. Many servers can share one
// Env.
type Env struct {
	Network  *testcontainers.DockerNetwork
	PG       *tcpostgres.PostgresContainer
	VK       *tcvalkey.ValkeyContainer
	Identity testcontainers.Container
	Events   testcontainers.Container
	// Email and Mailpit are the email service and its SMTP test server.
	Email   testcontainers.Container
	Mailpit testcontainers.Container
	// EmailURL and MailpitURL are the URLs for the test process.
	EmailURL   string
	MailpitURL string
	IssuerURL  string
	// EventsURL is the URL of the events container for the test process.
	EventsURL string
	// EventsAddr is the host and port of the events container.
	EventsAddr string
	Clients    map[string]*Client

	pgAdmin *pgxpool.Pool
	mu      sync.Mutex
	sources map[string]*clientcred.Source
	dbSeq   int
	// senderRules keeps the addresses that have a sender rule.
	senderRules map[string]bool
}

var clientsTemplate = template.Must(template.New("clients").Parse(`clients:
{{- range .}}
  - id: {{.ID}}
    app: {{.App}}
    name: {{.ID}}
    keys:
      - kid: {{.KeyID}}
        jwk: { kty: EC, crv: P-256, x: "{{.X}}", y: "{{.Y}}" }
{{- if .Roles}}
    roles:
{{- range .Roles}}
      - {{.}}
{{- end}}
{{- end}}
{{- end}}
`))

type clientRow struct {
	ID, App, KeyID, X, Y string
	Roles                []string
}

// freePort returns a TCP port that is free now.
func freePort() (int, error) {
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// NewEnv starts the containers and the identity service. Call Close when the
// tests end. It is for TestMain.
func NewEnv(ctx context.Context) (_ *Env, err error) {
	e := &Env{Clients: map[string]*Client{}, sources: map[string]*clientcred.Source{}}
	defer func() {
		if err != nil {
			e.Close()
		}
	}()

	if e.Network, err = network.New(ctx); err != nil {
		return nil, fmt.Errorf("network: %w", err)
	}
	if e.PG, err = tcpostgres.Run(ctx, PostgresImage,
		tcpostgres.WithDatabase("postgres"), tcpostgres.WithUsername("postgres"), tcpostgres.WithPassword(pgPassword),
		tcpostgres.BasicWaitStrategies(), network.WithNetwork([]string{"pg"}, e.Network)); err != nil {
		return nil, fmt.Errorf("PostgreSQL: %w", err)
	}
	if e.VK, err = tcvalkey.Run(ctx, ValkeyImage,
		testcontainers.WithCmdArgs("--requirepass", vkPassword), network.WithNetwork([]string{"vk"}, e.Network)); err != nil {
		return nil, fmt.Errorf("valkey: %w", err)
	}
	pgURL, err := e.PG.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, err
	}
	if e.pgAdmin, err = pgxpool.New(ctx, pgURL); err != nil {
		return nil, fmt.Errorf("PostgreSQL admin pool: %w", err)
	}
	for _, sql := range []string{
		`CREATE ROLE identity LOGIN PASSWORD 'idpass'`,
		`CREATE DATABASE identity OWNER identity`,
		`CREATE ROLE events LOGIN PASSWORD 'evpass'`,
		`CREATE DATABASE events OWNER events`,
		`CREATE ROLE email LOGIN PASSWORD 'empass'`,
		`CREATE DATABASE email OWNER email`,
		`CREATE ROLE helpdesk LOGIN PASSWORD 'hdpass'`,
	} {
		if _, err := e.pgAdmin.Exec(ctx, sql); err != nil {
			return nil, fmt.Errorf("%s: %w", sql, err)
		}
	}

	rows := make([]clientRow, 0, len(clientSpecs))
	for _, spec := range clientSpecs {
		c := spec
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return nil, err
		}
		c.PEM = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
		c.KeyID = c.ID + "-key"
		xb, yb := make([]byte, 32), make([]byte, 32)
		key.X.FillBytes(xb)
		key.Y.FillBytes(yb)
		c.x, c.y = base64.RawURLEncoding.EncodeToString(xb), base64.RawURLEncoding.EncodeToString(yb)
		e.Clients[c.ID] = &c
		rows = append(rows, clientRow{ID: c.ID, App: c.App, KeyID: c.KeyID, X: c.x, Y: c.y, Roles: c.Roles})
	}
	var clientsFile bytes.Buffer
	if err := clientsTemplate.Execute(&clientsFile, rows); err != nil {
		return nil, err
	}

	port, err := freePort()
	if err != nil {
		return nil, err
	}
	e.IssuerURL = "http://localhost:" + strconv.Itoa(port)
	masterKey := make([]byte, 32)
	if _, err := rand.Read(masterKey); err != nil {
		return nil, err
	}
	if e.Identity, err = testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        IdentityImage,
			ExposedPorts: []string{"8080/tcp", "9090/tcp"},
			HostConfigModifier: func(hc *mobycontainer.HostConfig) {
				hc.PortBindings = mobynetwork.PortMap{
					mobynetwork.MustParsePort("8080/tcp"): {{HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: strconv.Itoa(port)}},
				}
			},
			Networks:       []string{e.Network.Name},
			NetworkAliases: map[string][]string{e.Network.Name: {"identity"}},
			Files: []testcontainers.ContainerFile{{
				Reader: bytes.NewReader(clientsFile.Bytes()), ContainerFilePath: "/etc/identity/clients.yaml", FileMode: 0o644,
			}},
			Env: map[string]string{ //nolint:gosec // Throwaway passwords of test containers.
				"IDENTITY_ISSUER":                 e.IssuerURL,
				"IDENTITY_DATABASE__URL":          "postgres://identity:idpass@pg:5432/identity?sslmode=disable",
				"IDENTITY_DATABASE__NAME":         "identity",
				"IDENTITY_VALKEY__ADDRESS":        "vk:6379",
				"IDENTITY_VALKEY__PASSWORD":       vkPassword,
				"IDENTITY_VALKEY__KEY_PREFIX":     "identity",
				"IDENTITY_SECRETS__MASTER_KEY":    base64.StdEncoding.EncodeToString(masterKey),
				"IDENTITY_SECRETS__MASTER_KEY_ID": "test",
				"IDENTITY_CLIENTS_FILE":           "/etc/identity/clients.yaml",
				"IDENTITY_RATE_LIMIT__ENABLED":    "false",
			},
			WaitingFor: wait.ForHTTP("/readyz").WithPort("9090/tcp").WithStartupTimeout(3 * time.Minute),
		},
		Started: true,
	}); err != nil {
		return nil, fmt.Errorf("identity: %w", err)
	}
	if err := e.startEvents(ctx); err != nil {
		return nil, err
	}
	if err := e.startMail(ctx); err != nil {
		return nil, err
	}
	return e, nil
}

// startEvents starts the events service in the network of the Env. The
// helpdesk service registers its event types with it, and the tests read its
// catalog.
func (e *Env) startEvents(ctx context.Context) error {
	var err error
	e.Events, err = testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:          EventsImage,
			ExposedPorts:   []string{"8080/tcp", "9090/tcp"},
			Networks:       []string{e.Network.Name},
			NetworkAliases: map[string][]string{e.Network.Name: {"events"}},
			Env: map[string]string{ //nolint:gosec // Throwaway passwords of test containers.
				"EVENTS_DATABASE__URL":                 "postgres://events:evpass@pg:5432/events?sslmode=disable",
				"EVENTS_DATABASE__NAME":                "events",
				"EVENTS_VALKEY__ADDRESS":               "vk:6379",
				"EVENTS_VALKEY__PASSWORD":              vkPassword,
				"EVENTS_VALKEY__KEY_PREFIX":            "events",
				"EVENTS_AUTH__ISSUER":                  e.IssuerURL,
				"EVENTS_AUTH__JWKS_URL":                "http://identity:8080/.well-known/jwks.json",
				"EVENTS_AUTH__ALLOW_INSECURE_HTTP":     "true",
				"EVENTS_CLIENT__ID":                    "events",
				"EVENTS_CLIENT__KEY_ID":                e.Clients["events"].KeyID,
				"EVENTS_CLIENT__PRIVATE_KEY":           e.Clients["events"].PEM,
				"EVENTS_CLIENT__ISSUER":                e.IssuerURL,
				"EVENTS_CLIENT__TOKEN_URL":             "http://identity:8080/oauth/token",
				"EVENTS_CLIENT__ALLOW_INSECURE_HTTP":   "true",
				"EVENTS_IDENTITY__URL":                 "http://identity:8080",
				"EVENTS_IDENTITY__ALLOW_INSECURE_HTTP": "true",
			},
			WaitingFor: wait.ForHTTP("/readyz").WithPort("9090/tcp").WithStartupTimeout(3 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		return fmt.Errorf("events: %w", err)
	}
	host, err := e.Events.Host(ctx)
	if err != nil {
		return err
	}
	port, err := e.Events.MappedPort(ctx, "8080/tcp")
	if err != nil {
		return err
	}
	e.EventsAddr = net.JoinHostPort(host, port.Port())
	e.EventsURL = "http://" + e.EventsAddr
	return nil
}

// Close removes the containers.
func (e *Env) Close() {
	if e.pgAdmin != nil {
		e.pgAdmin.Close()
	}
	if e.Email != nil {
		_ = testcontainers.TerminateContainer(e.Email)
	}
	if e.Mailpit != nil {
		_ = testcontainers.TerminateContainer(e.Mailpit)
	}
	if e.Events != nil {
		_ = testcontainers.TerminateContainer(e.Events)
	}
	if e.Identity != nil {
		_ = testcontainers.TerminateContainer(e.Identity)
	}
	if e.VK != nil {
		_ = testcontainers.TerminateContainer(e.VK)
	}
	if e.PG != nil {
		_ = testcontainers.TerminateContainer(e.PG)
	}
	if e.Network != nil {
		_ = e.Network.Remove(context.Background())
	}
}

// DB is a database for one helpdesk service.
type DB struct {
	URL  platformconfig.Secret
	Name string
}

// NewDB makes a new database that the user helpdesk owns.
func (e *Env) NewDB(t testing.TB) DB {
	t.Helper()
	e.mu.Lock()
	e.dbSeq++
	name := fmt.Sprintf("helpdesk_%d_%d", time.Now().UnixNano(), e.dbSeq)
	e.mu.Unlock()
	if _, err := e.pgAdmin.Exec(context.Background(), `CREATE DATABASE `+name+` OWNER helpdesk`); err != nil {
		t.Fatalf("testserver: create database: %v", err)
	}
	host, err := e.PG.Host(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	port, err := e.PG.MappedPort(context.Background(), "5432/tcp")
	if err != nil {
		t.Fatal(err)
	}
	return DB{
		URL:  platformconfig.Secret(fmt.Sprintf("postgres://helpdesk:hdpass@%s:%s/%s?sslmode=disable", host, port.Port(), name)),
		Name: name,
	}
}

// ValkeyAddress returns the address of Valkey for the test process.
func (e *Env) ValkeyAddress(t testing.TB) string {
	t.Helper()
	addr, err := e.VK.PortEndpoint(context.Background(), "6379/tcp", "")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimPrefix(addr, "tcp://")
}

// ClientConfig returns the config of the token source of a client.
func (e *Env) ClientConfig(id string) clientcred.Config {
	c, ok := e.Clients[id]
	if !ok {
		panic("testserver: unknown client " + id)
	}
	return clientcred.Config{
		ID: c.ID, KeyID: c.KeyID, PrivateKey: platformconfig.Secret(c.PEM),
		Issuer: e.IssuerURL, AllowInsecureHTTP: true, HTTPTimeout: 10 * time.Second,
	}
}

// Source returns the token source of a client. It caches the source.
func (e *Env) Source(t testing.TB, id string) *clientcred.Source {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if s, ok := e.sources[id]; ok {
		return s
	}
	s, err := clientcred.New(e.ClientConfig(id))
	if err != nil {
		t.Fatalf("testserver: token source of %s: %v", id, err)
	}
	e.sources[id] = s
	return s
}

// Token gets an access token of a client from the identity service.
func (e *Env) Token(t testing.TB, id, audience string, scopes ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tok, err := e.Source(t, id).Token(ctx, audience, scopes...)
	if err != nil {
		t.Fatalf("testserver: token of %s for %s: %v", id, audience, err)
	}
	return tok
}

// NewContainerDB makes a new database for a container in the network of the
// Env. It returns the URL for that network and the name of the database.
func (e *Env) NewContainerDB(t testing.TB) (string, string) {
	t.Helper()
	db := e.NewDB(t)
	return "postgres://helpdesk:hdpass@pg:5432/" + db.Name + "?sslmode=disable", db.Name
}

// ContainerEnv returns the environment variables that a helpdesk container in
// the network of the Env needs. The issuer stays the public URL of identity,
// because it is the iss claim of the tokens. The JWKS URL, the token URL, the
// introspection URL, and the identity URL use the network alias of the
// identity container. The container uses the default user of Valkey.
func (e *Env) ContainerEnv(t testing.TB) map[string]string {
	t.Helper()
	dbURL, dbName := e.NewContainerDB(t)
	return map[string]string{ //nolint:gosec // Throwaway passwords of test containers.
		"HELPDESK_DATABASE__URL":                         dbURL,
		"HELPDESK_DATABASE__NAME":                        dbName,
		"HELPDESK_VALKEY__ADDRESS":                       "vk:6379",
		"HELPDESK_VALKEY__PASSWORD":                      vkPassword,
		"HELPDESK_VALKEY__KEY_PREFIX":                    "helpdesk",
		"HELPDESK_AUTH__ISSUER":                          e.IssuerURL,
		"HELPDESK_AUTH__JWKS_URL":                        "http://identity:8080/.well-known/jwks.json",
		"HELPDESK_AUTH__ALLOW_INSECURE_HTTP":             "true",
		"HELPDESK_AUTH__INTROSPECT__URL":                 "http://identity:8080/oauth/introspect",
		"HELPDESK_AUTH__INTROSPECT__ALLOW_INSECURE_HTTP": "true",
		"HELPDESK_CLIENT__ID":                            "helpdesk",
		"HELPDESK_CLIENT__KEY_ID":                        e.Clients["helpdesk"].KeyID,
		"HELPDESK_CLIENT__PRIVATE_KEY":                   e.Clients["helpdesk"].PEM,
		"HELPDESK_CLIENT__ISSUER":                        e.IssuerURL,
		"HELPDESK_CLIENT__TOKEN_URL":                     "http://identity:8080/oauth/token",
		"HELPDESK_CLIENT__ALLOW_INSECURE_HTTP":           "true",
		"HELPDESK_IDENTITY__URL":                         "http://identity:8080",
		"HELPDESK_IDENTITY__ALLOW_INSECURE_HTTP":         "true",
		"HELPDESK_EVENTS__URL":                           "http://events:8080",
		"HELPDESK_EVENTS__ALLOW_INSECURE_HTTP":           "true",
		"HELPDESK_EMAIL__URL":                            "http://email:8080",
		"HELPDESK_EMAIL__ALLOW_INSECURE_HTTP":            "true",
		"HELPDESK_EMAIL__FROM":                           HelpdeskFrom,
		"HELPDESK_PUBLIC_BASE_URL":                       TestPublicBaseURL,
	}
}

// NetworkName returns the name of the container network.
func (e *Env) NetworkName() string { return e.Network.Name }

// ValkeyAdmin returns a client of the default user of Valkey. The user has all
// rights. It closes the client at cleanup.
func (e *Env) ValkeyAdmin(t testing.TB) valkeygo.Client {
	t.Helper()
	c, err := valkeygo.NewClient(valkeygo.ClientOption{
		InitAddress: []string{e.ValkeyAddress(t)}, Password: vkPassword, DisableCache: true,
	})
	if err != nil {
		t.Fatalf("testserver: valkey admin client: %v", err)
	}
	t.Cleanup(c.Close)
	return c
}

// ACLSelectors returns the ACL selectors of the user of the helpdesk service as
// separate texts, each in parentheses: the producer selector, the identity read
// selector, and the audit producer selector of platform-go.
func ACLSelectors() []string {
	re := regexp.MustCompile(`\([^)]*\)`)
	out := re.FindAllString(streamsvalkey.ACLSelectors("helpdesk", streamsvalkey.ReadStreams("identity"), streamsvalkey.ConsumeStreams("email")), -1)
	return append(out, re.FindAllString(streamsvalkey.AuditProducerSelectors("helpdesk"), -1)...)
}

// NewValkeyACLUser makes an ACL user like the user of the helpdesk service in
// production. It has the key pattern ~helpdesk:*, the command rule of
// platform-go, the producer selector, the identity read selector, and the audit producer selector. It
// also registers the app helpdesk in audit.apps as the admin user, as the
// provisioner does. It returns the name and the password.
func (e *Env) NewValkeyACLUser(t testing.TB) (string, string) {
	t.Helper()
	e.mu.Lock()
	e.dbSeq++
	n := e.dbSeq
	e.mu.Unlock()
	user := fmt.Sprintf("helpdesk_acl_%d_%d", time.Now().UnixNano(), n)
	password := fmt.Sprintf("pw%d", time.Now().UnixNano())
	args := []string{"ACL", "SETUSER", user, "on", ">" + password, "~helpdesk:*"}
	args = append(args, strings.Fields(containers.ACLRule)...)
	args = append(args, ACLSelectors()...)
	admin := e.ValkeyAdmin(t)
	if err := admin.Do(context.Background(), admin.B().Arbitrary(args[0]).Args(args[1:]...).Build()).Error(); err != nil {
		t.Fatalf("testserver: ACL SETUSER: %v", err)
	}
	containers.RegisterAuditApps(t, admin, "helpdesk")
	return user, password
}

// APIToken makes an active personal API token in the identity database of the
// Env. The identity image makes such a token only for a user session, and the
// test environment has no user login. The helper writes a user, the role
// assignments of the user, and a token row, so that the introspection of the
// identity container runs for real. Each role has the form app:role, for
// example helpdesk:support_agent. The scope of the token is the set of the
// permissions of the roles in the current manifests, so the helper waits for the
// publish of the manifests. It returns the token value and the token ID.
//
// The helper writes to the tables of the identity image 0.9.1: users,
// user_roles, role_permissions, and api_tokens. It can break with a new identity
// schema. Check the column names again when the image version changes.
func (e *Env) APIToken(t testing.TB, userRoles ...string) (value, id string) {
	t.Helper()
	value, id, _ = e.APITokenUser(t, userRoles...)
	return value, id
}

// APITokenUser is like APIToken. It also returns the ID of the user of the token.
// The user ID is the sub of the token, so it is the principal ID of a call with the
// token.
func (e *Env) APITokenUser(t testing.TB, userRoles ...string) (value, id, userID string) {
	t.Helper()
	ctx := context.Background()
	base, err := e.PG.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("testserver: PostgreSQL URL: %v", err)
	}
	identityURL := strings.Replace(base, "/postgres?", "/identity?", 1)
	if identityURL == base {
		t.Fatalf("testserver: the PostgreSQL URL has no /postgres? database part")
	}
	pool, err := pgxpool.New(ctx, identityURL)
	if err != nil {
		t.Fatalf("testserver: open the identity database: %v", err)
	}
	t.Cleanup(pool.Close)

	// Wait until each role has at least one permission, so that the scope is
	// complete for a user with more than one role.
	var scope []string
	deadline := time.Now().Add(30 * time.Second)
	for {
		scope = scope[:0]
		complete := true
		for _, r := range userRoles {
			app, role, ok := strings.Cut(r, ":")
			if !ok {
				t.Fatalf("testserver: role %q is not app:role", r)
			}
			rows, err := pool.Query(ctx, `SELECT permission FROM role_permissions WHERE app = $1 AND role = $2`, app, role)
			if err != nil {
				t.Fatalf("testserver: read the permissions of %s: %v", r, err)
			}
			n := 0
			for rows.Next() {
				var p string
				if err := rows.Scan(&p); err != nil {
					t.Fatalf("testserver: scan: %v", err)
				}
				if !slices.Contains(scope, p) {
					scope = append(scope, p)
				}
				n++
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				t.Fatalf("testserver: read the permissions of %s: %v", r, err)
			}
			complete = complete && n > 0
		}
		if complete || time.Now().After(deadline) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if len(scope) == 0 || len(userRoles) == 0 {
		t.Fatalf("testserver: the roles %v have no permissions in the identity database", userRoles)
	}

	userID, tokenID := uuid.NewString(), uuid.NewString()
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	value = "cpat_" + base64.RawURLEncoding.EncodeToString(secret)
	sum := sha256.Sum256([]byte(value))
	now := time.Now().UTC()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, email, name, status, created_at, updated_at)
		VALUES ($1, $2, 'Test user', 'active', $3, $3)`, userID, userID+"@example.com", now); err != nil {
		t.Fatalf("testserver: insert the user: %v", err)
	}
	for _, r := range userRoles {
		app, role, _ := strings.Cut(r, ":")
		if _, err := pool.Exec(ctx, `INSERT INTO user_roles (user_id, app, role, source) VALUES ($1, $2, $3, 'api')`,
			userID, app, role); err != nil {
			t.Fatalf("testserver: insert the role: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO api_tokens (id, token_hash, user_id, name, scope, created_at, expires_at)
		VALUES ($1, $2, $3, 'test token', $4, $5, $6)`,
		tokenID, hex.EncodeToString(sum[:]), userID, strings.Join(scope, " "), now, now.Add(24*time.Hour)); err != nil {
		t.Fatalf("testserver: insert the token: %v", err)
	}
	return value, tokenID, userID
}
