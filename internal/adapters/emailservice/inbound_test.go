package emailservice_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/clients/email"

	"github.com/techorionai/constellation-helpdesk/internal/adapters/emailservice"
	"github.com/techorionai/constellation-helpdesk/internal/ports/inboundmail"
)

const inboundID = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e31"

func newInboundReader(t *testing.T, ts auth.TokenSource, h http.HandlerFunc) *emailservice.InboundReader {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := email.New(email.Config{URL: srv.URL, Timeout: 5 * time.Second, AllowInsecureHTTP: true}, ts,
		[]string{emailservice.ScopeInboundRead})
	if err != nil {
		t.Fatal(err)
	}
	return emailservice.NewInboundReader(c)
}

// InboundU13: the adapter maps each error of the read to an error of the port.
// The error text has the status and the code, and no address, no subject, and no
// text.
func TestInboundU13_Errors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		code   string
		want   error
	}{
		{"not found", http.StatusNotFound, "inbound_message_not_found", inboundmail.ErrNotFound},
		{"unavailable", http.StatusServiceUnavailable, "unavailable", inboundmail.ErrUnavailable},
		{"too many requests", http.StatusTooManyRequests, "rate_limited", inboundmail.ErrUnavailable},
		{"internal error", http.StatusInternalServerError, "internal_error", inboundmail.ErrUnavailable},
		{"unauthorized", http.StatusUnauthorized, "unauthorized", inboundmail.ErrDenied},
		{"forbidden", http.StatusForbidden, "forbidden", inboundmail.ErrDenied},
		{"rejected", http.StatusNotAcceptable, "not_acceptable", inboundmail.ErrRejected},
		{"invalid", http.StatusBadRequest, "invalid_parameter", inboundmail.ErrInvalid},
		{"conflict", http.StatusConflict, "conflict", inboundmail.ErrConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newInboundReader(t, tokens{}, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(`{"type":"about:blank","title":"x","status":` + strconv.Itoa(tc.status) + `,"code":"` + tc.code + `"}`))
			})
			_, err := r.Get(context.Background(), inboundID)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if strings.Contains(err.Error(), "@") {
				t.Errorf("the error text has an address: %v", err)
			}
		})
	}
	t.Run("token failure", func(t *testing.T) {
		r := newInboundReader(t, tokens{err: auth.ErrTokenUnavailable}, func(http.ResponseWriter, *http.Request) {})
		if _, err := r.Get(context.Background(), inboundID); !errors.Is(err, inboundmail.ErrDenied) {
			t.Fatalf("error = %v, want ErrDenied", err)
		}
	})
	t.Run("canceled", func(t *testing.T) {
		r := newInboundReader(t, tokens{}, func(w http.ResponseWriter, _ *http.Request) { time.Sleep(time.Second) })
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := r.Get(ctx, inboundID)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
		for _, other := range []error{inboundmail.ErrUnavailable, inboundmail.ErrDenied, inboundmail.ErrNotFound} {
			if errors.Is(err, other) {
				t.Errorf("a cancel must not map to %v", other)
			}
		}
	})
	t.Run("bad id", func(t *testing.T) {
		r := newInboundReader(t, tokens{}, func(http.ResponseWriter, *http.Request) { t.Error("the server was called") })
		if _, err := r.Get(context.Background(), "not-a-uuid"); !errors.Is(err, inboundmail.ErrInvalid) {
			t.Fatalf("error = %v, want ErrInvalid", err)
		}
	})
}

// The adapter converts a message of the contract.
func TestInboundGetConverts(t *testing.T) {
	body := `{"id":"` + inboundID + `","receivedAt":"2026-12-01T12:00:00Z","recipients":["support@example.test"],` +
		`"from":[{"address":"ada@customer.test","name":"Ada"}],"subject":"Help","messageIdHeader":"<m@x>","inReplyTo":"<p@x>",` +
		`"references":["<a@x>","<b@x>"],"autoSubmitted":false,"sizeBytes":100,"text":"Hello","textTruncated":true,` +
		`"htmlTruncated":false,"attachments":[{"index":0,"contentType":"text/plain","filename":"a.txt","sizeBytes":3,"inline":false}],` +
		`"verdicts":{"spam":"pass","virus":"gray","spf":"pass","dkim":"none","dmarc":"fail"}}`
	var gotPath string
	r := newInboundReader(t, tokens{}, func(w http.ResponseWriter, req *http.Request) {
		gotPath = req.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	})
	m, err := r.Get(context.Background(), inboundID)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/inbound-messages/"+inboundID {
		t.Fatalf("path = %q", gotPath)
	}
	if m.ID != inboundID || m.Subject != "Help" || m.MessageIDHeader != "<m@x>" || m.InReplyTo != "<p@x>" ||
		len(m.References) != 2 || m.From[0].Name != "Ada" || m.Text == nil || *m.Text != "Hello" || !m.TextTruncated ||
		m.HTML != nil || len(m.Attachments) != 1 || m.Attachments[0].ContentType != "text/plain" ||
		m.Verdicts.Virus != "gray" || m.Verdicts.DMARC != "fail" {
		t.Fatalf("message = %+v", m)
	}
}
