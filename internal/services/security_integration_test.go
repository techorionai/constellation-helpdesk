//go:build integration

package services_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// I7: a token with too few scopes, a token for another audience, and an API
// token that identity does not know.
func TestI7_AccessControl(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	viewer := viewerToken(t)

	// viewer-svc has no write scope: 403 with the missing scope and one denied
	// entry.
	resp := createCustomer(t, srv, viewer, "Ada", "ada@example.com")
	p := problemOf(t, resp)
	if resp.Status != http.StatusForbidden || len(p.MissingScopes) != 1 || p.MissingScopes[0] != customerWrite {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	entries := testserver.Audit(t, audits.WaitEvents(1))
	e := entries[0]
	if e.Actor != "viewer-svc" || e.Entry.Action != actionCreate || e.Entry.Result != "denied" || e.Entry.Target != nil {
		t.Fatalf("audit entry = %+v", e)
	}
	if n := count(t, srv, `SELECT count(*) FROM customers`); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}

	// A token of agent-svc that has the ticket scope only reads no customer: 403
	// and no audit entry, because a read is not a change.
	narrow := scopedToken(t, ticketRead)
	resp = srv.Do(t, http.MethodGet, "/v1/customers", narrow, nil)
	if resp.Status != http.StatusForbidden || len(problemOf(t, resp).MissingScopes) != 1 {
		t.Fatalf("read with a narrow token: status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = srv.Do(t, http.MethodPost, "/v1/customers:lookup", narrow, jsonBody(t, map[string]string{"email": "a@example.com"}))
	if resp.Status != http.StatusForbidden {
		t.Fatalf("lookup with a narrow token: status = %d", resp.Status)
	}
	// A client with no role gets no token with a scope of the helpdesk.
	if _, err := env.Source(t, "noroles-svc").Token(context.Background(), "helpdesk", customerRead); err == nil {
		t.Fatal("a client with no role must not get a token with a helpdesk scope")
	}

	// A token for another audience: 401.
	other := env.Token(t, "helpdesk", "identity", "identity:manifest:publish")
	resp = srv.Do(t, http.MethodGet, "/v1/customers", other, nil)
	if resp.Status != http.StatusUnauthorized {
		t.Fatalf("a token with the audience identity: status = %d, body = %s", resp.Status, resp.Body)
	}
	// An API token that identity does not know goes to the live introspection
	// endpoint and gives 401.
	resp = srv.Do(t, http.MethodGet, "/v1/customers", randomAPIToken(), nil)
	if resp.Status != http.StatusUnauthorized {
		t.Fatalf("a random API token: status = %d, body = %s", resp.Status, resp.Body)
	}
	if resp = srv.Do(t, http.MethodGet, "/v1/customers", "", nil); resp.Status != http.StatusUnauthorized {
		t.Fatalf("no token: status = %d", resp.Status)
	}
	if resp = srv.Do(t, http.MethodGet, "/v1/customers", "not.a.jwt", nil); resp.Status != http.StatusUnauthorized {
		t.Fatalf("a bad token: status = %d", resp.Status)
	}
	// Only the first request wrote an entry.
	if got := audits.Settle(settle); len(got) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(got))
	}
}

// I8: the ticket operations answer 501 after the token and scope checks. A
// viewer that writes gets 403 and a denied entry.
func TestI8_TicketOperationsNotImplemented(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	agent := agentToken(t)
	const id = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/tickets", ""},
		{http.MethodPost, "/v1/tickets", `{"customerId":"` + id + `","subject":"S","description":"D"}`},
		{http.MethodGet, "/v1/tickets/" + id, ""},
		{http.MethodPatch, "/v1/tickets/" + id, `{"subject":"S2"}`},
	} {
		var body []byte
		if tc.body != "" {
			body = []byte(tc.body)
		}
		resp := srv.Do(t, tc.method, tc.path, agent, body)
		if resp.Status != http.StatusNotImplemented || problemOf(t, resp).Code != "not_implemented" {
			t.Errorf("%s %s: status = %d, body = %s", tc.method, tc.path, resp.Status, resp.Body)
		}
		assertNoStore(t, tc.method+" "+tc.path, resp)
	}

	viewer := viewerToken(t)
	resp := srv.Do(t, http.MethodPost, "/v1/tickets", viewer, []byte(`{"customerId":"`+id+`","subject":"S","description":"D"}`))
	if resp.Status != http.StatusForbidden || len(problemOf(t, resp).MissingScopes) != 1 {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = srv.Do(t, http.MethodPatch, "/v1/tickets/"+id, viewer, []byte(`{"subject":"S2"}`))
	if resp.Status != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = srv.Do(t, http.MethodGet, "/v1/tickets", viewer, nil)
	if resp.Status != http.StatusNotImplemented {
		t.Fatalf("a viewer reads the tickets: status = %d", resp.Status)
	}
	entries := testserver.Audit(t, audits.WaitEvents(2))
	if got := joined(onlyActions(entries)); got != "helpdesk:ticket:create=denied,helpdesk:ticket:update=denied" {
		t.Fatalf("audit = %s", got)
	}
	if entries[0].Entry.Target != nil || entries[1].Entry.Target == nil ||
		entries[1].Entry.Target.Type != "ticket" || entries[1].Entry.Target.ID != id {
		t.Fatalf("targets = %+v and %+v", entries[0].Entry.Target, entries[1].Entry.Target)
	}
	if got := audits.Settle(settle); len(got) != 2 {
		t.Fatalf("audit entries = %d, want 2", len(got))
	}
}

// I12: the logs of the requests of I2 to I7 have no email, no phone, no name,
// and no token.
func TestI12_LogsHaveNoPersonalData(t *testing.T) {
	logger, capture := testserver.NewLogCapture()
	srv := started(t, testserver.WithLogger(logger))
	agent := agentToken(t)
	viewer := viewerToken(t)
	narrow := scopedToken(t, ticketRead)
	random := randomAPIToken()
	other := env.Token(t, "helpdesk", "identity", "identity:manifest:publish")

	secrets := []string{
		"Zelda Fitzgerald", "zelda.secret@example.com", "ZELDA.SECRET@EXAMPLE.COM", "+1-555-0100-ZZ",
		"Zora Other", "zora.other@example.com", "+1-555-0199-QQ", "bad-address-VALUE",
		"bad-lookup-VALUE", "Zed Lookup", "zed.lookup@example.com",
		agent, viewer, narrow, random, other,
	}
	c := mustCreate(t, srv, agent, "Zelda Fitzgerald", "zelda.secret@example.com")
	if resp := patchCustomer(t, srv, agent, c.ID, map[string]any{"phone": "+1-555-0100-ZZ"}); resp.Status != http.StatusOK {
		t.Fatalf("update: %d", resp.Status)
	}
	srv.Do(t, http.MethodPost, "/v1/customers", agent,
		jsonBody(t, map[string]string{"name": "Zora Other", "email": "ZELDA.SECRET@EXAMPLE.COM", "phone": "+1-555-0199-QQ"}))
	srv.Do(t, http.MethodPost, "/v1/customers", agent, jsonBody(t, map[string]string{"name": "Zora Other", "email": "bad-address-VALUE"}))
	srv.Do(t, http.MethodPost, "/v1/customers:lookup", agent, jsonBody(t, map[string]string{"email": "zelda.secret@example.com"}))
	srv.Do(t, http.MethodPost, "/v1/customers:lookup", agent, jsonBody(t, map[string]string{"email": "zora.other@example.com"}))
	srv.Do(t, http.MethodPost, "/v1/customers:lookup", agent, jsonBody(t, map[string]string{"email": "bad-lookup-VALUE"}))
	srv.Do(t, http.MethodPost, "/v1/customers:lookup", agent, jsonBody(t, map[string]string{"email": `"Zed Lookup" <zed.lookup@example.com>`}))
	srv.Do(t, http.MethodPost, "/v1/customers:lookup", narrow, jsonBody(t, map[string]string{"email": "zelda.secret@example.com"}))
	srv.Do(t, http.MethodGet, "/v1/customers", agent, nil)
	srv.Do(t, http.MethodGet, "/v1/customers/"+c.ID, agent, nil)
	srv.Do(t, http.MethodPost, "/v1/customers", viewer, jsonBody(t, map[string]string{"name": "Zora Other", "email": "zora.other@example.com"}))
	srv.Do(t, http.MethodGet, "/v1/customers", narrow, nil)
	srv.Do(t, http.MethodGet, "/v1/customers", random, nil)
	srv.Do(t, http.MethodGet, "/v1/customers", other, nil)

	text := capture.Text()
	if !strings.Contains(text, "executor") {
		t.Fatalf("the log capture has no record of the requests: %.500s", text)
	}
	for _, s := range secrets {
		if strings.Contains(text, s) {
			t.Errorf("the log has the secret %.12q", s)
		}
	}
}

// I13: 61 refused creates of viewer-svc in one minute write 60 denied entries.
// All 61 requests get 403.
func TestI13_RefusedLimit(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	viewer := viewerToken(t)
	for i := range 61 {
		resp := createCustomer(t, srv, viewer, "Ada", "ada@example.com")
		if resp.Status != http.StatusForbidden {
			t.Fatalf("request %d: status = %d, want 403", i+1, resp.Status)
		}
	}
	entries := testserver.Audit(t, audits.WaitEvents(60))
	if len(entries) != 60 {
		t.Fatalf("audit entries = %d, want 60", len(entries))
	}
	for _, e := range entries {
		if e.Entry.Result != "denied" || e.Entry.Action != actionCreate {
			t.Fatalf("entry = %+v", e.Entry)
		}
	}
	if got := audits.Settle(settle); len(got) != 60 {
		t.Fatalf("audit entries = %d after the settle time, want 60", len(got))
	}
	// Another principal has its own limit.
	if resp := srv.Do(t, http.MethodPost, "/v1/customers", scopedToken(t, ticketRead), jsonBody(t, map[string]string{"name": "A", "email": "a@example.com"})); resp.Status != http.StatusForbidden {
		t.Fatalf("status = %d", resp.Status)
	}
	if got := audits.WaitEvents(61); len(got) != 61 {
		t.Fatalf("a second principal has its own limit: entries = %d", len(got))
	}
}

// I17: each response has the no-store headers: 200, 201, 401, 403, 404, 501,
// and 503.
func TestI17_NoStoreHeaders(t *testing.T) {
	db := env.NewDB(t)
	proxy, proxied := env.NewProxy(t, db)
	srv := started(t, testserver.WithDB(proxied))
	agent := agentToken(t)
	viewer := viewerToken(t)
	const unknown = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"

	resp := createCustomer(t, srv, agent, "Ada", "ada@example.com")
	assertNoStore(t, "201", resp)
	var c customer
	resp.JSON(t, &c)
	for label, r := range map[string]testserver.Response{
		"200":                   srv.Do(t, http.MethodGet, "/v1/customers/"+c.ID, agent, nil),
		"200 list":              srv.Do(t, http.MethodGet, "/v1/customers", agent, nil),
		"200 update":            patchCustomer(t, srv, agent, c.ID, map[string]any{"phone": "1"}),
		"200 lookup":            srv.Do(t, http.MethodPost, "/v1/customers:lookup", agent, jsonBody(t, map[string]string{"email": "ada@example.com"})),
		"400 lookup":            srv.Do(t, http.MethodPost, "/v1/customers:lookup", agent, jsonBody(t, map[string]string{"email": "not-an-address"})),
		"404 lookup":            srv.Do(t, http.MethodPost, "/v1/customers:lookup", agent, jsonBody(t, map[string]string{"email": "nobody@example.com"})),
		"401 no token":          srv.Do(t, http.MethodGet, "/v1/customers", "", nil),
		"401 random API token":  srv.Do(t, http.MethodGet, "/v1/customers", randomAPIToken(), nil),
		"403":                   createCustomer(t, srv, viewer, "A", "a@example.com"),
		"404":                   srv.Do(t, http.MethodGet, "/v1/customers/"+unknown, agent, nil),
		"409":                   createCustomer(t, srv, agent, "Other", "ADA@example.com"),
		"422":                   createCustomer(t, srv, agent, "", "ada2@example.com"),
		"400":                   patchCustomer(t, srv, agent, c.ID, map[string]any{}),
		"501":                   srv.Do(t, http.MethodGet, "/v1/tickets", agent, nil),
		"404 unknown route":     srv.Do(t, http.MethodGet, "/v1/nothing", agent, nil),
		"405 method not served": srv.Do(t, http.MethodDelete, "/v1/customers", agent, nil),
	} {
		assertNoStore(t, label, r)
	}

	// The status of each response, for the 7 statuses of the plan.
	wants := map[string]int{
		"200": 200, "201": 201, "401": 401, "403": 403, "404": 404, "501": 501,
	}
	got := map[string]int{
		"200": srv.Do(t, http.MethodGet, "/v1/customers", agent, nil).Status,
		"201": resp.Status,
		"401": srv.Do(t, http.MethodGet, "/v1/customers", "", nil).Status,
		"403": createCustomer(t, srv, viewer, "A", "a@example.com").Status,
		"404": srv.Do(t, http.MethodGet, "/v1/customers/"+unknown, agent, nil).Status,
		"501": srv.Do(t, http.MethodGet, "/v1/tickets", agent, nil).Status,
	}
	for k, w := range wants {
		if got[k] != w {
			t.Errorf("status %s: got %d", k, got[k])
		}
	}

	// 503: the database is not available.
	proxy.Stop()
	r503 := srv.Do(t, http.MethodGet, "/v1/customers", agent, nil)
	if r503.Status != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503, body = %s", r503.Status, r503.Body)
	}
	assertNoStore(t, "503", r503)
	if r503.Header.Get("Retry-After") == "" {
		t.Error("the 503 response has no Retry-After header")
	}
}
