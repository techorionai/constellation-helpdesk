package workers_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/app/workers"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/mailer"
	"github.com/techorionai/constellation-helpdesk/internal/ports/messages"
	"github.com/techorionai/constellation-helpdesk/resources/test/mock"
)

const (
	replyID  = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e20"
	emailID  = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e30"
	address  = "ada@example.com"
	subject  = "Re: Secret-Subject-Zebra [#42]"
	bodyText = "Secret-Body-Zebra"
)

var now = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type fixture struct {
	store  *mock.Messages
	mail   *mock.Mailer
	log    *safeBuffer
	worker *workers.RepliesWorker
	clock  time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{store: &mock.Messages{}, mail: &mock.Mailer{}, log: &safeBuffer{}, clock: now}
	w, err := workers.NewRepliesWorker(workers.RepliesDeps{
		Messages: f.store, Mailer: f.mail, From: "support@example.test", FromName: "Support",
		PollInterval: 10 * time.Millisecond, MaxAge: 2 * time.Hour, Lease: time.Minute, BatchSize: 10,
		Log: slog.New(slog.NewTextHandler(f.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Now: func() time.Time { return f.clock }, Rand: func() float64 { return 0.5 },
	})
	if err != nil {
		t.Fatal(err)
	}
	f.worker = w
	return f
}

// pending is a claimed reply: the claim counted the first attempt.
func pending() domain.TicketMessage {
	author := "agent-1"
	due := now
	return domain.TicketMessage{
		ID: replyID, TicketID: "t", Kind: domain.KindAgentReply, AuthorID: &author, Body: bodyText,
		DeliveryStatus: domain.DeliveryPending, Attempts: 1, NextAttemptAt: &due,
		EmailRequest: &domain.EmailRequest{
			To: address, Subject: subject, InReplyTo: "<c1@customer.test>", References: []string{"<c1@customer.test>"},
		},
		CreatedAt: now.Add(-time.Minute), UpdatedAt: now.Add(-time.Minute),
	}
}

func accepted(at time.Time, attempts int) domain.TicketMessage {
	m := pending()
	m.DeliveryStatus, m.Attempts = domain.DeliveryAccepted, attempts
	id := emailID
	m.EmailMessageID, m.AcceptedAt = &id, &at
	return m
}

func (f *fixture) lastUpdate(t *testing.T) messages.Update {
	t.Helper()
	ups := f.store.Updates()
	if len(ups) != 1 || ups[0].ID != replyID {
		t.Fatalf("updates = %+v", ups)
	}
	return ups[0].Update
}

func failure(kind domain.MailFailureKind, retryAfter time.Duration) error {
	return &mailer.Failure{Kind: kind, RetryAfter: retryAfter, Detail: "status 500 code \"x\""}
}

// U6: the 202 results of a send.
func TestU6_SendResults(t *testing.T) {
	cases := []struct {
		name   string
		msg    domain.EmailMessage
		status domain.DeliveryStatus
		code   domain.FailureCode
		header string
		warn   bool
	}{
		{"queued", domain.EmailMessage{ID: emailID, Status: domain.EmailQueued}, domain.DeliveryAccepted, "", "", false},
		{"sent with header", domain.EmailMessage{ID: emailID, Status: domain.EmailSent, MessageIDHeader: "<h@p>"}, domain.DeliverySent, "", "<h@p>", false},
		{"sent with no header", domain.EmailMessage{ID: emailID, Status: domain.EmailSent}, domain.DeliverySent, "", "", true},
		{"failed", domain.EmailMessage{ID: emailID, Status: domain.EmailFailed}, domain.DeliveryFailed, domain.FailRejected, "", false},
		{"suppressed", domain.EmailMessage{ID: emailID, Status: domain.EmailSuppressed}, domain.DeliveryFailed, domain.FailRecipientSuppressed, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.mail.SendFunc = func(context.Context, mailer.Request) (domain.EmailMessage, error) { return tc.msg, nil }
			f.worker.Process(context.Background(), pending())
			u := f.lastUpdate(t)
			if u.Status != tc.status || u.FailureCode != tc.code {
				t.Fatalf("update = %+v", u)
			}
			gotHeader := ""
			if u.MessageIDHeader != nil {
				gotHeader = *u.MessageIDHeader
			}
			if gotHeader != tc.header {
				t.Fatalf("header = %q, want %q", gotHeader, tc.header)
			}
			if got := strings.Contains(f.log.String(), "level=WARN"); got != tc.warn {
				t.Fatalf("warn log = %v, want %v: %s", got, tc.warn, f.log.String())
			}
			if tc.status == domain.DeliveryAccepted {
				if u.AcceptedAt == nil || !u.AcceptedAt.Equal(now) || u.EmailMessageID == nil || *u.EmailMessageID != emailID ||
					u.NextAttemptAt == nil || !u.NextAttemptAt.Equal(now.Add(10*time.Second)) || u.Attempts != 0 {
					t.Fatalf("accepted update = %+v", u)
				}
			}
			if tc.status.Final() && u.NextAttemptAt != nil {
				t.Fatalf("a final status has no next attempt: %+v", u)
			}
			sends := f.mail.Sends()
			if len(sends) != 1 || sends[0].IdempotencyKey != replyID || sends[0].To != address || sends[0].Subject != subject ||
				sends[0].Text != bodyText || sends[0].InReplyTo != "<c1@customer.test>" || sends[0].From != "support@example.test" {
				t.Fatalf("send = %+v", sends)
			}
		})
	}
}

// U19: the error rows of D5, part 1.
func TestU19_SendErrors(t *testing.T) {
	cases := []struct {
		name     string
		kind     domain.MailFailureKind
		status   domain.DeliveryStatus
		code     domain.FailureCode
		retry    bool
		errorLog bool
	}{
		{"sender not allowed", domain.MailSenderNotAllowed, domain.DeliveryFailed, domain.FailSenderNotAllowed, false, false},
		{"idempotency key reused", domain.MailKeyReused, domain.DeliveryFailed, domain.FailRejected, false, true},
		{"400", domain.MailRejected, domain.DeliveryFailed, domain.FailRejected, false, false},
		{"401, 403, or a token error", domain.MailDenied, domain.DeliveryPending, "", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.mail.SendFunc = func(context.Context, mailer.Request) (domain.EmailMessage, error) {
				return domain.EmailMessage{}, failure(tc.kind, 0)
			}
			f.worker.Process(context.Background(), pending())
			u := f.lastUpdate(t)
			if u.Status != tc.status || u.FailureCode != tc.code {
				t.Fatalf("update = %+v", u)
			}
			if tc.retry != (u.NextAttemptAt != nil) {
				t.Fatalf("next attempt = %v, retry = %v", u.NextAttemptAt, tc.retry)
			}
			if got := strings.Contains(f.log.String(), "level=ERROR"); got != tc.errorLog {
				t.Fatalf("error log = %v, want %v: %s", got, tc.errorLog, f.log.String())
			}
		})
	}
}

// U20: the error rows of D5, part 2.
func TestU20_RetryErrors(t *testing.T) {
	cases := []struct {
		name  string
		err   error
		delay func(time.Duration) bool
	}{
		{"409", failure(domain.MailRetry, 0), func(d time.Duration) bool { return d == 2500*time.Millisecond }},
		{"429 with Retry-After 30", failure(domain.MailRetry, 30*time.Second), func(d time.Duration) bool { return d == 30*time.Second }},
		{"503 with Retry-After 900", failure(domain.MailRetry, 900*time.Second), func(d time.Duration) bool { return d == 5*time.Minute }},
		{"network error", errors.New("connection refused"), func(d time.Duration) bool { return d == 2500*time.Millisecond }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.mail.SendFunc = func(context.Context, mailer.Request) (domain.EmailMessage, error) {
				return domain.EmailMessage{}, tc.err
			}
			f.worker.Process(context.Background(), pending())
			u := f.lastUpdate(t)
			if u.Status != domain.DeliveryPending || u.NextAttemptAt == nil || !tc.delay(u.NextAttemptAt.Sub(now)) {
				t.Fatalf("update = %+v", u)
			}
			if u.Attempts != 1 {
				t.Fatalf("attempts = %d, want 1", u.Attempts)
			}
		})
	}
	t.Run("age above MAX_AGE", func(t *testing.T) {
		f := newFixture(t)
		m := pending()
		m.CreatedAt = now.Add(-2*time.Hour - time.Second)
		f.worker.Process(context.Background(), m)
		u := f.lastUpdate(t)
		if u.Status != domain.DeliveryFailed || u.FailureCode != domain.FailExpired || len(f.mail.Sends()) != 0 {
			t.Fatalf("update = %+v, sends = %d", u, len(f.mail.Sends()))
		}
	})
}

// U7: the rules of D6 for an accepted reply.
func TestU7_Check(t *testing.T) {
	cases := []struct {
		name   string
		msg    domain.EmailMessage
		err    error
		age    time.Duration
		status domain.DeliveryStatus
		code   domain.FailureCode
		header string
		warn   bool
	}{
		{"sent with header", domain.EmailMessage{Status: domain.EmailSent, MessageIDHeader: "<h@p>"}, nil, time.Minute, domain.DeliverySent, "", "<h@p>", false},
		{"partially sent with header", domain.EmailMessage{Status: domain.EmailPartiallySent, MessageIDHeader: "<h@p>"}, nil, time.Minute, domain.DeliverySent, "", "<h@p>", false},
		{"sent with no header", domain.EmailMessage{Status: domain.EmailSent}, nil, time.Minute, domain.DeliverySent, "", "", true},
		{"partially sent with no header", domain.EmailMessage{Status: domain.EmailPartiallySent}, nil, time.Minute, domain.DeliverySent, "", "", true},
		{"queued", domain.EmailMessage{Status: domain.EmailQueued}, nil, time.Minute, domain.DeliveryAccepted, "", "", false},
		{"failed", domain.EmailMessage{Status: domain.EmailFailed}, nil, time.Minute, domain.DeliveryFailed, domain.FailRejected, "", false},
		{"suppressed", domain.EmailMessage{Status: domain.EmailSuppressed}, nil, time.Minute, domain.DeliveryFailed, domain.FailRecipientSuppressed, "", false},
		{"404", domain.EmailMessage{}, failure(domain.MailNotFound, 0), time.Minute, domain.DeliveryFailed, domain.FailExpired, "", false},
		{"24 hours after accepted_at", domain.EmailMessage{Status: domain.EmailQueued}, nil, 24 * time.Hour, domain.DeliveryFailed, domain.FailExpired, "", false},
		{"23 hours after accepted_at", domain.EmailMessage{Status: domain.EmailQueued}, nil, 23 * time.Hour, domain.DeliveryAccepted, "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.mail.GetFunc = func(_ context.Context, id string) (domain.EmailMessage, error) {
				if id != emailID {
					t.Errorf("get %s", id)
				}
				m := tc.msg
				m.ID = emailID
				return m, tc.err
			}
			m := accepted(now.Add(-tc.age), 1)
			m.CreatedAt = now.Add(-tc.age - time.Hour)
			f.worker.Process(context.Background(), m)
			u := f.lastUpdate(t)
			if u.Status != tc.status || u.FailureCode != tc.code {
				t.Fatalf("update = %+v", u)
			}
			gotHeader := ""
			if u.MessageIDHeader != nil {
				gotHeader = *u.MessageIDHeader
			}
			if gotHeader != tc.header {
				t.Fatalf("header = %q, want %q", gotHeader, tc.header)
			}
			if got := strings.Contains(f.log.String(), "level=WARN"); got != tc.warn {
				t.Fatalf("warn log = %v, want %v", got, tc.warn)
			}
			if tc.status == domain.DeliveryAccepted && (u.NextAttemptAt == nil || u.NextAttemptAt.Sub(now) > 10*time.Second) {
				t.Fatalf("the next check = %v", u.NextAttemptAt)
			}
			if len(f.mail.Sends()) != 0 {
				t.Fatal("a check must not send")
			}
		})
	}
	t.Run("a check error retries", func(t *testing.T) {
		f := newFixture(t)
		f.mail.GetFunc = func(context.Context, string) (domain.EmailMessage, error) {
			return domain.EmailMessage{}, failure(domain.MailRetry, 0)
		}
		f.worker.Process(context.Background(), accepted(now.Add(-time.Minute), 3))
		u := f.lastUpdate(t)
		if u.Status != domain.DeliveryAccepted || u.NextAttemptAt == nil || !u.NextAttemptAt.After(now) || u.Attempts != 3 {
			t.Fatalf("update = %+v", u)
		}
	})
}

// U12: the log of a failed send has the reply ID and the code. It has no
// address, no subject, and no text.
func TestU12_LogsHaveNoPersonalData(t *testing.T) {
	for _, kind := range []domain.MailFailureKind{domain.MailKeyReused, domain.MailDenied, domain.MailSenderNotAllowed, domain.MailRetry} {
		f := newFixture(t)
		f.mail.SendFunc = func(context.Context, mailer.Request) (domain.EmailMessage, error) {
			return domain.EmailMessage{}, failure(kind, 0)
		}
		f.worker.Process(context.Background(), pending())
		log := f.log.String()
		if !strings.Contains(log, replyID) {
			t.Errorf("kind %d: the log has no reply ID: %s", kind, log)
		}
		for _, secret := range []string{address, "Secret-Subject-Zebra", bodyText, "customer.test"} {
			if strings.Contains(log, secret) {
				t.Errorf("kind %d: the log has %q: %s", kind, secret, log)
			}
		}
	}
	f := newFixture(t)
	f.mail.SendFunc = func(context.Context, mailer.Request) (domain.EmailMessage, error) {
		return domain.EmailMessage{}, failure(domain.MailKeyReused, 0)
	}
	f.worker.Process(context.Background(), pending())
	if !strings.Contains(f.log.String(), "code=rejected") {
		t.Errorf("the log has no code: %s", f.log.String())
	}
}

// U17: the worker sends the same body at each attempt.
func TestU17_SameBodyAtEachAttempt(t *testing.T) {
	f := newFixture(t)
	calls := 0
	f.mail.SendFunc = func(context.Context, mailer.Request) (domain.EmailMessage, error) {
		calls++
		if calls == 1 {
			return domain.EmailMessage{}, failure(domain.MailRetry, 0)
		}
		return domain.EmailMessage{ID: emailID, Status: domain.EmailQueued}, nil
	}
	m := pending()
	f.worker.Process(context.Background(), m)
	m.Attempts = 2
	f.worker.Process(context.Background(), m)
	sends := f.mail.Sends()
	if len(sends) != 2 || sends[0].IdempotencyKey != sends[1].IdempotencyKey || sends[0].To != sends[1].To ||
		sends[0].Subject != sends[1].Subject || sends[0].Text != sends[1].Text || sends[0].InReplyTo != sends[1].InReplyTo ||
		strings.Join(sends[0].References, ",") != strings.Join(sends[1].References, ",") {
		t.Fatalf("sends = %+v", sends)
	}
}

// An accepted reply with no email message ID is sent again as pending. The
// worker writes a warn log record and makes no call to the email service.
func TestCheckWithoutEmailMessageID(t *testing.T) {
	f := newFixture(t)
	m := accepted(now, 0)
	m.EmailMessageID = nil
	f.worker.Process(context.Background(), m)
	u := f.lastUpdate(t)
	if u.Status != domain.DeliveryPending || u.NextAttemptAt == nil {
		t.Fatalf("update = %+v", u)
	}
	if !strings.Contains(f.log.String(), "level=WARN") || !strings.Contains(f.log.String(), replyID) {
		t.Fatalf("no warn log record: %s", f.log.String())
	}
	if len(f.mail.Sends()) != 0 {
		t.Fatalf("sends = %+v", f.mail.Sends())
	}
}

// A stop of the worker during a call gives the reply back.
func TestProcessReleasesOnStop(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	f.mail.SendFunc = func(ctx context.Context, _ mailer.Request) (domain.EmailMessage, error) {
		cancel()
		return domain.EmailMessage{}, ctx.Err()
	}
	f.worker.Process(ctx, pending())
	if got := f.store.Released(); len(got) != 1 || got[0] != replyID {
		t.Fatalf("released = %v", got)
	}
	if len(f.store.Updates()) != 0 {
		t.Fatalf("updates = %+v", f.store.Updates())
	}
}

// The run loop claims, processes, and deletes the old idempotency keys.
func TestRunLoop(t *testing.T) {
	f := newFixture(t)
	var once sync.Once
	f.store.ClaimFunc = func(context.Context, time.Time, int, time.Duration) ([]domain.TicketMessage, error) {
		var out []domain.TicketMessage
		once.Do(func() { out = []domain.TicketMessage{pending()} })
		return out, nil
	}
	f.mail.SendFunc = func(context.Context, mailer.Request) (domain.EmailMessage, error) {
		return domain.EmailMessage{ID: emailID, Status: domain.EmailSent, MessageIDHeader: "<h@p>"}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- f.worker.Run(ctx) }()
	deadline := time.Now().Add(5 * time.Second)
	for len(f.store.Updates()) == 0 || len(f.store.KeysDeleted()) == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("updates = %d, key deletes = %d", len(f.store.Updates()), len(f.store.KeysDeleted()))
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run = %v", err)
	}
	if got := f.store.KeysDeleted()[0]; !got.Equal(now.Add(-24 * time.Hour)) {
		t.Fatalf("the keys older than %s are deleted", got)
	}
}
