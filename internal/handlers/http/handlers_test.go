package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/executor"
	platformmock "github.com/techorionai/constellation-platform-go/resources/test/mock"

	"github.com/techorionai/constellation-helpdesk/api/openapi"
	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/app/queries"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	httpapi "github.com/techorionai/constellation-helpdesk/internal/handlers/http"
)

const id = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"

// U5: the scope table of the embedded spec. Each route has the scope of the
// contract. A spec with no x-required-scopes is an error.
func TestU5_ScopeTable(t *testing.T) {
	table, err := httpapi.NewScopeTable(openapi.Spec)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"GET /v1/customers":                   "helpdesk:customer:read",
		"POST /v1/customers":                  "helpdesk:customer:write",
		"GET /v1/customers/{customerId}":      "helpdesk:customer:read",
		"PATCH /v1/customers/{customerId}":    "helpdesk:customer:write",
		"POST /v1/customers:lookup":           "helpdesk:customer:read",
		"GET /v1/tickets":                     "helpdesk:ticket:read",
		"POST /v1/tickets":                    "helpdesk:ticket:write",
		"GET /v1/tickets/{ticketId}":          "helpdesk:ticket:read",
		"PATCH /v1/tickets/{ticketId}":        "helpdesk:ticket:write",
		"GET /v1/tickets/{ticketId}/messages": "helpdesk:ticket:read",
		"POST /v1/tickets/{ticketId}/replies": "helpdesk:ticket:reply",
		"GET /v1/sla-policies":                "helpdesk:ticket:read",
		"PUT /v1/sla-policies/{priority}":     "helpdesk:sla_policy:write",
		// U13: the routes of the teams, of the members, and of the assignment.
		"PUT /v1/tickets/{ticketId}/assignment":           "helpdesk:ticket:write",
		"GET /v1/teams":                                   "helpdesk:ticket:read",
		"POST /v1/teams":                                  "helpdesk:team:write",
		"GET /v1/teams/{teamId}":                          "helpdesk:ticket:read",
		"PATCH /v1/teams/{teamId}":                        "helpdesk:team:write",
		"DELETE /v1/teams/{teamId}":                       "helpdesk:team:write",
		"GET /v1/teams/{teamId}/members":                  "helpdesk:ticket:read",
		"PUT /v1/teams/{teamId}/members/{principalId}":    "helpdesk:team:write",
		"DELETE /v1/teams/{teamId}/members/{principalId}": "helpdesk:team:write",
	}
	if len(table) != len(want) {
		t.Fatalf("the table has %d routes, want %d: %v", len(table), len(want), table)
	}
	for route, scope := range want {
		if got := table[route]; len(got) != 1 || got[0] != scope {
			t.Errorf("%s: scopes = %v, want [%s]", route, got, scope)
		}
	}

	spec := "paths:\n  /v1/things:\n    get:\n      operationId: Things_list\n      x-required-scopes: []\n    post:\n      operationId: Things_create\n"
	_, err = httpapi.NewScopeTable([]byte(spec))
	if err == nil || !strings.Contains(err.Error(), "Things_list") || !strings.Contains(err.Error(), "Things_create") {
		t.Fatalf("error = %v, want both operations named", err)
	}

	// A route with no entry gives 500.
	srv := httpapi.New(httpapi.Deps{Verifier: &platformmock.Verifier{}, Scopes: httpapi.ScopeTable{}})
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/customers", nil)
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

// U13: the route class from the scope table. The lookup of a customer is a POST
// and it is a read route.
func TestU13_RouteClass(t *testing.T) {
	table := mustTable(t)
	for pattern, want := range map[string]httpapi.RouteClass{
		"POST /v1/customers:lookup":           httpapi.ClassRead,
		"GET /v1/customers/{customerId}":      httpapi.ClassRead,
		"GET /v1/customers":                   httpapi.ClassRead,
		"POST /v1/customers":                  httpapi.ClassWrite,
		"PATCH /v1/customers/{customerId}":    httpapi.ClassWrite,
		"POST /v1/tickets":                    httpapi.ClassWrite,
		"PATCH /v1/tickets/{ticketId}":        httpapi.ClassWrite,
		"GET /v1/tickets":                     httpapi.ClassRead,
		"GET /v1/tickets/{ticketId}/messages": httpapi.ClassRead,
		"POST /v1/tickets/{ticketId}/replies": httpapi.ClassWrite,
	} {
		scopes, ok := table[pattern]
		if !ok {
			t.Fatalf("the scope table has no route %q", pattern)
		}
		if got := httpapi.ClassOf(scopes); got != want {
			t.Errorf("%s: class = %d, want %d", pattern, got, want)
		}
	}
	if err := httpapi.CheckAuditRoutes(table); err != nil {
		t.Fatalf("the audit data of the routes: %v", err)
	}
	// A new write route with no audit data, and an audit route that is a read
	// route, are errors.
	broken := httpapi.ScopeTable{}
	for k, v := range table {
		broken[k] = v
	}
	broken["POST /v1/things"] = []string{"helpdesk:ticket:write"}
	// U13: a route of the scope helpdesk:ticket:reply with no audit data is an
	// error. The scope does not end with ":write", so the write scope list gives
	// the class.
	broken["POST /v1/tickets/{ticketId}/forward"] = []string{"helpdesk:ticket:reply"}
	broken["POST /v1/customers:lookup"] = []string{"helpdesk:customer:write"}
	delete(broken, "POST /v1/tickets")
	err := httpapi.CheckAuditRoutes(broken)
	if err == nil {
		t.Fatal("a table with a write route that has no audit data must fail")
	}
	for _, want := range []string{"POST /v1/things", "POST /v1/tickets", "POST /v1/customers:lookup", "POST /v1/tickets/{ticketId}/forward"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not name %q: %v", want, err)
		}
	}
}

type harness struct {
	srv     http.Handler
	mu      sync.Mutex
	denied  []string
	invalid []string
	created int
}

func newHarness(t *testing.T, p auth.Principal) *harness {
	t.Helper()
	table, err := httpapi.NewScopeTable(openapi.Spec)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{}
	customer := domain.Customer{ID: id, Name: "Ada", Email: "ada@example.com"}
	ticket := domain.Ticket{
		ID: id, Number: 1, Subject: "S", Status: domain.StatusOpen, Priority: domain.PriorityNormal, CustomerID: id,
	}
	deps := httpapi.Deps{
		CreateCustomer: executor.FuncWithReturn[commands.CreateCustomer, domain.Customer](
			func(context.Context, commands.CreateCustomer) (domain.Customer, error) {
				h.created++
				return customer, nil
			}),
		UpdateCustomer: executor.FuncWithReturn[commands.UpdateCustomer, domain.Customer](
			func(context.Context, commands.UpdateCustomer) (domain.Customer, error) {
				return domain.Customer{}, apperrors.NewNotFound("customer_not_found", "The customer does not exist.")
			}),
		GetCustomer: executor.FuncWithReturn[queries.GetCustomer, domain.Customer](
			func(context.Context, queries.GetCustomer) (domain.Customer, error) { return customer, nil }),
		LookupCustomer: executor.FuncWithReturn[queries.LookupCustomer, domain.Customer](
			func(context.Context, queries.LookupCustomer) (domain.Customer, error) { return customer, nil }),
		ListCustomers: executor.FuncWithReturn[queries.ListCustomers, queries.ListCustomersResult](
			func(context.Context, queries.ListCustomers) (queries.ListCustomersResult, error) {
				return queries.ListCustomersResult{Items: []domain.Customer{customer}}, nil
			}),
		CreateTicket: executor.FuncWithReturn[commands.CreateTicket, domain.Ticket](
			func(context.Context, commands.CreateTicket) (domain.Ticket, error) { return ticket, nil }),
		UpdateTicket: executor.FuncWithReturn[commands.UpdateTicket, domain.Ticket](
			func(context.Context, commands.UpdateTicket) (domain.Ticket, error) {
				return domain.Ticket{}, apperrors.NewNotFound("ticket_not_found", "The ticket does not exist.")
			}),
		GetTicket: executor.FuncWithReturn[queries.GetTicket, domain.Ticket](
			func(context.Context, queries.GetTicket) (domain.Ticket, error) { return ticket, nil }),
		ListTickets: executor.FuncWithReturn[queries.ListTickets, queries.ListTicketsResult](
			func(context.Context, queries.ListTickets) (queries.ListTicketsResult, error) {
				return queries.ListTicketsResult{Items: []domain.Ticket{ticket}}, nil
			}),
		Verifier: &platformmock.Verifier{VerifyFunc: func(context.Context, string) (auth.Principal, error) { return p, nil }},
		Scopes:   table,
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		AuditDenied: func(_ context.Context, _ auth.Principal, action, targetType, targetID string) {
			h.mu.Lock()
			h.denied = append(h.denied, action+"|"+targetType+"|"+targetID)
			h.mu.Unlock()
		},
	}
	deps.AuditInvalid = func(_ context.Context, _ auth.Principal, action, targetType, targetID, code string) {
		h.mu.Lock()
		h.invalid = append(h.invalid, action+"|"+targetType+"|"+targetID+"|"+code)
		h.mu.Unlock()
	}
	h.srv = httpapi.New(deps).Handler()
	return h
}

func (h *harness) do(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer token")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.srv.ServeHTTP(rec, req)
	return rec
}

func code(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("body %q is not JSON: %v", rec.Body.String(), err)
	}
	return p.Code
}

func TestOperationsAndNoStore(t *testing.T) {
	p := auth.Principal{ID: "a", Type: auth.PrincipalService, Scopes: []string{"helpdesk:customer:read", "helpdesk:customer:write", "helpdesk:ticket:read", "helpdesk:ticket:write"}}
	h := newHarness(t, p)
	cases := []struct {
		method, path, body string
		status             int
		code               string
	}{
		{http.MethodPost, "/v1/customers", `{"name":"Ada","email":"ada@example.com"}`, 201, ""},
		{http.MethodGet, "/v1/customers", "", 200, ""},
		{http.MethodGet, "/v1/customers/" + id, "", 200, ""},
		{http.MethodGet, "/v1/customers/not-a-uuid", "", 400, "invalid_request"},
		{http.MethodPatch, "/v1/customers/" + id, `{"name":"B"}`, 404, "customer_not_found"},
		{http.MethodPost, "/v1/customers:lookup", `{"email":"ada@example.com"}`, 200, ""},
		{http.MethodPost, "/v1/customers", `{not json`, 400, "invalid_request"},
		{http.MethodGet, "/v1/tickets", "", 200, ""},
		{http.MethodGet, "/v1/tickets?customerId=abc", "", 400, "invalid_parameter"},
		{http.MethodPost, "/v1/tickets", `{"subject":"S","customerId":"` + id + `"}`, 201, ""},
		{http.MethodGet, "/v1/tickets/" + id, "", 200, ""},
		{http.MethodPatch, "/v1/tickets/" + id, `{"subject":"T"}`, 404, "ticket_not_found"},
		{http.MethodGet, "/v1/unknown", "", 404, ""},
	}
	for _, tc := range cases {
		rec := h.do(tc.method, tc.path, tc.body)
		if rec.Code != tc.status {
			t.Errorf("%s %s: status = %d, want %d (%s)", tc.method, tc.path, rec.Code, tc.status, rec.Body.String())
			continue
		}
		if tc.code != "" && code(t, rec) != tc.code {
			t.Errorf("%s %s: code = %q, want %q", tc.method, tc.path, code(t, rec), tc.code)
		}
		if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Pragma") != "no-cache" {
			t.Errorf("%s %s: the cache headers are %v", tc.method, tc.path, rec.Header())
		}
	}
	if len(h.denied) != 0 {
		t.Fatalf("a principal with all scopes has denied entries: %v", h.denied)
	}
}

func TestDeniedWritesAndNoStore(t *testing.T) {
	// The principal has the read scopes only.
	p := auth.Principal{ID: "viewer", Type: auth.PrincipalService, Scopes: []string{"helpdesk:customer:read", "helpdesk:ticket:read"}}
	h := newHarness(t, p)
	cases := []struct {
		method, path, body, want string
	}{
		{http.MethodPost, "/v1/customers", `{"name":"A","email":"a@b.example"}`, "helpdesk:customer:create||"},
		{http.MethodPatch, "/v1/customers/" + id, `{"name":"B"}`, "helpdesk:customer:update|customer|" + id},
		{http.MethodPost, "/v1/tickets", `{}`, "helpdesk:ticket:create||"},
		{http.MethodPatch, "/v1/tickets/" + id, `{}`, "helpdesk:ticket:update|ticket|" + id},
	}
	for i, tc := range cases {
		rec := h.do(tc.method, tc.path, tc.body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s: status = %d, want 403", tc.method, tc.path, rec.Code)
		}
		if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Pragma") != "no-cache" {
			t.Errorf("%s %s: the 403 has the headers %v", tc.method, tc.path, rec.Header())
		}
		if len(h.denied) != i+1 || h.denied[i] != tc.want {
			t.Fatalf("denied = %v, want the last to be %q", h.denied, tc.want)
		}
	}
	// The generated code reads the path parameter before the token check, so an
	// ID that is not a UUID gives 400 and no audit entry.
	if rec := h.do(http.MethodPatch, "/v1/customers/NOT-A-UUID", `{"name":"B"}`); rec.Code != http.StatusBadRequest || len(h.denied) != len(cases) {
		t.Fatalf("status = %d, denied = %v", rec.Code, h.denied)
	}
	// A read with a missing scope writes no entry.
	noRead := newHarness(t, auth.Principal{ID: "none", Type: auth.PrincipalService})
	if rec := noRead.do(http.MethodGet, "/v1/customers", ""); rec.Code != http.StatusForbidden || len(noRead.denied) != 0 {
		t.Fatalf("status = %d, denied = %v", rec.Code, noRead.denied)
	}
	if rec := noRead.do(http.MethodPost, "/v1/customers:lookup", `{"email":"a@b.example"}`); rec.Code != http.StatusForbidden || len(noRead.denied) != 0 {
		t.Fatalf("lookup: status = %d, denied = %v", rec.Code, noRead.denied)
	}
	// A bad token gives 401 with the cache headers and no entry.
	bad := httpapi.New(httpapi.Deps{Verifier: &platformmock.Verifier{}, Scopes: mustTable(t)}).Handler()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/customers", nil)
	req.Header.Set("Authorization", "Bearer nope")
	rec := httptest.NewRecorder()
	bad.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Pragma") != "no-cache" {
		t.Fatalf("status = %d, headers = %v", rec.Code, rec.Header())
	}
}

func mustTable(t *testing.T) httpapi.ScopeTable {
	t.Helper()
	table, err := httpapi.NewScopeTable(openapi.Spec)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

// A request that the server cannot read writes an invalid entry on a write
// route, and no entry on a read route.
func TestInvalidRequestAudit(t *testing.T) {
	p := auth.Principal{ID: "a", Type: auth.PrincipalService, Scopes: []string{"helpdesk:customer:read", "helpdesk:customer:write"}}
	h := newHarness(t, p)
	big := `{"name":"` + strings.Repeat("a", httpapi.MaxBodyBytes) + `"}`
	cases := []struct{ method, path, body, want string }{
		{http.MethodPost, "/v1/customers", `{not json`, "helpdesk:customer:create||" + "|invalid_request"},
		{http.MethodPost, "/v1/customers", big, "helpdesk:customer:create||" + "|invalid_request"},
		{http.MethodPatch, "/v1/customers/" + id, `{not json`, "helpdesk:customer:update|customer|" + id + "|invalid_request"},
	}
	for i, tc := range cases {
		if rec := h.do(tc.method, tc.path, tc.body); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s %s: status = %d, want 400", tc.method, tc.path, rec.Code)
		}
		if len(h.invalid) != i+1 || h.invalid[i] != tc.want {
			t.Fatalf("invalid = %v, want the last to be %q", h.invalid, tc.want)
		}
	}
	n := len(h.invalid)
	if rec := h.do(http.MethodGet, "/v1/customers/not-a-uuid", ""); rec.Code != http.StatusBadRequest || len(h.invalid) != n {
		t.Fatalf("read route: status = %d, invalid = %v", rec.Code, h.invalid)
	}
}
