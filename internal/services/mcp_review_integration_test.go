//go:build integration

package services_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// withoutChannel returns the details of an entry with no channel.
func withoutChannel(e testserver.AuditEntry) map[string]any {
	d := map[string]any{}
	for k, v := range e.Entry.Details {
		if k != "channel" {
			d[k] = v
		}
	}
	return d
}

// pickByChannel returns the entry with no channel (REST) and the entry with the
// channel mcp from a list of two entries.
func pickByChannel(t *testing.T, entries []testserver.AuditEntry) (rest, mcp testserver.AuditEntry) {
	t.Helper()
	var haveRest, haveMCP bool
	for _, e := range entries {
		switch e.Entry.Details["channel"] {
		case nil:
			rest, haveRest = e, true
		case "mcp":
			mcp, haveMCP = e, true
		}
	}
	if !haveRest || !haveMCP {
		t.Fatalf("want one REST entry and one MCP entry, got %+v", entries)
	}
	return rest, mcp
}

// sameEntry checks that a REST entry and an MCP entry are equal, except for
// details.channel, the request ID, and the target ID if sameTarget is false.
func sameEntry(t *testing.T, rest, mcp testserver.AuditEntry, sameTarget bool) {
	t.Helper()
	if rest.Actor != mcp.Actor || rest.ActorType != mcp.ActorType || rest.Entry.Action != mcp.Entry.Action ||
		rest.Entry.Result != mcp.Entry.Result || rest.Entry.Summary != mcp.Entry.Summary {
		t.Fatalf("entries differ: REST %+v, MCP %+v", rest.Entry, mcp.Entry)
	}
	if (rest.Entry.Target == nil) != (mcp.Entry.Target == nil) {
		t.Fatalf("targets differ: REST %+v, MCP %+v", rest.Entry.Target, mcp.Entry.Target)
	}
	if rest.Entry.Target != nil {
		if rest.Entry.Target.Type != mcp.Entry.Target.Type || (sameTarget && rest.Entry.Target.ID != mcp.Entry.Target.ID) {
			t.Fatalf("targets differ: REST %+v, MCP %+v", rest.Entry.Target, mcp.Entry.Target)
		}
	}
	if !reflect.DeepEqual(withoutChannel(rest), withoutChannel(mcp)) {
		t.Fatalf("details differ: REST %v, MCP %v", rest.Entry.Details, mcp.Entry.Details)
	}
}

// U6, with real calls: the audit entry of a create, of an invalid update with an
// unknown ID, and of a denied update is equal for a REST call and an MCP call,
// except for details.channel.
func TestMCP_U6_ChannelParityWithRealCalls(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	agent := agentToken(t)
	viewer := viewerToken(t)
	s := mcpConnect(t, srv, agent)

	// A create.
	mustCreate(t, srv, agent, "Rest Ada", "rest.ada@example.com")
	mcpOK(t, mcpCall(t, s, "create_customer", map[string]any{"name": "Mcp Ada", "email": "mcp.ada@example.com"}), new(customer))
	rest, mcp := pickByChannel(t, auditsOf(t, audits, actionCreate, 2))
	if rest.Entry.Result != "success" {
		t.Fatalf("entry = %+v", rest.Entry)
	}
	sameEntry(t, rest, mcp, false)

	// An invalid update with an unknown ID.
	resp := patchCustomer(t, srv, agent, unknownID, map[string]any{"name": "Grace"})
	if resp.Status != http.StatusNotFound {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	mcpFail(t, mcpCall(t, s, "update_customer", map[string]any{"customerId": unknownID, "name": "Grace"}))
	rest, mcp = pickByChannel(t, auditsOf(t, audits, actionUpdate, 2))
	if rest.Entry.Result != "invalid" {
		t.Fatalf("entry = %+v", rest.Entry)
	}
	sameEntry(t, rest, mcp, true)

	// A denied update.
	resp = patchCustomer(t, srv, viewer, unknownID, map[string]any{"name": "Grace"})
	if resp.Status != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	if r := mcpRaw(t, srv, viewer, "update_customer", map[string]any{"customerId": unknownID, "name": "Grace"}); r.Status != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", r.Status, r.Body)
	}
	all := auditsOf(t, audits, actionUpdate, 4)
	var denied []testserver.AuditEntry
	for _, e := range all {
		if e.Entry.Result == "denied" {
			denied = append(denied, e)
		}
	}
	rest, mcp = pickByChannel(t, denied)
	sameEntry(t, rest, mcp, true)
}

// R14: a key that differs from a property only by Unicode case folding gives
// invalid_arguments and one invalid audit entry. The value does not reach the
// store, and the service answers no internal error.
func TestMCP_R14_FoldedKeys(t *testing.T) {
	logger, capture := testserver.NewLogCapture()
	_, audits := readers(t)
	srv := started(t, testserver.WithLogger(logger))
	agent := agentToken(t)
	c := mustCreate(t, srv, agent, "Ada", "ada@example.com")
	tk := mustTicket(t, srv, agent, c.ID, "Printer", nil)
	s := mcpConnect(t, srv, agent)

	cases := []map[string]any{
		{"ticketId": tk.ID, "ticKetId": "not-a-uuid LEAK-VALUE", "subject": "x"},
		{"ticketId": tk.ID, "ſtatus": "done"},
		{"ticketId": tk.ID, "Status": "closed"},
	}
	for i, args := range cases {
		e := mcpFail(t, mcpCall(t, s, "update_ticket", args))
		if e.Code != "invalid_arguments" {
			t.Fatalf("case %d: error = %+v", i, e)
		}
		got := auditsOf(t, audits, actionTicketUpdate, i+1)
		last := got[len(got)-1]
		if last.Entry.Result != "invalid" || last.Entry.Details["channel"] != "mcp" || last.Entry.Target == nil || last.Entry.Target.ID != tk.ID {
			t.Fatalf("case %d: entry = %+v", i, last.Entry)
		}
	}
	var got ticket
	srv.Do(t, http.MethodGet, "/v1/tickets/"+tk.ID, agent, nil).JSON(t, &got)
	if got.Status != "open" || got.Subject != "Printer" {
		t.Fatalf("the ticket changed: %+v", got)
	}
	if text := capture.Text(); strings.Contains(text, "LEAK-VALUE") {
		t.Fatalf("the log has the value of the caller")
	}
}

