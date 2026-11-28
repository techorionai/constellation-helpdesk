//go:build integration

package services_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

func lookup(t *testing.T, srv *testserver.Server, token, email string) testserver.Response {
	t.Helper()
	return srv.Do(t, http.MethodPost, "/v1/customers:lookup", token, jsonBody(t, map[string]string{"email": email}))
}

// I18: a lookup finds a customer with the email as stored, in upper case, and in
// mixed case. agent-svc and viewer-svc can look up. No event and no audit entry.
func TestI18_LookupFound(t *testing.T) {
	events, audits := readers(t)
	srv := started(t)
	agent := agentToken(t)
	c := mustCreate(t, srv, agent, "Ada", "Ada.Lovelace@Example.com")
	events.WaitEvents(1)
	audits.WaitEvents(1)

	for _, token := range []string{agent, viewerToken(t)} {
		for _, email := range []string{"Ada.Lovelace@Example.com", "ADA.LOVELACE@EXAMPLE.COM", "ada.LOVELACE@example.COM"} {
			resp := lookup(t, srv, token, email)
			var found customer
			resp.JSON(t, &found)
			if resp.Status != http.StatusOK || found.ID != c.ID || found.Email != "Ada.Lovelace@Example.com" {
				t.Fatalf("lookup of %q: status = %d, body = %s", email, resp.Status, resp.Body)
			}
		}
	}
	if got := events.Settle(settle); len(got) != 1 {
		t.Fatalf("events = %d, want 1 (the create)", len(got))
	}
	if got := audits.Events(); len(got) != 1 {
		t.Fatalf("audit entries = %d, want 1 (the create)", len(got))
	}
}

// I19: a lookup of an email that no customer has, and of an email that differs
// from a stored email by one character.
func TestI19_LookupNotFound(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	agent := agentToken(t)
	mustCreate(t, srv, agent, "Ada", "ada@example.com")
	audits.WaitEvents(1)

	for _, email := range []string{"nobody@example.com", "adb@example.com", "ada@example.co"} {
		resp := lookup(t, srv, agent, email)
		if resp.Status != http.StatusNotFound || problemOf(t, resp).Code != "customer_not_found" {
			t.Errorf("lookup of %q: status = %d, body = %s", email, resp.Status, resp.Body)
		}
		if strings.Contains(string(resp.Body), email) {
			t.Errorf("the problem body has the value %q", email)
		}
	}
	if got := audits.Settle(settle); len(got) != 1 {
		t.Fatalf("audit entries = %d, want 1 (the create)", len(got))
	}
}

// I20: a lookup with a bad body or a bad email gives 400 invalid_request. No
// problem body has the value, and no audit entry is written.
func TestI20_LookupBadInput(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	agent := agentToken(t)

	bodies := map[string]string{
		"no email":          `{}`,
		"empty email":       `{"email":""}`,
		"email of 255":      `{"email":"` + strings.Repeat("a", 255) + `"}`,
		"not an address":    `{"email":"not-an-address"}`,
		"a display name":    `{"email":"\"A\" <a@b.example>"}`,
		"a leading space":   `{"email":" ada@example.com"}`,
		"a body not JSON":   `{"email":`,
		"a number as email": `{"email":5}`,
	}
	for name, body := range bodies {
		resp := srv.Do(t, http.MethodPost, "/v1/customers:lookup", agent, []byte(body))
		if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "invalid_request" {
			t.Errorf("%s: status = %d, body = %s", name, resp.Status, resp.Body)
		}
		for _, value := range []string{"not-an-address", "a@b.example", "ada@example.com"} {
			if strings.Contains(string(resp.Body), value) {
				t.Errorf("%s: the problem body has the value %q", name, value)
			}
		}
	}
	if got := audits.Settle(settle); len(got) != 0 {
		t.Fatalf("audit entries = %d, want 0", len(got))
	}
}

// I21: a lookup needs the scope helpdesk:customer:read and the audience helpdesk.
// A refused lookup writes no audit entry.
func TestI21_LookupPermission(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)

	// A client with no role cannot get a token with the scope. A token of
	// agent-svc with the ticket scope only has no customer scope.
	narrow := scopedToken(t, ticketRead)
	resp := lookup(t, srv, narrow, "ada@example.com")
	p := problemOf(t, resp)
	if resp.Status != http.StatusForbidden || len(p.MissingScopes) != 1 || p.MissingScopes[0] != customerRead {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	other := env.Token(t, "helpdesk", "identity", "identity:manifest:publish")
	if resp := lookup(t, srv, other, "ada@example.com"); resp.Status != http.StatusUnauthorized {
		t.Fatalf("a token with the audience identity: status = %d", resp.Status)
	}
	if got := audits.Settle(settle); len(got) != 0 {
		t.Fatalf("audit entries = %d, want 0", len(got))
	}
}
