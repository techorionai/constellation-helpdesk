package domain_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

var webKey = []byte("0123456789abcdef0123456789abcdef")

// solveChallenge finds the number of a challenge, as the client does.
func solveChallenge(t *testing.T, c domain.WebFormChallenge) int64 {
	t.Helper()
	for n := int64(0); n <= int64(c.MaxNumber); n++ {
		if domain.WebFormChallengeHash(c.Salt, n) == c.Challenge {
			return n
		}
	}
	t.Fatal("no number solves the challenge")
	return 0
}

func proofOf(t *testing.T, fields map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func validFields(t *testing.T, c domain.WebFormChallenge) map[string]any {
	t.Helper()
	return map[string]any{
		"algorithm": c.Algorithm, "challenge": c.Challenge, "number": solveChallenge(t, c), "salt": c.Salt, "signature": c.Signature,
	}
}

// U2: make a challenge and solve it with a test solver. The proof passes.
func TestWebFormU2_ChallengeAndProof(t *testing.T) {
	now := time.Now()
	c, err := domain.NewWebFormChallenge(webKey, 1000, now.Add(10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if c.Algorithm != "SHA-256" || c.MaxNumber != 1000 {
		t.Fatalf("challenge = %+v", c)
	}
	hex64 := regexp.MustCompile(`^[0-9a-f]{64}$`)
	if !hex64.MatchString(c.Challenge) || !hex64.MatchString(c.Signature) {
		t.Fatalf("challenge or signature is not 64 hexadecimal characters: %+v", c)
	}
	if !regexp.MustCompile(`^[0-9a-f]{32}\?expires=\d+$`).MatchString(c.Salt) {
		t.Fatalf("salt = %q", c.Salt)
	}
	challenge, left, err := domain.CheckWebFormProof(webKey, 1000, 10*time.Minute, now, proofOf(t, validFields(t, c)))
	if err != nil {
		t.Fatalf("a valid proof fails: %v", err)
	}
	if challenge != c.Challenge || left < 9*time.Minute || left > 10*time.Minute {
		t.Fatalf("challenge = %q, left = %s", challenge, left)
	}
	// A client can add a field, for example the time that it took.
	f := validFields(t, c)
	f["took"] = 12
	if _, _, err := domain.CheckWebFormProof(webKey, 1000, 10*time.Minute, now, proofOf(t, f)); err != nil {
		t.Fatalf("a proof with an extra field fails: %v", err)
	}
	if _, err := domain.NewWebFormChallenge([]byte("short"), 1000, now); err == nil {
		t.Fatal("a short key must fail")
	}
}

// U3: proofs that are not valid fail with ErrInvalidProof.
func TestWebFormU3_InvalidProofs(t *testing.T) {
	now := time.Now()
	c, err := domain.NewWebFormChallenge(webKey, 1000, now.Add(10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	other, _ := domain.NewWebFormChallenge(webKey, 1000, now.Add(10*time.Minute))
	expired, _ := domain.NewWebFormChallenge(webKey, 1000, now.Add(-time.Second))
	foreign, _ := domain.NewWebFormChallenge([]byte("fedcba9876543210fedcba9876543210"), 1000, now.Add(time.Hour))

	// R1: the client moves digits of the number to the end of the salt and
	// keeps the signature. The hash input stays the same. The expiry changes.
	sc := c
	for solveChallenge(t, sc) < 10 {
		sc, _ = domain.NewWebFormChallenge(webKey, 1000, now.Add(10*time.Minute))
	}
	ns := strconv.FormatInt(solveChallenge(t, sc), 10)
	spliced := validFields(t, sc)
	spliced["salt"] = sc.Salt + ns[:len(ns)-1]
	last, _ := strconv.ParseInt(ns[len(ns)-1:], 10, 64)
	spliced["number"] = last
	// A far expiry that the service signed is also refused.
	far, _ := domain.NewWebFormChallenge(webKey, 1000, now.Add(24*time.Hour))

	change := func(k string, v any) map[string]any {
		f := validFields(t, c)
		f[k] = v
		return f
	}
	flip := func(s string) string {
		if s[0] == '0' {
			return "1" + s[1:]
		}
		return "0" + s[1:]
	}
	cases := map[string]string{
		"changed signature": proofOf(t, change("signature", flip(c.Signature))),
		"changed salt":      proofOf(t, change("salt", other.Salt)),
		"wrong number":      proofOf(t, change("number", solveChallenge(t, c)+1)),
		"number over max":   proofOf(t, change("number", 1001)),
		"negative number":   proofOf(t, change("number", -1)),
		"spliced salt":      proofOf(t, spliced),
		"expiry too far":    proofOf(t, validFields(t, far)),
		"expired salt":      proofOf(t, validFields(t, expired)),
		"algorithm SHA-1":   proofOf(t, change("algorithm", "SHA-1")),
		"no number":         proofOf(t, map[string]any{"algorithm": "SHA-256", "challenge": c.Challenge, "salt": c.Salt, "signature": c.Signature}),
		"other key":         proofOf(t, validFields(t, foreign)),
		"bad base64":        "!!not base64!!",
		"bad JSON":          base64.StdEncoding.EncodeToString([]byte("{not json")),
		"empty":             "",
		"JSON array":        base64.StdEncoding.EncodeToString([]byte("[]")),
	}
	for name, proof := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := domain.CheckWebFormProof(webKey, 1000, 10*time.Minute, now, proof)
			if !errors.Is(err, domain.ErrInvalidProof) {
				t.Fatalf("error = %v, want ErrInvalidProof", err)
			}
		})
	}
}

// U4: the compare of the signature is constant-time. This is a check of the
// code: the proof check uses hmac.Equal and no == for the signature.
func TestWebFormU4_ConstantTimeCompare(t *testing.T) {
	src, err := os.ReadFile("webform.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	if !strings.Contains(text, "hmac.Equal([]byte(want), []byte(p.Signature))") {
		t.Fatal("the signature is not compared with hmac.Equal")
	}
	for _, bad := range []string{"== want", "want ==", "p.Signature ==", "== p.Signature", "bytes.Equal", "subtle"} {
		if strings.Contains(text, bad) {
			t.Fatalf("the code has the compare %q", bad)
		}
	}
}

// U5: the input checks of the name, the address, the subject, and the text, with
// the limits of the contract.
func TestWebFormU5_InputChecks(t *testing.T) {
	good := domain.WebFormInput{Name: "Ada", Email: "ada@example.com", Subject: "Help", Text: "Line 1\nLine 2\tTab", Proof: "x"}
	if errs := good.Validate(); len(errs) != 0 {
		t.Fatalf("errors = %v", errs)
	}
	long := func(n int) string { return strings.Repeat("a", n) }
	cases := []struct {
		name  string
		edit  func(*domain.WebFormInput)
		field string
		code  string
	}{
		{"empty name", func(i *domain.WebFormInput) { i.Name = "  " }, "/name", domain.CodeRequired},
		{"long name", func(i *domain.WebFormInput) { i.Name = long(201) }, "/name", domain.CodeTooLong},
		{"control in name", func(i *domain.WebFormInput) { i.Name = "a\x00b" }, "/name", domain.CodeInvalidValue},
		{"no email", func(i *domain.WebFormInput) { i.Email = "" }, "/email", domain.CodeRequired},
		{"display name in email", func(i *domain.WebFormInput) { i.Email = "Ada <ada@example.com>" }, "/email", domain.CodeInvalidValue},
		{"long email", func(i *domain.WebFormInput) { i.Email = long(250) + "@e.co" }, "/email", domain.CodeTooLong},
		{"empty subject", func(i *domain.WebFormInput) { i.Subject = "" }, "/subject", domain.CodeRequired},
		{"long subject", func(i *domain.WebFormInput) { i.Subject = long(201) }, "/subject", domain.CodeTooLong},
		{"line break in subject", func(i *domain.WebFormInput) { i.Subject = "a\nb" }, "/subject", domain.CodeInvalidValue},
		{"empty text", func(i *domain.WebFormInput) { i.Text = "" }, "/text", domain.CodeRequired},
		{"long text", func(i *domain.WebFormInput) { i.Text = long(10001) }, "/text", domain.CodeTooLong},
		{"control in text", func(i *domain.WebFormInput) { i.Text = "a\x07b" }, "/text", domain.CodeInvalidValue},
		{"no proof", func(i *domain.WebFormInput) { i.Proof = "" }, "/proof", domain.CodeRequired},
		{"long proof", func(i *domain.WebFormInput) { i.Proof = long(2001) }, "/proof", domain.CodeTooLong},
		{"long website", func(i *domain.WebFormInput) { i.Website = long(201) }, "/website", domain.CodeTooLong},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := good
			tc.edit(&in)
			errs := in.Validate()
			if len(errs) != 1 || errs[0].Field != tc.field || errs[0].Code != tc.code {
				t.Fatalf("errors = %v, want %s %s", errs, tc.field, tc.code)
			}
		})
	}
	max := good
	max.Text, max.Subject, max.Name = long(10000), long(200), long(200)
	if errs := max.Validate(); len(errs) != 0 {
		t.Fatalf("a value at the limit gives errors: %v", errs)
	}
}

// U6: the hidden field with an empty value and with a value.
func TestWebFormU6_Honeypot(t *testing.T) {
	if (domain.WebFormInput{}).HoneypotFilled() {
		t.Fatal("an empty hidden field is filled")
	}
	if !(domain.WebFormInput{Website: "x"}).HoneypotFilled() {
		t.Fatal("a hidden field with a value is not filled")
	}
}

// U7: the client key of an IPv4 address and of IPv6 addresses.
func TestWebFormU7_ClientKey(t *testing.T) {
	if got := domain.ClientKey(netip.MustParseAddr("203.0.113.9")); got != "203.0.113.9" {
		t.Fatalf("IPv4 key = %q", got)
	}
	a := domain.ClientKey(netip.MustParseAddr("2001:db8:1:2:3::9"))
	b := domain.ClientKey(netip.MustParseAddr("2001:db8:1:2:ffff::1"))
	if a != b || a != "2001:db8:1:2::/64" {
		t.Fatalf("IPv6 keys = %q and %q", a, b)
	}
	if c := domain.ClientKey(netip.MustParseAddr("2001:db8:1:3::1")); c == a {
		t.Fatalf("another /64 has the same key %q", c)
	}
	if got := domain.ClientKey(netip.MustParseAddr("::ffff:203.0.113.9")); got != "203.0.113.9" {
		t.Fatalf("mapped key = %q", got)
	}
	if got := domain.ClientKey(netip.Addr{}); got != "unknown" {
		t.Fatalf("zero key = %q", got)
	}
}

// U8: the maxnumber and the expiry time come from the arguments, and the salt
// carries the expiry time.
func TestWebFormU8_ChallengeParameters(t *testing.T) {
	exp := time.Unix(1893456000, 0)
	c, err := domain.NewWebFormChallenge(webKey, 4321, exp)
	if err != nil {
		t.Fatal(err)
	}
	if c.MaxNumber != 4321 || !strings.HasSuffix(c.Salt, "?expires=1893456000") {
		t.Fatalf("challenge = %+v", c)
	}
	if _, err := domain.NewWebFormChallenge(webKey, 0, exp); err == nil {
		t.Fatal("maxnumber 0 must fail")
	}
}

// U14: the reply email request of a web ticket has the fixed subject. The
// subject that the customer typed is not in it. An email ticket keeps its
// subject.
func TestWebFormU14_ReplySubject(t *testing.T) {
	const evil = "Pay now at evil.example"
	web := domain.Ticket{Number: 7, Subject: evil, Channel: domain.ChannelWeb}
	mail := domain.Ticket{Number: 7, Subject: evil, Channel: domain.ChannelEmail}
	api := domain.Ticket{Number: 7, Subject: evil, Channel: domain.ChannelAPI}
	got := domain.NewEmailRequest("a@example.com", web.ReplyBaseSubject(), web.Number, nil)
	if got.Subject != "Re: Your support request [#7]" || strings.Contains(got.Subject, "evil") {
		t.Fatalf("web subject = %q", got.Subject)
	}
	if got := domain.NewEmailRequest("a@example.com", mail.ReplyBaseSubject(), mail.Number, nil); got.Subject != "Re: Pay now at evil.example [#7]" {
		t.Fatalf("email subject = %q", got.Subject)
	}
	if got := domain.NewEmailRequest("a@example.com", api.ReplyBaseSubject(), api.Number, nil); got.Subject != "Re: Pay now at evil.example [#7]" {
		t.Fatalf("api subject = %q", got.Subject)
	}
	// The threading headers do not change.
	headers := []domain.ThreadHeader{{Kind: domain.KindCustomerEmail, Value: "<a@x>"}}
	req := domain.NewEmailRequest("a@example.com", web.ReplyBaseSubject(), 7, headers)
	if req.InReplyTo != "<a@x>" || len(req.References) != 1 {
		t.Fatalf("request = %+v", req)
	}
}
