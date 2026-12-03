//go:build integration

package services_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"

	"github.com/techorionai/constellation-helpdesk/api/openapi"
	"github.com/techorionai/constellation-helpdesk/internal/config"
	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// Audit action and event types of the replies.
const (
	actionTicketReply = "helpdesk:ticket:reply"
	eventReplyCreated = "helpdesk.reply.created"
)

// message is the TicketMessage model of the contract.
type message struct {
	ID             string    `json:"id"`
	TicketID       string    `json:"ticketId"`
	Kind           string    `json:"kind"`
	CustomerID     *string   `json:"customerId"`
	SenderVerified *bool     `json:"senderVerified"`
	AuthorID       *string   `json:"authorId"`
	AuthorType     *string   `json:"authorType"`
	ActID          *string   `json:"actId"`
	Text           string    `json:"text"`
	TextTruncated  bool      `json:"textTruncated"`
	Attachments    []any     `json:"attachments"`
	DeliveryStatus *string   `json:"deliveryStatus"`
	FailureCode    *string   `json:"failureCode"`
	CreatedAt      time.Time `json:"createdAt"`
}

type messagePage struct {
	Items         []message `json:"items"`
	NextPageToken string    `json:"nextPageToken"`
}

// offline is a service that cannot reach the email service: each send fails
// with a connection error and the reply stays pending. The worker checks the
// table once a minute, or when a reply wakes it.
var offline = testserver.WithConfigure(func(c *config.Config) {
	c.Email.URL = "http://127.0.0.1:1"
	c.Replies.PollInterval = time.Minute
})

// postReply sends a reply with an optional Idempotency-Key.
func postReply(t *testing.T, srv *testserver.Server, token, ticketID, text, key string) testserver.Response {
	t.Helper()
	return postReplyBody(t, srv, token, ticketID, jsonBody(t, map[string]string{"text": text}), key)
}

func postReplyBody(t *testing.T, srv *testserver.Server, token, ticketID string, body []byte, key string) testserver.Response {
	t.Helper()
	var headers map[string]string
	if key != "" {
		headers = map[string]string{"Idempotency-Key": key}
	}
	return srv.DoHeaders(t, http.MethodPost, "/v1/tickets/"+ticketID+"/replies", token, body, headers)
}

// mustReply sends a reply and expects 202.
func mustReply(t *testing.T, srv *testserver.Server, token, ticketID, text, key string) message {
	t.Helper()
	resp := postReply(t, srv, token, ticketID, text, key)
	if resp.Status != http.StatusAccepted {
		t.Fatalf("reply: status = %d, body = %s", resp.Status, resp.Body)
	}
	var m message
	resp.JSON(t, &m)
	return m
}

func listMessages(t *testing.T, srv *testserver.Server, token, ticketID, query string) testserver.Response {
	t.Helper()
	return srv.Do(t, http.MethodGet, "/v1/tickets/"+ticketID+"/messages"+query, token, nil)
}

// replyFixture is a customer and a ticket with a subject that is unique in the
// shared mail box of the test environment.
type replyFixture struct {
	srv      *testserver.Server
	token    string
	customer customer
	ticket   ticket
	subject  string
	email    string
}

var fixtureSeq atomic.Int64

// newFixture starts a service, and makes a customer and a ticket.
func newFixture(t *testing.T, opts ...testserver.Option) replyFixture {
	t.Helper()
	srv := started(t, opts...)
	return fixtureOn(t, srv)
}

func fixtureOn(t *testing.T, srv *testserver.Server) replyFixture {
	t.Helper()
	n := fixtureSeq.Add(1)
	token := agentToken(t)
	id := uuid.NewString()[:8]
	email := fmt.Sprintf("customer-%d-%s@customer.test", n, id)
	c := mustCreate(t, srv, token, "Customer", email)
	subject := fmt.Sprintf("Printer %d %s", n, id)
	tk := mustTicket(t, srv, token, c.ID, subject, nil)
	return replyFixture{srv: srv, token: token, customer: c, ticket: tk, subject: subject, email: email}
}

// mailSubject is the subject of the email of a reply to the ticket.
func (f replyFixture) mailSubject() string {
	return fmt.Sprintf("Re: %s [#%d]", f.subject, f.ticket.Number)
}

// insertCustomerMessage writes a customer message of the inbound path (idea
// 033 writes them) into the database.
func insertCustomerMessage(t *testing.T, srv *testserver.Server, f replyFixture, header, text string, at time.Time) string {
	t.Helper()
	id := uuid.NewString()
	var h *string
	if header != "" {
		h = &header
	}
	_, err := srv.Pool(t).Exec(context.Background(), `
		INSERT INTO ticket_messages (id, ticket_id, kind, customer_id, body, sender_verified, message_id_header, created_at, updated_at)
		VALUES ($1, $2, 'customer_email', $3, $4, true, $5, $6, $6)`,
		id, f.ticket.ID, f.customer.ID, text, h, at.UTC())
	if err != nil {
		t.Fatalf("insert the customer message: %v", err)
	}
	return id
}

// replyRow is the delivery state of a reply in the database.
type replyRow struct {
	Status      string
	FailureCode *string
	Header      *string
	EmailID     *string
	Attempts    int
}

func readRow(t *testing.T, srv *testserver.Server, id string) replyRow {
	t.Helper()
	var r replyRow
	err := srv.Pool(t).QueryRow(context.Background(), `
		SELECT delivery_status, failure_code, message_id_header, email_message_id::text, attempts
		FROM ticket_messages WHERE id = $1`, id).Scan(&r.Status, &r.FailureCode, &r.Header, &r.EmailID, &r.Attempts)
	if err != nil {
		t.Fatalf("read the reply row: %v", err)
	}
	return r
}

// waitRow waits until the condition is true for the row of the reply.
func waitRow(t *testing.T, srv *testserver.Server, id string, limit time.Duration, cond func(replyRow) bool) replyRow {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		r := readRow(t, srv, id)
		if cond(r) {
			return r
		}
		if time.Now().After(deadline) {
			t.Fatalf("the reply row after %s = %+v", limit, r)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func isStatus(s string) func(replyRow) bool { return func(r replyRow) bool { return r.Status == s } }

// stripAngle removes the angle brackets of a Message-ID value.
func stripAngle(s string) string {
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(s), "<"), ">")
}

// specSchema compiles a schema of the components of the embedded OpenAPI file.
func specSchema(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	var doc any
	if err := yaml.Unmarshal(openapi.Spec, &doc); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource("mem:///spec.json", parsed); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile("mem:///spec.json#/components/schemas/" + name)
	if err != nil {
		t.Fatalf("compile the schema %s: %v", name, err)
	}
	return s
}

// assertSchema checks that a response body is valid against a schema of the
// contract.
func assertSchema(t *testing.T, name string, body []byte) {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("the body is not JSON: %v: %s", err, body)
	}
	if err := specSchema(t, name).Validate(doc); err != nil {
		t.Fatalf("the body is not valid against %s: %v\n%s", name, err, body)
	}
}

// replyAuditCount counts the audit entries of replies on one ticket. The stream
// is shared with other tests, so a test counts the entries of its own ticket.
func replyAuditCount(t *testing.T, r *testserver.StreamReader, ticketID string) int {
	t.Helper()
	n := 0
	for _, e := range testserver.Audit(t, r.Events()) {
		if e.Entry.Action == actionTicketReply && e.Entry.Target != nil && e.Entry.Target.ID == ticketID {
			n++
		}
	}
	return n
}

// replyEventCount counts the events of the type helpdesk.reply.created of one
// ticket.
func replyEventCount(r *testserver.StreamReader, ticketID string) int {
	n := 0
	for _, ev := range r.Events() {
		if ev.Type == eventReplyCreated && ev.Subject == "tickets/"+ticketID {
			n++
		}
	}
	return n
}

// replyAudits waits until the reader has at least n audit entries of replies on
// the ticket, and returns them.
func replyAudits(t *testing.T, r *testserver.StreamReader, ticketID string, n int) []testserver.AuditEntry {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		var out []testserver.AuditEntry
		for _, e := range testserver.Audit(t, r.Events()) {
			if e.Entry.Action == actionTicketReply && e.Entry.Target != nil && e.Entry.Target.ID == ticketID {
				out = append(out, e)
			}
		}
		if len(out) >= n {
			return out
		}
		if time.Now().After(deadline) {
			t.Fatalf("the audit stream has %d reply entries of the ticket after 30 seconds, want %d", len(out), n)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
