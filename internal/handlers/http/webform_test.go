package httpapi_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/techorionai/constellation-platform-go/clientinfo"
	platformmock "github.com/techorionai/constellation-platform-go/resources/test/mock"

	"github.com/techorionai/constellation-helpdesk/api/openapi"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	httpapi "github.com/techorionai/constellation-helpdesk/internal/handlers/http"
)

const (
	challengesPath  = "/v1/public/web-form/challenges"
	submissionsPath = "/v1/public/web-form/submissions"
)

// fakeWebForm is a use case that a test controls.
type fakeWebForm struct {
	limitChallenge error
	limitSubmit    error
	submit         error
	submitted      []domain.WebFormInput
	invalid        int
}

func (f *fakeWebForm) LimitChallenge(context.Context, netip.Addr) error { return f.limitChallenge }
func (f *fakeWebForm) LimitSubmit(context.Context, netip.Addr) error    { return f.limitSubmit }
func (f *fakeWebForm) NewChallenge(context.Context) (domain.WebFormChallenge, error) {
	return domain.WebFormChallenge{Algorithm: "SHA-256", Challenge: strings.Repeat("a", 64), MaxNumber: 1000, Salt: "s?expires=1", Signature: strings.Repeat("b", 64)}, nil
}
func (f *fakeWebForm) Submit(_ context.Context, in domain.WebFormInput) error {
	f.submitted = append(f.submitted, in)
	return f.submit
}
func (f *fakeWebForm) CountInvalid(context.Context) { f.invalid++ }

func webHandler(t *testing.T, svc httpapi.WebFormService, enabled bool, origins ...string) http.Handler {
	t.Helper()
	table, err := httpapi.NewScopeTable(openapi.Spec)
	if err != nil {
		t.Fatal(err)
	}
	return httpapi.New(httpapi.Deps{
		Verifier: &platformmock.Verifier{}, Scopes: table, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		WebForm: svc, WebFormEnabled: enabled, WebFormOrigins: origins,
	}).Handler()
}

func webRequest(method, path, contentType, body string, headers ...string) *http.Request {
	req := httptest.NewRequestWithContext(clientinfo.ContextWith(context.Background(), clientinfo.Info{IP: netip.MustParseAddr("203.0.113.9")}),
		method, path, bytes.NewBufferString(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	return req
}

const validBody = `{"name":"Ada","email":"ada@example.com","subject":"Help","text":"Text","proof":"abc"}`

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// U1: the scope table has the 2 public operations as public, and the start
// fails for a third operation with x-public-operation, for an operation with
// x-public-operation and x-required-scopes, and for an operation with
// x-public-operation and a security requirement.
func TestWebFormU1_PublicOperations(t *testing.T) {
	if _, err := httpapi.NewScopeTable(openapi.Spec); err != nil {
		t.Fatalf("the embedded spec: %v", err)
	}
	table, _ := httpapi.NewScopeTable(openapi.Spec)
	for pattern := range table {
		if strings.Contains(pattern, "/v1/public/") {
			t.Errorf("the scope table has the public route %q", pattern)
		}
	}
	const head = "paths:\n"
	public := func(id, extra string) string {
		return head + "  /v1/public/web-form/" + id + ":\n    post:\n      operationId: " + id + "\n      x-public-operation: true\n" + extra
	}
	ok := public("WebForm_submit", "      security:\n        - {}\n")
	if _, err := httpapi.NewScopeTable([]byte(ok)); err != nil {
		t.Fatalf("a known public operation fails: %v", err)
	}
	bad := map[string]string{
		"third operation":      public("WebForm_other", ""),
		"required scopes":      public("WebForm_submit", "      x-required-scopes:\n        - helpdesk:ticket:read\n"),
		"security requirement": public("WebForm_submit", "      security:\n        - BearerAuth: []\n"),
		"outside the prefix":   head + "  /v1/tickets:\n    post:\n      operationId: WebForm_submit\n      x-public-operation: true\n",
	}
	for name, spec := range bad {
		t.Run(name, func(t *testing.T) {
			_, err := httpapi.NewScopeTable([]byte(spec))
			if err == nil || !strings.Contains(err.Error(), "WebForm_") {
				t.Fatalf("error = %v, want an error that names the operation", err)
			}
		})
	}
}

// U9: CORS. A preflight from an allowed origin, from another origin, and a
// preflight to /v1/tickets.
func TestWebFormU9_CORS(t *testing.T) {
	h := webHandler(t, &fakeWebForm{}, true, "https://shop.example.com")
	pre := func(path, origin string) *httptest.ResponseRecorder {
		return serve(h, webRequest(http.MethodOptions, path, "", "", "Origin", origin,
			"Access-Control-Request-Method", "POST", "Access-Control-Request-Headers", "content-type"))
	}
	for _, path := range []string{challengesPath, submissionsPath} {
		rec := pre(path, "https://shop.example.com")
		want := map[string]string{
			"Access-Control-Allow-Origin": "https://shop.example.com", "Access-Control-Allow-Methods": "POST",
			"Access-Control-Allow-Headers": "Content-Type", "Access-Control-Max-Age": "600",
		}
		for k, v := range want {
			if got := rec.Header().Get(k); got != v {
				t.Errorf("%s: %s = %q, want %q", path, k, got, v)
			}
		}
		if !strings.Contains(rec.Header().Get("Vary"), "Origin") {
			t.Errorf("%s: Vary = %q", path, rec.Header().Get("Vary"))
		}
		if rec.Header().Get("Access-Control-Allow-Credentials") != "" {
			t.Errorf("%s: the preflight allows credentials", path)
		}
		other := pre(path, "https://evil.example.com")
		for k := range other.Header() {
			if strings.HasPrefix(k, "Access-Control-") {
				t.Errorf("%s: another origin gets the header %s", path, k)
			}
		}
	}
	// The actual response has the origin header for an allowed origin.
	rec := serve(h, webRequest(http.MethodPost, challengesPath, "", "", "Origin", "https://shop.example.com"))
	if rec.Code != http.StatusOK || rec.Header().Get("Access-Control-Allow-Origin") != "https://shop.example.com" {
		t.Fatalf("status = %d, origin = %q", rec.Code, rec.Header().Get("Access-Control-Allow-Origin"))
	}
	// A preflight to another route gets no CORS header.
	rec = pre("/v1/tickets", "https://shop.example.com")
	for k := range rec.Header() {
		if strings.HasPrefix(k, "Access-Control-") {
			t.Errorf("/v1/tickets has the header %s", k)
		}
	}
	// With no allowed origin, no CORS header at all.
	none := webHandler(t, &fakeWebForm{}, true)
	rec = serve(none, webRequest(http.MethodOptions, submissionsPath, "", "", "Origin", "https://shop.example.com"))
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("origin header with no allowed origin")
	}
}

// U10: a body of 64 KiB plus 1 byte, the content type text/plain, and an unknown
// field.
func TestWebFormU10_BodyChecks(t *testing.T) {
	svc := &fakeWebForm{}
	h := webHandler(t, svc, true)
	big := `{"name":"` + strings.Repeat("a", httpapi.WebFormMaxBodyBytes) + `"}`
	if len(big) <= httpapi.WebFormMaxBodyBytes {
		t.Fatal("the test body is too small")
	}
	rec := serve(h, webRequest(http.MethodPost, submissionsPath, "application/json", big))
	if rec.Code != http.StatusRequestEntityTooLarge || code(t, rec) != "content_too_large" {
		t.Fatalf("big body: status = %d, body = %s", rec.Code, rec.Body)
	}
	// A body with no Content-Length (chunked) over the limit also gives 413.
	req := webRequest(http.MethodPost, submissionsPath, "application/json", big)
	req.ContentLength = -1
	if rec = serve(h, req); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("chunked big body: status = %d", rec.Code)
	}
	if rec = serve(h, webRequest(http.MethodPost, submissionsPath, "text/plain", validBody)); rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain: status = %d", rec.Code)
	}
	if rec = serve(h, webRequest(http.MethodPost, submissionsPath, "", validBody)); rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("no content type: status = %d", rec.Code)
	}
	cases := map[string]string{
		"unknown field":   `{"name":"Ada","email":"ada@example.com","subject":"S","text":"T","proof":"p","extra":1}`,
		"duplicate key":   `{"name":"Ada","name":"Bob","email":"ada@example.com","subject":"S","text":"T","proof":"p"}`,
		"not an object":   `[]`,
		"not JSON":        `{`,
		"wrong type":      `{"name":1}`,
		"data after":      validBody + `{}`,
		"missing fields":  `{}`,
		"too long text":   `{"name":"Ada","email":"ada@example.com","subject":"S","text":"` + strings.Repeat("a", 10001) + `","proof":"p"}`,
		"address of name": `{"name":"Ada","email":"Ada <ada@example.com>","subject":"S","text":"T","proof":"p"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec := serve(h, webRequest(http.MethodPost, submissionsPath, "application/json", body))
			if rec.Code != http.StatusUnprocessableEntity || code(t, rec) != "validation_failed" {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
			}
		})
	}
	if len(svc.submitted) != 0 {
		t.Fatalf("the command ran %d times for a request that is not valid", len(svc.submitted))
	}
	if svc.invalid != len(cases) {
		t.Fatalf("invalid count = %d, want %d", svc.invalid, len(cases))
	}
	// A valid request with a charset in the content type passes.
	if rec = serve(h, webRequest(http.MethodPost, submissionsPath, "application/json; charset=utf-8", validBody)); rec.Code != http.StatusAccepted {
		t.Fatalf("valid body: status = %d, body = %s", rec.Code, rec.Body)
	}
}

// U13: the headers of each response of the 2 operations.
func TestWebFormU13_Headers(t *testing.T) {
	problem := func(status int, code string) error { return apperrors.NewProblem(status, code, "x") }
	unavailable := apperrors.NewUnavailable()
	check := func(t *testing.T, label string, rec *httptest.ResponseRecorder, status int) {
		t.Helper()
		if rec.Code != status {
			t.Fatalf("%s: status = %d, want %d, body = %s", label, rec.Code, status, rec.Body)
		}
		for k, v := range map[string]string{"Cache-Control": "no-store", "Pragma": "no-cache", "X-Content-Type-Options": "nosniff"} {
			if got := rec.Header().Get(k); got != v {
				t.Errorf("%s: %s = %q, want %q", label, k, got, v)
			}
		}
	}
	ok := webHandler(t, &fakeWebForm{}, true, "https://shop.example.com")
	check(t, "200", serve(ok, webRequest(http.MethodPost, challengesPath, "", "")), http.StatusOK)
	check(t, "202", serve(ok, webRequest(http.MethodPost, submissionsPath, "application/json", validBody)), http.StatusAccepted)
	check(t, "preflight", serve(ok, webRequest(http.MethodOptions, submissionsPath, "", "", "Origin", "https://shop.example.com")), http.StatusNoContent)
	check(t, "413", serve(ok, webRequest(http.MethodPost, submissionsPath, "application/json", strings.Repeat("a", httpapi.WebFormMaxBodyBytes+1))), http.StatusRequestEntityTooLarge)
	check(t, "415", serve(ok, webRequest(http.MethodPost, submissionsPath, "text/plain", validBody)), http.StatusUnsupportedMediaType)
	check(t, "422", serve(ok, webRequest(http.MethodPost, submissionsPath, "application/json", `{}`)), http.StatusUnprocessableEntity)
	check(t, "405", serve(ok, webRequest(http.MethodGet, submissionsPath, "", "")), http.StatusMethodNotAllowed)
	off := webHandler(t, &fakeWebForm{}, false)
	check(t, "404 challenge", serve(off, webRequest(http.MethodPost, challengesPath, "", "")), http.StatusNotFound)
	check(t, "404 submit", serve(off, webRequest(http.MethodPost, submissionsPath, "application/json", validBody)), http.StatusNotFound)
	for _, tc := range []struct {
		name   string
		svc    *fakeWebForm
		status int
	}{
		{"429", &fakeWebForm{limitSubmit: problem(http.StatusTooManyRequests, "rate_limited")}, http.StatusTooManyRequests},
		{"503", &fakeWebForm{limitSubmit: unavailable}, http.StatusServiceUnavailable},
		{"500", &fakeWebForm{submit: errors.New("boom")}, http.StatusInternalServerError},
		{"422 proof", &fakeWebForm{submit: &apperrors.ValidationError{Code: "invalid_proof"}}, http.StatusUnprocessableEntity},
	} {
		h := webHandler(t, tc.svc, true)
		check(t, tc.name, serve(h, webRequest(http.MethodPost, submissionsPath, "application/json", validBody)), tc.status)
	}
	for _, tc := range []struct {
		name   string
		svc    *fakeWebForm
		status int
	}{
		{"429 challenge", &fakeWebForm{limitChallenge: problem(http.StatusTooManyRequests, "rate_limited")}, http.StatusTooManyRequests},
		{"503 challenge", &fakeWebForm{limitChallenge: unavailable}, http.StatusServiceUnavailable},
	} {
		check(t, tc.name, serve(webHandler(t, tc.svc, true), webRequest(http.MethodPost, challengesPath, "", "")), tc.status)
	}
	// A 429 with a retry time has Retry-After. The problem does not give the key.
	limited := apperrors.NewProblem(http.StatusTooManyRequests, "rate_limited", "Too many requests.")
	limited.RetryAfter = 3600 * 1e9
	rec := serve(webHandler(t, &fakeWebForm{limitSubmit: limited}, true), webRequest(http.MethodPost, submissionsPath, "application/json", validBody))
	if rec.Header().Get("Retry-After") != "3600" {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
}

// The public operations need no token, and the other /v1 routes keep the token
// check.
func TestWebFormPublicRouteOnly(t *testing.T) {
	h := webHandler(t, &fakeWebForm{}, true)
	// The verifier of the mock accepts nothing without a token.
	rec := serve(h, webRequest(http.MethodGet, "/v1/tickets", "", ""))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("/v1/tickets with no token: status = %d, want 401", rec.Code)
	}
	if rec = serve(h, webRequest(http.MethodPost, "/v1/public/other", "application/json", "{}")); rec.Code == http.StatusOK || rec.Code == http.StatusAccepted {
		t.Fatalf("an unknown public route works: status = %d", rec.Code)
	}
}
