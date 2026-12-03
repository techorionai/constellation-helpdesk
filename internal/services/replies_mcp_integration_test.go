//go:build integration

package services_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// I15: reply_to_ticket with the reply scope and list_ticket_messages give the
// same result as REST. The audit entry has the channel mcp.
func TestReplies_I15_MCP(t *testing.T) {
	events, audits := readers(t)
	f := newFixture(t, offline)
	insertCustomerMessage(t, f.srv, f, "<c1@customer.test>", "Customer text", time.Now().Add(-time.Minute))
	s := mcpConnect(t, f.srv, f.token)

	list, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var listDesc string
	for _, tool := range list.Tools {
		if tool.Name == "list_ticket_messages" {
			listDesc = tool.Description
		}
	}
	if !strings.Contains(listDesc, "untrusted input") {
		t.Fatalf("the description of list_ticket_messages = %q", listDesc)
	}

	before := counterValue(t, "constellation.helpdesk.replies.created", attribute.String("channel", "mcp"), attribute.String("author_type", "service"))
	var reply message
	mcpOK(t, mcpCall(t, s, "reply_to_ticket", map[string]any{"ticketId": f.ticket.ID, "text": replySecret, "idempotencyKey": "mcp-key-1"}), &reply)
	if reply.Kind != "agent_reply" || reply.TicketID != f.ticket.ID || reply.Text != replySecret || *reply.DeliveryStatus != "pending" ||
		reply.AuthorID == nil || *reply.AuthorID != "agent-svc" {
		t.Fatalf("reply = %+v", reply)
	}
	var again message
	mcpOK(t, mcpCall(t, s, "reply_to_ticket", map[string]any{"ticketId": f.ticket.ID, "text": replySecret, "idempotencyKey": "mcp-key-1"}), &again)
	if again.ID != reply.ID {
		t.Fatalf("the repeat gave the reply %s, want %s", again.ID, reply.ID)
	}
	if got := counterValue(t, "constellation.helpdesk.replies.created", attribute.String("channel", "mcp"), attribute.String("author_type", "service")) - before; got != 1 {
		t.Fatalf("mcp replies counted = %d, want 1", got)
	}

	var viaTool messagePage
	mcpOK(t, mcpCall(t, s, "list_ticket_messages", map[string]any{"ticketId": f.ticket.ID}), &viaTool)
	var viaREST messagePage
	listMessages(t, f.srv, f.token, f.ticket.ID, "").JSON(t, &viaREST)
	if len(viaTool.Items) != 2 || len(viaREST.Items) != 2 {
		t.Fatalf("tool items = %d, REST items = %d", len(viaTool.Items), len(viaREST.Items))
	}
	for i := range viaTool.Items {
		a, b := viaTool.Items[i], viaREST.Items[i]
		if a.ID != b.ID || a.Kind != b.Kind || a.Text != b.Text || a.CreatedAt != b.CreatedAt ||
			(a.SenderVerified == nil) != (b.SenderVerified == nil) {
			t.Fatalf("item %d: tool = %+v, REST = %+v", i, a, b)
		}
	}
	if viaTool.Items[0].SenderVerified == nil || !*viaTool.Items[0].SenderVerified {
		t.Fatalf("the customer message = %+v", viaTool.Items[0])
	}

	entries := replyAudits(t, audits, f.ticket.ID, 1)
	e := entries[0].Entry
	if e.Result != "success" || e.Details["channel"] != "mcp" || e.Details["messageId"] != reply.ID || e.Target == nil || e.Target.ID != f.ticket.ID {
		t.Fatalf("audit entry = %+v", e)
	}
	eventsOfType(t, events, eventReplyCreated, 1)

	// An error of the command is a tool error with its code.
	if fail := mcpFail(t, mcpCall(t, s, "reply_to_ticket", map[string]any{"ticketId": unknownID, "text": "x"})); fail.Code != "ticket_not_found" {
		t.Fatalf("error = %+v", fail)
	}
	if fail := mcpFail(t, mcpCall(t, s, "reply_to_ticket", map[string]any{"ticketId": f.ticket.ID, "text": "Other", "idempotencyKey": "mcp-key-1"})); fail.Code != "idempotency_key_reused" {
		t.Fatalf("error = %+v", fail)
	}
	if fail := mcpFail(t, mcpCall(t, s, "list_ticket_messages", map[string]any{"ticketId": unknownID})); fail.Code != "ticket_not_found" {
		t.Fatalf("error = %+v", fail)
	}
}

// I26: reply_to_ticket with a token that has no reply scope gives 403 and one
// denied entry with the channel mcp and the target of ticketId.
func TestReplies_I26_MCPDenied(t *testing.T) {
	_, audits := readers(t)
	f := newFixture(t, offline)
	resp := mcpRaw(t, f.srv, scopedToken(t, ticketRead, ticketWrite), "reply_to_ticket", map[string]any{"ticketId": f.ticket.ID, "text": "x"})
	if resp.Status != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	entries := replyAudits(t, audits, f.ticket.ID, 1)
	e := entries[0].Entry
	if e.Result != "denied" || e.Details["channel"] != "mcp" || e.Target == nil || e.Target.Type != "ticket" || e.Target.ID != f.ticket.ID {
		t.Fatalf("audit entry = %+v", e)
	}
	// The stream is shared with other tests, so the check counts the entries of
	// this ticket only.
	time.Sleep(settle)
	n := 0
	for _, entry := range testserver.Audit(t, audits.Events()) {
		if entry.Entry.Action == actionTicketReply && entry.Entry.Target != nil && entry.Entry.Target.ID == f.ticket.ID {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("audit entries of the ticket = %d, want 1", n)
	}
	// A viewer lists the messages with the tool.
	s := mcpConnect(t, f.srv, viewerToken(t))
	var page messagePage
	mcpOK(t, mcpCall(t, s, "list_ticket_messages", map[string]any{"ticketId": f.ticket.ID}), &page)
	if page.Items == nil {
		t.Fatal("the page has no items array")
	}
}
