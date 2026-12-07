//go:build integration

package services_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
)

// env is the shared containers of the package.
var env *testserver.Env

// metricReader reads the metrics that the services of the tests write. TestMain
// sets the global meter provider before the first service starts.
var metricReader = sdkmetric.NewManualReader()

func TestMain(m *testing.M) {
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(metricReader)))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	e, err := testserver.NewEnv(ctx)
	cancel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "the test environment does not start: %v\n", err)
		os.Exit(1)
	}
	env = e
	code := m.Run()
	env.Close()
	os.Exit(code)
}

// Scopes of the contract.
const (
	customerRead   = "helpdesk:customer:read"
	customerWrite  = "helpdesk:customer:write"
	ticketRead     = "helpdesk:ticket:read"
	ticketWrite    = "helpdesk:ticket:write"
	ticketReply    = "helpdesk:ticket:reply"
	slaPolicyWrite = "helpdesk:sla_policy:write"
	teamWrite      = "helpdesk:team:write"
)

// Action keys of the audit entries.
const (
	actionCreate = "helpdesk:customer:create"
	actionUpdate = "helpdesk:customer:update"
)

// started starts a service and waits until it is ready.
func started(t *testing.T, opts ...testserver.Option) *testserver.Server {
	t.Helper()
	srv := env.Start(t, opts...)
	srv.WaitReady(t)
	return srv
}

// agentToken is a token of the client agent-svc, which has the role
// helpdesk:support_agent, with all 5 scopes.
func agentToken(t *testing.T) string {
	t.Helper()
	return env.Token(t, "agent-svc", "helpdesk", customerRead, customerWrite, ticketRead, ticketWrite, ticketReply)
}

// adminToken is a token of the client sla-admin-svc, which has the role
// helpdesk:admin, with all 7 scopes.
func adminToken(t *testing.T) string {
	t.Helper()
	return env.Token(t, "sla-admin-svc", "helpdesk", customerRead, customerWrite, ticketRead, ticketWrite, ticketReply, slaPolicyWrite, teamWrite)
}

// viewerToken is a token of the client viewer-svc, which has the role
// helpdesk:viewer, with the 2 read scopes.
func viewerToken(t *testing.T) string {
	t.Helper()
	return env.Token(t, "viewer-svc", "helpdesk", customerRead, ticketRead)
}

// scopedToken is a token of agent-svc with fewer scopes than its role gives.
func scopedToken(t *testing.T, scopes ...string) string {
	t.Helper()
	return env.Token(t, "agent-svc", "helpdesk", scopes...)
}

func jsonBody(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// customer is the Customer model of the contract.
type customer struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Phone     *string   `json:"phone"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type customerPage struct {
	Items         []customer `json:"items"`
	NextPageToken string     `json:"nextPageToken"`
}

type problem struct {
	Code          string   `json:"code"`
	Status        int      `json:"status"`
	MissingScopes []string `json:"missingScopes"`
	Errors        []struct {
		Field string `json:"field"`
		Code  string `json:"code"`
	} `json:"errors"`
}

func problemOf(t *testing.T, resp testserver.Response) problem {
	t.Helper()
	var p problem
	resp.JSON(t, &p)
	return p
}

func createCustomer(t *testing.T, srv *testserver.Server, token, name, email string) testserver.Response {
	t.Helper()
	return srv.Do(t, http.MethodPost, "/v1/customers", token, jsonBody(t, map[string]string{"name": name, "email": email}))
}

// mustCreate creates a customer and expects 201.
func mustCreate(t *testing.T, srv *testserver.Server, token, name, email string) customer {
	t.Helper()
	resp := createCustomer(t, srv, token, name, email)
	if resp.Status != http.StatusCreated {
		t.Fatalf("create customer: status = %d, body = %s", resp.Status, resp.Body)
	}
	var c customer
	resp.JSON(t, &c)
	return c
}

func patchCustomer(t *testing.T, srv *testserver.Server, token, id string, body map[string]any) testserver.Response {
	t.Helper()
	return srv.Do(t, http.MethodPatch, "/v1/customers/"+id, token, jsonBody(t, body))
}

// count returns the result of a query that selects one number in the database
// of the service.
func count(t *testing.T, srv *testserver.Server, query string, args ...any) int {
	t.Helper()
	var n int
	if err := srv.Pool(t).QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return n
}

// readers makes the readers of the event stream and of the audit stream. Make
// them before the first request of a test.
func readers(t *testing.T) (events, audits *testserver.StreamReader) {
	t.Helper()
	return env.NewStreamReader(t, testserver.EventStream), env.NewStreamReader(t, testserver.AuditStream)
}

// settle is the time that a test waits to show that no entry arrives.
const settle = 1500 * time.Millisecond

// randomAPIToken makes a string with the format of a personal API token: the
// prefix cpat_ and 43 characters of the base64url alphabet.
func randomAPIToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return "cpat_" + base64.RawURLEncoding.EncodeToString(b)
}

func assertNoStore(t *testing.T, label string, resp testserver.Response) {
	t.Helper()
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("%s: Cache-Control = %q, want no-store", label, got)
	}
	if got := resp.Header.Get("Pragma"); got != "no-cache" {
		t.Errorf("%s: Pragma = %q, want no-cache", label, got)
	}
}

// onlyActions returns the actions and the results of audit entries as text, for
// a short check, for example "helpdesk:customer:create=success".
func onlyActions(entries []testserver.AuditEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Entry.Action+"="+e.Entry.Result)
	}
	return out
}

func joined(s []string) string { return strings.Join(s, ",") }

// assertJSON checks that two JSON texts have the same value. The database
// changes the white space and the order of the members of the event data.
func assertJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("%s is not JSON: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	gb, _ := json.Marshal(g)
	wb, _ := json.Marshal(w)
	if string(gb) != string(wb) {
		t.Fatalf("JSON = %s, want %s", gb, wb)
	}
}
