package domain_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

func strp(s string) *string { return &s }

func goodEmail() domain.InboundEmail {
	return domain.InboundEmail{
		ID:         "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e11",
		Recipients: []string{"support@example.com"},
		From:       []domain.InboundAddress{{Address: "ada@customer.test", Name: "Ada"}},
		Verdicts: domain.InboundVerdicts{
			Spam: domain.VerdictPass, Virus: domain.VerdictPass, SPF: domain.VerdictPass,
			DKIM: domain.VerdictPass, DMARC: domain.VerdictPass,
		},
	}
}

var policy = domain.InboundPolicy{Addresses: []string{"support@example.com"}, FromAddress: "noreply@example.com"}

// InboundU1: the recipient check ignores case. A list with no match gives
// ignored_recipient.
func TestInboundU1_Recipients(t *testing.T) {
	m := goodEmail()
	m.Recipients = []string{"Support@Example.com"}
	if got := policy.Screen(m); got != "" {
		t.Fatalf("outcome = %q, want accepted", got)
	}
	m.Recipients = []string{"other@example.com", "third@example.com"}
	if got := policy.Screen(m); got != domain.OutcomeIgnoredRecipient {
		t.Fatalf("outcome = %q, want %q", got, domain.OutcomeIgnoredRecipient)
	}
}

// InboundU2: no sender, the own sender, and the reply address.
func TestInboundU2_Senders(t *testing.T) {
	cases := []struct {
		name string
		from []domain.InboundAddress
		want string
	}{
		{"empty", nil, domain.OutcomeIgnoredNoSender},
		{"empty address", []domain.InboundAddress{{Address: ""}}, domain.OutcomeIgnoredNoSender},
		{"support address", []domain.InboundAddress{{Address: "Support@example.com"}}, domain.OutcomeIgnoredOwnSender},
		{"reply address", []domain.InboundAddress{{Address: "NoReply@example.com"}}, domain.OutcomeIgnoredOwnSender},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := goodEmail()
			m.From = tc.from
			if got := policy.Screen(m); got != tc.want {
				t.Fatalf("outcome = %q, want %q", got, tc.want)
			}
		})
	}
}

// InboundU3: the spam verdict fail and the DMARC verdict fail.
func TestInboundU3_Verdicts(t *testing.T) {
	m := goodEmail()
	m.Verdicts.Spam = domain.VerdictFail
	if got := policy.Screen(m); got != domain.OutcomeRejectedSpam {
		t.Fatalf("spam: outcome = %q", got)
	}
	m = goodEmail()
	m.Verdicts.DMARC = domain.VerdictFail
	if got := policy.Screen(m); got != domain.OutcomeRejectedDMARC {
		t.Fatalf("dmarc: outcome = %q", got)
	}
	// A gray DMARC verdict is not a rejection. It only makes the sender unverified.
	m = goodEmail()
	m.Verdicts.DMARC = domain.VerdictGray
	if got := policy.Screen(m); got != "" {
		t.Fatalf("gray: outcome = %q, want accepted", got)
	}
}

// InboundU4: only DMARC pass verifies the sender, whatever SPF and DKIM say.
func TestInboundU4_Verified(t *testing.T) {
	all := []domain.InboundVerdict{
		domain.VerdictPass, domain.VerdictFail, domain.VerdictGray, domain.VerdictNone, domain.VerdictUnavailable,
	}
	for _, dmarc := range all {
		for _, other := range []domain.InboundVerdict{domain.VerdictPass, domain.VerdictFail} {
			v := domain.InboundVerdicts{DMARC: dmarc, SPF: other, DKIM: other}
			want := dmarc == domain.VerdictPass
			if got := v.Verified(); got != want {
				t.Errorf("dmarc %s with spf and dkim %s: verified = %v, want %v", dmarc, other, got, want)
			}
		}
	}
}

// ticketsOf makes the lookup functions of FindThread from two maps.
func lookups(byHeader map[string]string, byNumber map[int64]string) (func(string) (string, bool, error), func(int64) (string, bool, error)) {
	return func(v string) (string, bool, error) { id, ok := byHeader[v]; return id, ok, nil },
		func(n int64) (string, bool, error) { id, ok := byNumber[n]; return id, ok, nil }
}

// InboundU5: In-Reply-To has the first place.
func TestInboundU5_ThreadOrder(t *testing.T) {
	h, n := lookups(map[string]string{"a@x": "ticket-A", "b@x": "ticket-B"}, nil)
	keys := domain.ThreadKeys("<a@x>", []string{"<b@x>"})
	id, ok, err := domain.FindThread(keys, 0, false, h, n)
	if err != nil || !ok || id != "ticket-A" {
		t.Fatalf("thread = %q, %v, %v, want ticket-A", id, ok, err)
	}
}

// InboundU6: References with 3 values. Only the oldest matches.
func TestInboundU6_References(t *testing.T) {
	h, n := lookups(map[string]string{"old@x": "ticket-old"}, nil)
	keys := domain.ThreadKeys("", []string{"<old@x>", "<mid@x>", "<new@x>"})
	if want := []string{"new@x", "mid@x", "old@x"}; !slices.Equal(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	id, ok, err := domain.FindThread(keys, 0, false, h, n)
	if err != nil || !ok || id != "ticket-old" {
		t.Fatalf("thread = %q, %v, %v, want ticket-old", id, ok, err)
	}
	// A repeated value is tried once.
	if keys := domain.ThreadKeys("<a@x>", []string{"<a@x>", "<b@x>", ""}); !slices.Equal(keys, []string{"a@x", "b@x"}) {
		t.Fatalf("keys with a repeat = %v", keys)
	}
}

// InboundU7: the subject token.
func TestInboundU7_SubjectToken(t *testing.T) {
	cases := []struct {
		subject string
		want    int64
		ok      bool
	}{
		{"Re: Help [#42]", 42, true},
		{"Re: Help [#0]", 0, false},
		{"Re: Help [#99999999999999999999]", 0, false},
		{"Re: Help [# 42]", 0, false},
		{"Re: Help [#042]", 0, false},
		{"Issue [#7] Re: Issue [#7] [#42]", 42, true},
		{"No token", 0, false},
	}
	for _, tc := range cases {
		got, ok := domain.SubjectTicketNumber(tc.subject)
		if got != tc.want || ok != tc.ok {
			t.Errorf("SubjectTicketNumber(%q) = %d, %v, want %d, %v", tc.subject, got, ok, tc.want, tc.ok)
		}
	}
}

// InboundU8: a candidate that is closed, of another customer, or with an
// unverified sender does not get the message. The unverified sender never
// reaches the lookup (the command checks Verified first).
func TestInboundU8_Candidate(t *testing.T) {
	open := domain.Ticket{CustomerID: "c1", Status: domain.StatusOpen}
	if !domain.CandidateUsable(open, "c1") {
		t.Fatal("an open ticket of the customer must be usable")
	}
	for _, st := range []domain.TicketStatus{domain.StatusPending, domain.StatusResolved} {
		if !domain.CandidateUsable(domain.Ticket{CustomerID: "c1", Status: st}, "c1") {
			t.Errorf("a %s ticket must be usable", st)
		}
	}
	if domain.CandidateUsable(domain.Ticket{CustomerID: "c1", Status: domain.StatusClosed}, "c1") {
		t.Error("a closed ticket must not be usable")
	}
	if domain.CandidateUsable(open, "c2") {
		t.Error("a ticket of another customer must not be usable")
	}
	if (domain.InboundVerdicts{DMARC: domain.VerdictGray, SPF: domain.VerdictPass, DKIM: domain.VerdictPass}).Verified() {
		t.Error("a gray DMARC verdict must not verify the sender")
	}
}

// InboundU9: the limits and the rule of an auto reply are in the command. The
// domain gives the limit tests.
func TestInboundU9_Limits(t *testing.T) {
	if domain.OverSenderLimit(19, 20) || !domain.OverSenderLimit(20, 20) {
		t.Error("the sender limit must stop at 20")
	}
	if domain.OverUnverifiedLimit(true, 1000, 3) {
		t.Error("a verified sender must not hit the unverified limit")
	}
	if domain.OverUnverifiedLimit(false, 2, 3) || !domain.OverUnverifiedLimit(false, 3, 3) {
		t.Error("the unverified limit must stop at 3")
	}
}

// InboundU10: the duplicate rule.
func TestInboundU10_Duplicate(t *testing.T) {
	if !domain.DuplicateOf("<a@x>", true) || domain.DuplicateOf("<a@x>", false) || domain.DuplicateOf("", true) {
		t.Error("only a known header value is a duplicate")
	}
}

// InboundU11: the HTML converter drops the script and the style, gives a line
// break for a block element, and decodes the entities.
func TestInboundU11_HTML(t *testing.T) {
	m := goodEmail()
	m.HTML = strp(`<p>Hi</p><script>x()</script><style>a{}</style><div>A &amp; B</div>`)
	body, truncated := domain.InboundBody(m)
	if body != "Hi\nA & B" || truncated {
		t.Fatalf("body = %q, truncated = %v", body, truncated)
	}
	if strings.Contains(body, "x()") || strings.Contains(body, "a{}") {
		t.Fatalf("the body has script or style text: %q", body)
	}
	m.HTML = strp(`<div>one<br>two <b>bold</b> <i>it</i></div><script>y(</b>)</script><noscript>n()</noscript>after`)
	body, _ = domain.InboundBody(m)
	if body != "one\ntwo bold it\nafter" {
		t.Fatalf("body = %q", body)
	}
	// The text part wins over the HTML part. A HTML truncation flag counts only
	// if the body comes from the HTML.
	m.Text, m.HTMLTruncated = strp("plain"), true
	if body, truncated = domain.InboundBody(m); body != "plain" || truncated {
		t.Fatalf("body = %q, truncated = %v", body, truncated)
	}
	m.Text = nil
	if _, truncated = domain.InboundBody(m); !truncated {
		t.Fatal("the HTML truncation flag must carry over")
	}
}

// InboundU12: the body limit, the truncation flag, and the empty body.
func TestInboundU12_Body(t *testing.T) {
	m := goodEmail()
	m.Text = strp(strings.Repeat("é", 300000))
	body, truncated := domain.InboundBody(m)
	if utf8.RuneCountInString(body) != domain.MaxInboundBodyLength || !truncated {
		t.Fatalf("length = %d, truncated = %v", utf8.RuneCountInString(body), truncated)
	}
	m.Text, m.TextTruncated = strp("short"), true
	if body, truncated = domain.InboundBody(m); body != "short" || !truncated {
		t.Fatalf("body = %q, truncated = %v", body, truncated)
	}
	m = goodEmail()
	if body, truncated = domain.InboundBody(m); body != domain.NoText || truncated {
		t.Fatalf("body = %q, truncated = %v, want %q", body, truncated, domain.NoText)
	}
	m.Text = strp("  \n ")
	if body, _ = domain.InboundBody(m); body != domain.NoText {
		t.Fatalf("body = %q, want %q", body, domain.NoText)
	}
	// The body has no NUL and no other control character, and its line breaks
	// are line feeds.
	m.Text = strp("a\x00b\r\nc\rd\x1b[0me\tf")
	if body, _ = domain.InboundBody(m); body != "ab\nc\nd[0me\tf" {
		t.Fatalf("body = %q", body)
	}
	m.Text = strp("bad \xff byte")
	if body, _ = domain.InboundBody(m); !utf8.ValidString(body) {
		t.Fatalf("body = %q is not valid UTF-8", body)
	}
}

// InboundU16: the values of D4 and D8.
func TestInboundU16_Values(t *testing.T) {
	long := strings.Repeat("ö", 300)
	if got := domain.InboundCustomerName(domain.InboundAddress{Address: "ada@customer.test", Name: long}); utf8.RuneCountInString(got) != 200 {
		t.Fatalf("name length = %d, want 200", utf8.RuneCountInString(got))
	}
	if got := domain.InboundCustomerName(domain.InboundAddress{Address: "ada.l@customer.test", Name: "   "}); got != "ada.l" {
		t.Fatalf("name = %q, want the local part", got)
	}
	if got := domain.InboundCustomerName(domain.InboundAddress{Address: "ada@customer.test", Name: "Bad\x00Name"}); strings.ContainsRune(got, 0) {
		t.Fatalf("name = %q has a control character", got)
	}
	if got := domain.InboundTicketSubject("   "); got != domain.NoSubject {
		t.Fatalf("subject = %q, want %q", got, domain.NoSubject)
	}
	if got := domain.InboundTicketSubject(strings.Repeat("s", 300)); len(got) != 200 {
		t.Fatalf("subject length = %d, want 200", len(got))
	}
	m := goodEmail()
	m.From = []domain.InboundAddress{{Address: "not an address"}}
	if got := policy.Screen(m); got != domain.OutcomeIgnoredInvalidSender {
		t.Fatalf("outcome = %q, want %q", got, domain.OutcomeIgnoredInvalidSender)
	}
	m.From = []domain.InboundAddress{{Address: "Ada <ada@customer.test>"}}
	if got := policy.Screen(m); got != domain.OutcomeIgnoredInvalidSender {
		t.Fatalf("outcome with a display name = %q, want %q", got, domain.OutcomeIgnoredInvalidSender)
	}
	// The virus verdict drops the attachment metadata.
	m = goodEmail()
	m.Attachments = []domain.Attachment{{ContentType: "text/plain", SizeBytes: 3}}
	if got := domain.InboundAttachments(m); len(got) != 1 {
		t.Fatalf("attachments with virus pass = %v", got)
	}
	for _, v := range []domain.InboundVerdict{domain.VerdictGray, domain.VerdictUnavailable} {
		m.Verdicts.Virus = v
		if got := domain.InboundAttachments(m); len(got) != 0 || got == nil {
			t.Fatalf("attachments with virus %s = %#v, want an empty list", v, got)
		}
	}
}

// InboundU17: the order of D6 on the tickets of one customer. The lookup
// functions give the tickets of the sender customer only, so a header value of
// another customer does not match and the next value is used.
func TestInboundU17_CustomerScope(t *testing.T) {
	// The first value matches only a ticket of another customer: the lookup of
	// the sender gives no result for it.
	h, n := lookups(map[string]string{"later@x": "ticket-own"}, map[int64]string{9: "ticket-by-number"})
	keys := domain.ThreadKeys("<other-customer@x>", []string{"<later@x>"})
	id, ok, err := domain.FindThread(keys, 9, true, h, n)
	if err != nil || !ok || id != "ticket-own" {
		t.Fatalf("thread = %q, %v, %v, want ticket-own", id, ok, err)
	}
	// With no header match, the subject token is used.
	id, ok, _ = domain.FindThread([]string{"<none@x>"}, 9, true, h, n)
	if !ok || id != "ticket-by-number" {
		t.Fatalf("thread = %q, %v, want ticket-by-number", id, ok)
	}
	// With nothing, there is no match.
	if _, ok, _ = domain.FindThread([]string{"<none@x>"}, 0, false, h, n); ok {
		t.Fatal("a message with no match must not get a ticket")
	}
	// An error of a lookup stops the search.
	boom := errors.New("boom")
	_, _, err = domain.FindThread([]string{"<a@x>"}, 1, true,
		func(string) (string, bool, error) { return "", false, boom },
		func(int64) (string, bool, error) { return "", false, nil })
	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want boom", err)
	}
}

// InboundU4 (R5): a From header with a second domain is not verified, whatever
// the DMARC verdict says. The same domain, in any case, stays verified.
func TestInboundU4_VerifiedFromDomains(t *testing.T) {
	m := goodEmail()
	if !m.SenderVerified() {
		t.Fatal("one mailbox with DMARC pass must be verified")
	}
	m.From = append(m.From, domain.InboundAddress{Address: "other@CUSTOMER.test"})
	if !m.SenderVerified() {
		t.Fatal("2 mailboxes of one domain with DMARC pass must be verified")
	}
	m.From = append(m.From, domain.InboundAddress{Address: "attacker@attacker.test"})
	if m.SenderVerified() {
		t.Fatal("a mailbox of another domain must make the sender not verified")
	}
	m = goodEmail()
	m.Verdicts.DMARC = domain.VerdictGray
	if m.SenderVerified() {
		t.Fatal("DMARC gray must not be verified")
	}
	if (domain.InboundEmail{Verdicts: m.Verdicts}).SenderVerified() {
		t.Fatal("no From mailbox must not be verified")
	}
}

// InboundU11 (R10): an HTML part with a head that has no end tag keeps its text.
func TestInboundU11_HeadNotClosed(t *testing.T) {
	for _, src := range []string{`<head><p>Hello</p>`, `<head><title>x</title><body><p>Hello</p>`} {
		if got := domain.HTMLToText(src); !strings.Contains(got, "Hello") || strings.Contains(got, "x\n") && strings.HasPrefix(got, "x") {
			t.Errorf("HTMLToText(%q) = %q", src, got)
		}
	}
	if got := domain.HTMLToText(`<head><title>Secret title</title></head><p>Hello</p>`); got != "Hello" {
		t.Errorf("title text must stay out of the body: %q", got)
	}
}
