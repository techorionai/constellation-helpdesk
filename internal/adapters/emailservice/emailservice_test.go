package emailservice_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/clients/email"

	"github.com/techorionai/constellation-helpdesk/internal/adapters/emailservice"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/mailer"
)

const messageID = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e30"

type tokens struct {
	err error
}

func (t tokens) Token(context.Context, string, ...string) (string, error) {
	if t.err != nil {
		return "", t.err
	}
	return "test-token", nil
}

type captured struct {
	mu      sync.Mutex
	method  string
	path    string
	key     string
	auth    string
	body    map[string]any
	status  int
	reply   string
	headers map[string]string
}

func (c *captured) handler(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.method, c.path, c.key, c.auth = r.Method, r.URL.Path, r.Header.Get("Idempotency-Key"), r.Header.Get("Authorization")
	raw, _ := io.ReadAll(r.Body)
	c.body = nil
	_ = json.Unmarshal(raw, &c.body)
	for k, v := range c.headers {
		w.Header().Set(k, v)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(c.status)
	_, _ = w.Write([]byte(c.reply))
}

func newAdapter(t *testing.T, c *captured, ts auth.TokenSource) *emailservice.Adapter {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(c.handler))
	t.Cleanup(srv.Close)
	cfg := email.Config{URL: srv.URL, Timeout: 5 * time.Second, AllowInsecureHTTP: true}
	send, err := email.New(cfg, ts, []string{emailservice.ScopeSend})
	if err != nil {
		t.Fatal(err)
	}
	read, err := email.New(cfg, ts, []string{emailservice.ScopeRead})
	if err != nil {
		t.Fatal(err)
	}
	return emailservice.New(send, read)
}

func messageJSON(status, header string) string {
	h := ""
	if header != "" {
		h = `,"messageIdHeader":"` + header + `"`
	}
	return `{"id":"` + messageID + `","status":"` + status + `","attempts":1,"senderApp":"helpdesk","from":"support@example.test",` +
		`"recipients":[],"createdAt":"2026-12-01T12:00:00Z","sendAt":"2026-12-01T12:00:00Z","updatedAt":"2026-12-01T12:00:00Z"` + h + `}`
}

// U8: the adapter sends the Idempotency-Key and the body of D4 to a test server.
func TestU8_SendRequest(t *testing.T) {
	c := &captured{status: http.StatusAccepted, reply: messageJSON("queued", "")}
	a := newAdapter(t, c, tokens{})
	msg, err := a.Send(context.Background(), mailer.Request{
		IdempotencyKey: "reply-1", From: "support@example.test", FromName: "Support", To: "ada@example.com",
		Subject: "Re: Printer [#42]", Text: "Hello", InReplyTo: "<c1@customer.test>", References: []string{"<c0@customer.test>", "<c1@customer.test>"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if msg.ID != messageID || msg.Status != domain.EmailQueued || msg.MessageIDHeader != "" {
		t.Fatalf("message = %+v", msg)
	}
	if c.method != http.MethodPost || c.path != "/v1/messages" || c.key != "reply-1" || c.auth != "Bearer test-token" {
		t.Fatalf("request = %s %s key=%q auth=%q", c.method, c.path, c.key, c.auth)
	}
	if c.body["from"] != "support@example.test" || c.body["fromName"] != "Support" {
		t.Fatalf("body = %v", c.body)
	}
	to, _ := c.body["to"].([]any)
	content, _ := c.body["content"].(map[string]any)
	threading, _ := c.body["threading"].(map[string]any)
	refs, _ := threading["references"].([]any)
	if len(to) != 1 || to[0] != "ada@example.com" || content["subject"] != "Re: Printer [#42]" || content["text"] != "Hello" ||
		threading["inReplyTo"] != "<c1@customer.test>" || len(refs) != 2 || refs[1] != "<c1@customer.test>" {
		t.Fatalf("body = %v", c.body)
	}
}

func TestSendNoThreading(t *testing.T) {
	c := &captured{status: http.StatusAccepted, reply: messageJSON("queued", "")}
	a := newAdapter(t, c, tokens{})
	if _, err := a.Send(context.Background(), mailer.Request{IdempotencyKey: "k", From: "a@b.test", To: "c@d.test", Subject: "S", Text: "T"}); err != nil {
		t.Fatal(err)
	}
	if _, has := c.body["threading"]; has {
		t.Fatalf("a reply with no thread must have no threading: %v", c.body)
	}
}

func TestGetMessage(t *testing.T) {
	c := &captured{status: http.StatusOK, reply: messageJSON("sent", "<provider@mail.test>")}
	a := newAdapter(t, c, tokens{})
	msg, err := a.Get(context.Background(), messageID)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Status != domain.EmailSent || msg.MessageIDHeader != "<provider@mail.test>" || c.path != "/v1/messages/"+messageID {
		t.Fatalf("message = %+v, path = %s", msg, c.path)
	}
}

// The error classes of the adapter (D5 and D6).
func TestErrorClasses(t *testing.T) {
	problem := func(code string) string { return `{"type":"about:blank","title":"x","status":0,"code":"` + code + `"}` }
	cases := []struct {
		name       string
		status     int
		reply      string
		headers    map[string]string
		kind       domain.MailFailureKind
		retryAfter time.Duration
	}{
		{"sender not allowed", 422, problem("sender_not_allowed"), nil, domain.MailSenderNotAllowed, 0},
		{"key reused", 422, problem("idempotency_key_reused"), nil, domain.MailKeyReused, 0},
		{"other 422", 422, problem("validation_failed"), nil, domain.MailRejected, 0},
		{"400", 400, problem("invalid_request"), nil, domain.MailRejected, 0},
		{"401", 401, problem("unauthorized"), nil, domain.MailDenied, 0},
		{"403", 403, problem("forbidden"), nil, domain.MailDenied, 0},
		{"404", 404, problem("message_not_found"), nil, domain.MailNotFound, 0},
		{"409 in progress", 409, problem("idempotency_request_in_progress"), map[string]string{"Retry-After": "2"}, domain.MailRetry, 2 * time.Second},
		{"409", 409, problem("conflict"), nil, domain.MailRetry, 0},
		{"429", 429, problem("too_many_requests"), map[string]string{"Retry-After": "30"}, domain.MailRetry, 30 * time.Second},
		{"503", 503, problem("unavailable"), map[string]string{"Retry-After": "900"}, domain.MailRetry, 900 * time.Second},
		{"500", 500, problem("internal_error"), nil, domain.MailRetry, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &captured{status: tc.status, reply: tc.reply, headers: tc.headers}
			a := newAdapter(t, c, tokens{})
			_, err := a.Send(context.Background(), mailer.Request{IdempotencyKey: "k", From: "a@b.test", To: "c@d.test", Subject: "S", Text: "T"})
			var f *mailer.Failure
			if !errors.As(err, &f) {
				t.Fatalf("error = %v, want a Failure", err)
			}
			if f.Kind != tc.kind || f.RetryAfter != tc.retryAfter {
				t.Fatalf("failure = %+v, want kind %d and retry after %s", f, tc.kind, tc.retryAfter)
			}
			if f.Error() == "" {
				t.Fatal("the failure has no text")
			}
		})
	}
}

func TestTokenFailureIsDenied(t *testing.T) {
	c := &captured{status: http.StatusAccepted, reply: messageJSON("queued", "")}
	a := newAdapter(t, c, tokens{err: auth.ErrTokenUnavailable})
	_, err := a.Send(context.Background(), mailer.Request{IdempotencyKey: "k", From: "a@b.test", To: "c@d.test", Subject: "S", Text: "T"})
	var f *mailer.Failure
	if !errors.As(err, &f) || f.Kind != domain.MailDenied {
		t.Fatalf("error = %v", err)
	}
}

func TestCancelStaysAContextError(t *testing.T) {
	c := &captured{status: http.StatusAccepted, reply: messageJSON("queued", "")}
	a := newAdapter(t, c, tokens{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := a.Send(ctx, mailer.Request{IdempotencyKey: "k", From: "a@b.test", To: "c@d.test", Subject: "S", Text: "T"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
}
