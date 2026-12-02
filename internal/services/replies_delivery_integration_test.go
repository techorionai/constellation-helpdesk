//go:build integration

package services_test

import (
	"context"
	"errors"
	"net"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/techorionai/constellation-platform-go/clients/email"

	"github.com/techorionai/constellation-helpdesk/internal/adapters/emailservice"
	"github.com/techorionai/constellation-helpdesk/internal/config"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/mailer"
	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// mailsWithSubject returns the emails of the shared mail box with a subject.
func mailsWithSubject(t *testing.T, subject string) []testserver.Mail {
	t.Helper()
	var out []testserver.Mail
	for _, m := range env.Mails(t) {
		if m.Subject == subject {
			out = append(out, m)
		}
	}
	return out
}

// I5: the mailer adapter sends to the email service and reads the message. The
// message has messageIdHeader after the send.
func TestReplies_I5_MailerAdapter(t *testing.T) {
	env.EnsureSenderRule(t, testserver.HelpdeskFrom)
	cfg := email.Config{URL: env.EmailURL, Timeout: 10 * time.Second, AllowInsecureHTTP: true}
	tokens := env.Source(t, "helpdesk")
	send, err := email.New(cfg, tokens, []string{emailservice.ScopeSend})
	if err != nil {
		t.Fatal(err)
	}
	read, err := email.New(cfg, tokens, []string{emailservice.ScopeRead})
	if err != nil {
		t.Fatal(err)
	}
	a := emailservice.New(send, read)
	subject := "I5 adapter " + uuid.NewString()
	req := mailer.Request{
		IdempotencyKey: uuid.NewString(), From: testserver.HelpdeskFrom, FromName: "Support",
		To: "i5@customer.test", Subject: subject, Text: "Hello from the adapter",
		InReplyTo: "<i5-first@customer.test>", References: []string{"<i5-first@customer.test>"},
	}
	msg, err := a.Send(context.Background(), req)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if msg.ID == "" || msg.Status == "" {
		t.Fatalf("message = %+v", msg)
	}
	// The same key gives the same message.
	again, err := a.Send(context.Background(), req)
	if err != nil || again.ID != msg.ID {
		t.Fatalf("second send = %+v, error = %v", again, err)
	}
	deadline := time.Now().Add(60 * time.Second)
	var got domain.EmailMessage
	for {
		got, err = a.Get(context.Background(), msg.ID)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if (got.Status == domain.EmailSent || got.Status == domain.EmailPartiallySent) && got.MessageIDHeader != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the message after 60 seconds = %+v", got)
		}
		time.Sleep(200 * time.Millisecond)
	}
	mails := env.WaitMail(t, subject, 1, 30*time.Second)
	if len(mails) != 1 || stripAngle(mails[0].Header("Message-ID")) != stripAngle(got.MessageIDHeader) {
		t.Fatalf("Message-ID of the email = %q, of the service = %q", mails[0].Header("Message-ID"), got.MessageIDHeader)
	}
	if mails[0].Header("In-Reply-To") != "<i5-first@customer.test>" {
		t.Fatalf("In-Reply-To = %q", mails[0].Header("In-Reply-To"))
	}
	// A message that does not exist gives the kind not found.
	_, err = a.Get(context.Background(), uuid.NewString())
	var f *mailer.Failure
	if !errors.As(err, &f) || f.Kind != domain.MailNotFound {
		t.Fatalf("get of an unknown message: %v", err)
	}
}

// I9: a ticket with a customer message that has a Message-ID, then a reply. The
// customer gets one email with the threading headers, the subject token, and the
// text. The row keeps the Message-ID that the provider sent.
func TestReplies_I9_EndToEnd(t *testing.T) {
	events, _ := readers(t)
	f := newFixture(t)
	insertCustomerMessage(t, f.srv, f, "<c1@customer.test>", "Customer question", time.Now().Add(-time.Minute))
	reply := mustReply(t, f.srv, f.token, f.ticket.ID, "The answer is 42.", "")
	if *reply.DeliveryStatus != "pending" {
		t.Fatalf("delivery status = %q", *reply.DeliveryStatus)
	}
	mails := env.WaitMail(t, f.mailSubject(), 1, 60*time.Second)
	if len(mails) != 1 {
		t.Fatalf("emails = %d", len(mails))
	}
	m := mails[0]
	if len(m.To) != 1 || m.To[0] != f.email || m.From != testserver.HelpdeskFrom {
		t.Fatalf("email from %q to %v", m.From, m.To)
	}
	if got := m.Header("In-Reply-To"); got != "<c1@customer.test>" {
		t.Fatalf("In-Reply-To = %q", got)
	}
	if got := m.Header("References"); got != "<c1@customer.test>" {
		t.Fatalf("References = %q", got)
	}
	if want := "The answer is 42."; len(m.Text) < len(want) || m.Text[:len(want)] != want {
		t.Fatalf("text = %q", m.Text)
	}
	row := waitRow(t, f.srv, reply.ID, 60*time.Second, isStatus("sent"))
	if row.Header == nil || stripAngle(*row.Header) != stripAngle(m.Header("Message-ID")) || row.EmailID == nil {
		t.Fatalf("row = %+v, Message-ID of the email = %q", row, m.Header("Message-ID"))
	}
	var page messagePage
	listMessages(t, f.srv, f.token, f.ticket.ID, "").JSON(t, &page)
	if len(page.Items) != 2 || page.Items[1].ID != reply.ID || *page.Items[1].DeliveryStatus != "sent" || page.Items[1].FailureCode != nil {
		t.Fatalf("page = %+v", page)
	}
	// A second reply has the Message-ID of the first reply in References.
	second := mustReply(t, f.srv, f.token, f.ticket.ID, "Second answer.", "")
	waitRow(t, f.srv, second.ID, 60*time.Second, isStatus("sent"))
	var refs string
	deadline := time.Now().Add(30 * time.Second)
	for refs == "" && time.Now().Before(deadline) {
		for _, mail := range mailsWithSubject(t, f.mailSubject()) {
			if mail.Text != "" && len(mail.Text) >= 14 && mail.Text[:14] == "Second answer." {
				refs = mail.Header("References")
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	if want := "<c1@customer.test> " + *row.Header; refs != want && refs != "<c1@customer.test>\r\n "+*row.Header {
		t.Fatalf("References of the second reply = %q, want %q", refs, want)
	}
	if n := countType(events, eventReplyCreated); n != 2 {
		t.Fatalf("events = %d, want 2", n)
	}
}

// I10: the email service has no sender rule for the address. The row fails with
// sender_not_allowed, and the mail box has no email.
func TestReplies_I10_SenderNotAllowed(t *testing.T) {
	f := newFixture(t, testserver.WithConfigure(func(c *config.Config) { c.Email.From = "nobody@unknown-domain.test" }))
	reply := mustReply(t, f.srv, f.token, f.ticket.ID, "Hello", "")
	row := waitRow(t, f.srv, reply.ID, 60*time.Second, isStatus("failed"))
	if row.FailureCode == nil || *row.FailureCode != "sender_not_allowed" {
		t.Fatalf("row = %+v", row)
	}
	time.Sleep(settle)
	if n := len(mailsWithSubject(t, f.mailSubject())); n != 0 {
		t.Fatalf("emails = %d, want 0", n)
	}
	var page messagePage
	listMessages(t, f.srv, f.token, f.ticket.ID, "").JSON(t, &page)
	if len(page.Items) != 1 || *page.Items[0].DeliveryStatus != "failed" || page.Items[0].FailureCode == nil ||
		*page.Items[0].FailureCode != "sender_not_allowed" {
		t.Fatalf("page = %+v", page)
	}
}

// I11: the email service is not available. The row stays pending with more
// attempts. After the email service is back, the row becomes sent.
func TestReplies_I11_EmailServiceDown(t *testing.T) {
	u, err := url.Parse(env.EmailURL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := env.NewTCPProxy(t, u.Host)
	proxy.Stop()
	f := newFixture(t, testserver.WithConfigure(func(c *config.Config) { c.Email.URL = "http://" + proxy.Addr() }))
	reply := mustReply(t, f.srv, f.token, f.ticket.ID, "Hello after the outage", "")
	row := waitRow(t, f.srv, reply.ID, 60*time.Second, func(r replyRow) bool { return r.Attempts >= 2 })
	if row.Status != "pending" {
		t.Fatalf("row = %+v", row)
	}
	if n := len(mailsWithSubject(t, f.mailSubject())); n != 0 {
		t.Fatalf("emails = %d, want 0", n)
	}
	if err := proxy.Start(); err != nil {
		t.Fatal(err)
	}
	waitRow(t, f.srv, reply.ID, 90*time.Second, isStatus("sent"))
	if n := len(env.WaitMail(t, f.mailSubject(), 1, 30*time.Second)); n != 1 {
		t.Fatalf("emails = %d, want 1", n)
	}
	time.Sleep(settle)
	if n := len(mailsWithSubject(t, f.mailSubject())); n != 1 {
		t.Fatalf("emails = %d, want 1", n)
	}
}

// I12: the worker stops after the send and before the state update. A new
// worker runs the same reply again. The email service gets the same
// Idempotency-Key, so the mail box has one email.
func TestReplies_I12_CrashAfterSend(t *testing.T) {
	f := newFixture(t)
	reply := mustReply(t, f.srv, f.token, f.ticket.ID, "Hello once", "")
	first := waitRow(t, f.srv, reply.ID, 60*time.Second, isStatus("sent"))
	env.WaitMail(t, f.mailSubject(), 1, 30*time.Second)
	// The state of the row before the state update of the first worker.
	if _, err := f.srv.Pool(t).Exec(context.Background(), `
		UPDATE ticket_messages
		SET delivery_status = 'pending', message_id_header = NULL, email_message_id = NULL, accepted_at = NULL,
			attempts = 0, next_attempt_at = now()
		WHERE id = $1`, reply.ID); err != nil {
		t.Fatal(err)
	}
	second := waitRow(t, f.srv, reply.ID, 60*time.Second, func(r replyRow) bool { return r.Status == "sent" && r.Header != nil })
	if second.EmailID == nil || first.EmailID == nil || *second.EmailID != *first.EmailID || *second.Header != *first.Header {
		t.Fatalf("first = %+v, second = %+v", first, second)
	}
	time.Sleep(settle)
	if n := len(mailsWithSubject(t, f.mailSubject())); n != 1 {
		t.Fatalf("emails = %d, want 1", n)
	}
}

// I16: the service stops while the worker sends. The worker stops, the process
// ends in the drain time, and the row stays due.
func TestReplies_I16_ShutdownDuringSend(t *testing.T) {
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var (
		accepted atomic.Int64
		mu       sync.Mutex
		conns    []net.Conn
	)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			accepted.Add(1)
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		_ = l.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	})
	srv := started(t, testserver.WithConfigure(func(c *config.Config) {
		c.Email.URL = "http://" + l.Addr().String()
		c.Email.Timeout = 30 * time.Second
	}))
	f := fixtureOn(t, srv)
	reply := mustReply(t, srv, f.token, f.ticket.ID, "Hello", "")
	deadline := time.Now().Add(30 * time.Second)
	for accepted.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the worker did not send")
		}
		time.Sleep(50 * time.Millisecond)
	}
	start := time.Now()
	srv.Stop()
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("the service needed %s to stop", d)
	}
	row := readRow(t, srv, reply.ID)
	if row.Status != "pending" || row.Attempts != 0 {
		t.Fatalf("row = %+v", row)
	}
	var due bool
	if err := srv.Pool(t).QueryRow(context.Background(),
		`SELECT next_attempt_at <= now() FROM ticket_messages WHERE id = $1`, reply.ID).Scan(&due); err != nil || !due {
		t.Fatalf("the row is due = %v, error = %v", due, err)
	}
}
