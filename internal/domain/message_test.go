package domain_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

const ticketUUID = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e10"

// U2: the event data of helpdesk.reply.created and helpdesk.message.received
// against the dataSchema of the contract file.
func TestU2_MessageEventData(t *testing.T) {
	reply := dataSchema(t, domain.EventReplyCreated)
	received := dataSchema(t, domain.EventMessageReceived)
	if err := reply.Validate(instance(t, domain.ReplyCreatedData{TicketID: ticketUUID, Number: 4, MessageID: customerID})); err != nil {
		t.Errorf("reply data: %v", err)
	}
	if err := received.Validate(instance(t, domain.MessageReceivedData{
		TicketID: ticketUUID, Number: 4, MessageID: customerID, Channel: "email", TicketCreated: true,
	})); err != nil {
		t.Errorf("received data: %v", err)
	}
	invalid := []struct {
		name string
		s    interface{ Validate(any) error }
		v    any
	}{
		{"reply with text", reply, map[string]any{"ticketId": ticketUUID, "number": 1, "messageId": customerID, "text": "x"}},
		{"reply with number 0", reply, map[string]any{"ticketId": ticketUUID, "number": 0, "messageId": customerID}},
		{"received with another channel", received, map[string]any{
			"ticketId": ticketUUID, "number": 1, "messageId": customerID, "channel": "api", "ticketCreated": false,
		}},
		{"received with no ticketCreated", received, map[string]any{
			"ticketId": ticketUUID, "number": 1, "messageId": customerID, "channel": "email",
		}},
	}
	for _, tc := range invalid {
		if err := tc.s.Validate(instance(t, tc.v)); err == nil {
			t.Errorf("%s: the value is valid, want invalid", tc.name)
		}
	}
}

// U3: the subject rule.
func TestU3_ReplySubject(t *testing.T) {
	if got := domain.ReplySubject("Printer", 42); got != "Re: Printer [#42]" {
		t.Fatalf("subject = %q", got)
	}
	long := domain.ReplySubject(strings.Repeat("é", 2000), 7)
	if utf8.RuneCountInString(long) > 998 || !strings.HasPrefix(long, "Re: ééé") || !strings.HasSuffix(long, " [#7]") {
		t.Fatalf("long subject has %d characters", utf8.RuneCountInString(long))
	}
	if got := domain.ReplySubject(strings.Repeat("a", 200), 7); utf8.RuneCountInString(got) != 4+200+5 {
		t.Fatalf("a subject of 200 characters has %d characters", utf8.RuneCountInString(got))
	}
}

func headers(kinds string) []domain.ThreadHeader {
	var out []domain.ThreadHeader
	for i, k := range kinds {
		kind := domain.KindAgentReply
		if k == 'c' {
			kind = domain.KindCustomerEmail
		}
		out = append(out, domain.ThreadHeader{Kind: kind, Value: fmt.Sprintf("<m%d@x>", i)})
	}
	return out
}

// U4: the reference list. U5: in-reply-to is the newest customer value.
func TestU4_References(t *testing.T) {
	in, refs := domain.ThreadingOf(nil)
	if in != "" || len(refs) != 0 {
		t.Fatalf("no values: %q %v", in, refs)
	}
	in, refs = domain.ThreadingOf(headers("cac"))
	if len(refs) != 3 || refs[0] != "<m0@x>" || refs[2] != "<m2@x>" {
		t.Fatalf("3 values: %v", refs)
	}
	if in != "<m2@x>" {
		t.Fatalf("inReplyTo = %q, want <m2@x>", in)
	}
	in, _ = domain.ThreadingOf(headers("caa"))
	if in != "<m0@x>" {
		t.Fatalf("inReplyTo = %q, want the customer value <m0@x>", in)
	}
	in, _ = domain.ThreadingOf(headers("aaa"))
	if in != "" {
		t.Fatalf("inReplyTo = %q, want none", in)
	}
	in, refs = domain.ThreadingOf(headers(strings.Repeat("a", 150)))
	if len(refs) != 100 || refs[0] != "<m0@x>" || refs[1] != "<m51@x>" || refs[99] != "<m149@x>" || in != "" {
		t.Fatalf("150 values: %d values, %q %q %q", len(refs), refs[0], refs[1], refs[99])
	}
}

// U6 and U7: the rules of D5 for a 202 result and of D6 for a check.
func TestU6_DecideMessage(t *testing.T) {
	cases := []struct {
		name   string
		msg    domain.EmailMessage
		status domain.DeliveryStatus
		code   domain.FailureCode
		header string
		warn   bool
	}{
		{"queued", domain.EmailMessage{Status: domain.EmailQueued}, domain.DeliveryAccepted, "", "", false},
		{"sending", domain.EmailMessage{Status: domain.EmailSending}, domain.DeliveryAccepted, "", "", false},
		{"sent with header", domain.EmailMessage{Status: domain.EmailSent, MessageIDHeader: "<a@b>"}, domain.DeliverySent, "", "<a@b>", false},
		{"partially sent with header", domain.EmailMessage{Status: domain.EmailPartiallySent, MessageIDHeader: "<a@b>"}, domain.DeliverySent, "", "<a@b>", false},
		{"sent with no header", domain.EmailMessage{Status: domain.EmailSent}, domain.DeliverySent, "", "", true},
		{"partially sent with no header", domain.EmailMessage{Status: domain.EmailPartiallySent}, domain.DeliverySent, "", "", true},
		{"failed", domain.EmailMessage{Status: domain.EmailFailed}, domain.DeliveryFailed, domain.FailRejected, "", false},
		{"suppressed", domain.EmailMessage{Status: domain.EmailSuppressed}, domain.DeliveryFailed, domain.FailRecipientSuppressed, "", false},
		{"a new status", domain.EmailMessage{Status: "paused"}, domain.DeliveryAccepted, "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := domain.DecideMessage(tc.msg)
			if d.Status != tc.status || d.FailureCode != tc.code || d.MessageIDHeader != tc.header || d.WarnNoHeader != tc.warn || d.Retry {
				t.Fatalf("decision = %+v", d)
			}
		})
	}
}

// U19 and U20: the failure rows of D5 and D6.
func TestU19_DecideFailure(t *testing.T) {
	cases := []struct {
		name     string
		op       domain.MailOp
		kind     domain.MailFailureKind
		status   domain.DeliveryStatus
		code     domain.FailureCode
		retry    bool
		logError bool
	}{
		{"sender not allowed", domain.OpSend, domain.MailSenderNotAllowed, domain.DeliveryFailed, domain.FailSenderNotAllowed, false, false},
		{"key reused", domain.OpSend, domain.MailKeyReused, domain.DeliveryFailed, domain.FailRejected, false, true},
		{"other 4xx on send", domain.OpSend, domain.MailRejected, domain.DeliveryFailed, domain.FailRejected, false, false},
		{"404 on send", domain.OpSend, domain.MailNotFound, domain.DeliveryFailed, domain.FailRejected, false, false},
		{"404 on get", domain.OpGet, domain.MailNotFound, domain.DeliveryFailed, domain.FailExpired, false, false},
		{"denied", domain.OpSend, domain.MailDenied, "", "", true, true},
		{"retry", domain.OpSend, domain.MailRetry, "", "", true, false},
		{"retry on get", domain.OpGet, domain.MailRetry, "", "", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := domain.DecideFailure(tc.op, tc.kind, 0)
			if d.Status != tc.status || d.FailureCode != tc.code || d.Retry != tc.retry || d.LogError != tc.logError {
				t.Fatalf("decision = %+v", d)
			}
		})
	}
}

// U7: the age rules.
func TestU7_Expiry(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	accepted := now.Add(-24 * time.Hour)
	if !domain.ExpiredAccepted(domain.TicketMessage{AcceptedAt: &accepted}, now) {
		t.Error("24 hours after accepted_at must expire")
	}
	recent := now.Add(-23 * time.Hour)
	if domain.ExpiredAccepted(domain.TicketMessage{AcceptedAt: &recent, CreatedAt: now.Add(-25 * time.Hour)}, now) {
		t.Error("23 hours after accepted_at must not expire, also if the reply is 25 hours old")
	}
	if domain.ExpiredAccepted(domain.TicketMessage{}, now) {
		t.Error("a reply with no accepted_at does not expire as accepted")
	}
	if !domain.ExpiredPending(domain.TicketMessage{CreatedAt: now.Add(-2*time.Hour - time.Second)}, now, 2*time.Hour) {
		t.Error("a pending reply above MAX_AGE must expire")
	}
	if domain.ExpiredPending(domain.TicketMessage{CreatedAt: now.Add(-2 * time.Hour)}, now, 2*time.Hour) {
		t.Error("a pending reply at MAX_AGE does not expire")
	}
}

// U11: the backoff of D5 for the attempts 1 to 10.
func TestU11_Backoff(t *testing.T) {
	wantCap := []time.Duration{5, 10, 20, 40, 80, 160, 300, 300, 300, 300}
	for i, c := range wantCap {
		attempt := i + 1
		ceiling := c * time.Second
		top := domain.RetryDelay(attempt, domain.RetryInitial, domain.RetryMax, func() float64 { return 0.999999 })
		if top > ceiling || top < ceiling-time.Second {
			t.Errorf("attempt %d: top of range = %s, want about %s", attempt, top, ceiling)
		}
		if got := domain.RetryDelay(attempt, domain.RetryInitial, domain.RetryMax, func() float64 { return 0 }); got != 0 {
			t.Errorf("attempt %d: bottom of range = %s, want 0", attempt, got)
		}
		if got := domain.RetryDelay(attempt, domain.RetryInitial, domain.RetryMax, func() float64 { return 0.5 }); got < 0 || got > ceiling {
			t.Errorf("attempt %d: delay = %s", attempt, got)
		}
	}
	if got := domain.ClampRetryAfter(15 * time.Minute); got != 5*time.Minute {
		t.Errorf("clamp = %s", got)
	}
	if got := domain.ClampRetryAfter(30 * time.Second); got != 30*time.Second {
		t.Errorf("clamp = %s", got)
	}
}

// U16: the hash of a reply request.
func TestU16_RequestHash(t *testing.T) {
	a := domain.ReplyRequestHash("t1", "body")
	if string(a) != string(domain.ReplyRequestHash("t1", "body")) {
		t.Error("the same request must give the same hash")
	}
	if string(a) == string(domain.ReplyRequestHash("t1", "other")) {
		t.Error("another body must give another hash")
	}
	if string(a) == string(domain.ReplyRequestHash("t2", "body")) {
		t.Error("another ticket must give another hash")
	}
	if string(domain.ReplyRequestHash("t1b", "ody")) == string(a) {
		t.Error("a shift between the ticket and the body must give another hash")
	}
}

// U9: the check of the reply text and of the idempotency key.
func TestU9_ReplyValidate(t *testing.T) {
	for _, tc := range []struct {
		name string
		text string
		code string
	}{
		{"empty", "", domain.CodeRequired},
		{"1 character", "a", ""},
		{"65536 characters", strings.Repeat("a", 65536), ""},
		{"65537 characters", strings.Repeat("a", 65537), domain.CodeTooLong},
		{"control character", "a\x00b", domain.CodeInvalidValue},
		{"line breaks and tabs", "a\r\nb\tc", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			errs := domain.ReplyInput{Text: tc.text}.Validate()
			switch {
			case tc.code == "" && len(errs) != 0:
				t.Fatalf("errors = %v", errs)
			case tc.code != "" && (len(errs) != 1 || errs[0].Code != tc.code || errs[0].Field != "/text"):
				t.Fatalf("errors = %v, want %s", errs, tc.code)
			}
		})
	}
	for key, want := range map[string]bool{"": false, "a": true, "a b": true, strings.Repeat("k", 255): true, strings.Repeat("k", 256): false, "é": false, "a\nb": false} {
		if got := domain.ValidIdempotencyKey(key); got != want {
			t.Errorf("key %q: valid = %v, want %v", key, got, want)
		}
	}
}
