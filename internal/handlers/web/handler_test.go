package webui_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	webui "github.com/techorionai/constellation-helpdesk/internal/handlers/web"
)

const issuer = "https://id.example.com"

func files() fstest.MapFS {
	return fstest.MapFS{
		"index.html":           {Data: []byte("<html>app</html>")},
		"color-scheme.js":      {Data: []byte("var a=1;")},
		"assets/app-abc123.js": {Data: []byte("var b=2;")},
	}
}

type result struct {
	StatusCode int
	Header     http.Header
	Body       string
}

func do(h http.Handler, method, target string) result {
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), method, target, nil)
	h.ServeHTTP(rec, req)
	return result{StatusCode: rec.Code, Header: rec.Header(), Body: rec.Body.String()}
}

func newHandler(t *testing.T, withFiles bool, iss string) http.Handler {
	t.Helper()
	var h *webui.Handler
	var err error
	if withFiles {
		h, err = webui.New(files(), iss, "helpdesk-ui", "")
	} else {
		h, err = webui.New(nil, iss, "helpdesk-ui", "")
	}
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// U1
func TestU1_Index(t *testing.T) {
	r := do(newHandler(t, true, issuer), "GET", "/")
	if r.StatusCode != 200 || r.Body != "<html>app</html>" {
		t.Fatalf("status %d", r.StatusCode)
	}
	if r.Header.Get("Content-Type") != "text/html; charset=utf-8" || r.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("headers %v", r.Header)
	}
}

// U2
func TestU2_AppRoutes(t *testing.T) {
	h := newHandler(t, true, issuer)
	for _, p := range []string{
		"/tickets/0190f0e0-0000-7000-8000-000000000001",
		"/customers/0190f0e0-0000-7000-8000-000000000002",
		"/auth/callback?code=x&state=y",
		"/tickets",
	} {
		r := do(h, "GET", p)
		if r.StatusCode != 200 || r.Body != "<html>app</html>" {
			t.Fatalf("%s: status %d", p, r.StatusCode)
		}
	}
}

// U3
func TestU3_Asset(t *testing.T) {
	r := do(newHandler(t, true, issuer), "GET", "/assets/app-abc123.js")
	if r.StatusCode != 200 {
		t.Fatalf("status %d", r.StatusCode)
	}
	if ct := r.Header.Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("content type %q", ct)
	}
	if r.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("cache %q", r.Header.Get("Cache-Control"))
	}
}

// U4
func TestU4_MissingFile(t *testing.T) {
	h := newHandler(t, true, issuer)
	for _, p := range []string{"/assets/missing.js", "/missing.css", "/assets/x"} {
		r := do(h, "GET", p)
		b := r.Body
		if r.StatusCode != 404 || strings.Contains(b, "<html>") || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/plain") {
			t.Fatalf("%s: status %d body %q", p, r.StatusCode, b)
		}
	}
}

// U5
func TestU5_RootFile(t *testing.T) {
	r := do(newHandler(t, true, issuer), "GET", "/color-scheme.js")
	if b := r.Body; r.StatusCode != 200 || b != "var a=1;" || r.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("status %d headers %v", r.StatusCode, r.Header)
	}
}

// U6
func TestU6_Methods(t *testing.T) {
	h := newHandler(t, true, issuer)
	for _, c := range [][2]string{{"POST", "/"}, {"PUT", "/tickets"}, {"DELETE", "/assets/a.js"}} {
		r := do(h, c[0], c[1])
		if r.StatusCode != 405 || r.Header.Get("Allow") != "GET, HEAD" {
			t.Fatalf("%v: status %d allow %q", c, r.StatusCode, r.Header.Get("Allow"))
		}
	}
}

// U7
func TestU7_Head(t *testing.T) {
	r := do(newHandler(t, true, issuer), "HEAD", "/")
	if b := r.Body; r.StatusCode != 200 || b != "" || r.Header.Get("Cache-Control") != "no-cache" ||
		r.Header.Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("status %d headers %v", r.StatusCode, r.Header)
	}
}

// U8
func TestU8_ConfigJSON(t *testing.T) {
	r := do(newHandler(t, true, issuer), "GET", "/config.json")
	b := r.Body
	if r.StatusCode != 200 || r.Header.Get("Cache-Control") != "no-store" ||
		b != `{"issuer":"https://id.example.com","clientId":"helpdesk-ui"}` {
		t.Fatalf("status %d body %q", r.StatusCode, b)
	}
}

// U9
func TestU9_SecurityHeaders(t *testing.T) {
	h := newHandler(t, true, issuer)
	wantCSP := "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
		"connect-src 'self' https://id.example.com; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
	for _, c := range [][2]string{
		{"GET", "/"}, {"GET", "/tickets"}, {"GET", "/assets/app-abc123.js"}, {"GET", "/assets/missing.js"},
		{"GET", "/color-scheme.js"}, {"POST", "/"}, {"HEAD", "/"}, {"GET", "/config.json"},
	} {
		r := do(h, c[0], c[1])
		if r.Header.Get("Content-Security-Policy") != wantCSP ||
			r.Header.Get("X-Content-Type-Options") != "nosniff" ||
			r.Header.Get("Referrer-Policy") != "no-referrer" ||
			r.Header.Get("Cross-Origin-Opener-Policy") != "same-origin" {
			t.Fatalf("%v: headers %v", c, r.Header)
		}
	}
}

// U10
func TestU10_IssuerOrigin(t *testing.T) {
	r := do(newHandler(t, true, "https://id.example.com:8443/"), "GET", "/")
	if csp := r.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "connect-src 'self' https://id.example.com:8443;") {
		t.Fatalf("csp %q", csp)
	}
}

// U11
func TestU11_NilFS(t *testing.T) {
	h := newHandler(t, false, issuer)
	for _, p := range []string{"/", "/tickets"} {
		r := do(h, "GET", p)
		if b := r.Body; r.StatusCode != 404 || !strings.Contains(b, webui.NotInBuildText) {
			t.Fatalf("%s: status %d body %q", p, r.StatusCode, b)
		}
	}
	if r := do(h, "GET", "/config.json"); r.StatusCode != 200 {
		t.Fatalf("config status %d", r.StatusCode)
	}
}

// U12
func TestU12_NoListNoEscape(t *testing.T) {
	h := newHandler(t, true, issuer)
	for _, p := range []string{"/assets/", "/assets/../index.html", "/assets", "//index.html", "/index.html/"} {
		r := do(h, "GET", p)
		b := r.Body
		if strings.Contains(b, "app-abc123") {
			t.Fatalf("%s: folder list %q", p, b)
		}
		if p == "/assets/../index.html" && (r.StatusCode != 404 || strings.Contains(b, "<html>")) {
			t.Fatalf("%s: status %d body %q", p, r.StatusCode, b)
		}
	}
}

// U25
func TestU25_WellKnown(t *testing.T) {
	h := newHandler(t, true, issuer)
	for _, p := range []string{"/.well-known/oauth-authorization-server", "/.well-known/oauth-protected-resource", "/.well-known/x/y"} {
		r := do(h, "GET", p)
		b := r.Body
		if r.StatusCode != 404 || strings.Contains(b, "<html>") || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/plain") {
			t.Fatalf("%s: status %d body %q", p, r.StatusCode, b)
		}
	}
}

func TestNewRejectsBadIssuer(t *testing.T) {
	if _, err := webui.New(files(), "ftp://id.example.com", "c", ""); err == nil {
		t.Fatal("no error")
	}
}

// U16: the meta element of the organization name is only in the index for the
// public page paths.
func TestU16_OrgNameMeta(t *testing.T) {
	const name = `Acme <b> "x"`
	idx := "<html><head><title>a</title></head><body>app</body></html>"
	fsys := fstest.MapFS{"index.html": {Data: []byte(idx)}}
	h, err := webui.New(fsys, issuer, "helpdesk-ui", name)
	if err != nil {
		t.Fatal(err)
	}
	want := `<meta name="helpdesk-org-name" content="Acme &lt;b&gt; &#34;x&#34;"></head>`
	for _, p := range []string{"/support", "/support/"} {
		r := do(h, "GET", p)
		if strings.Count(r.Body, "helpdesk-org-name") != 1 || !strings.Contains(r.Body, want) {
			t.Fatalf("%s: body = %q", p, r.Body)
		}
	}
	for _, p := range []string{"/", "/tickets/1", "/index.html"} {
		if r := do(h, "GET", p); r.Body != idx {
			t.Fatalf("%s: body = %q, want the original index", p, r.Body)
		}
	}
	noHead := fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}}
	h2, err := webui.New(noHead, issuer, "helpdesk-ui", name)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/support", "/support/", "/"} {
		if r := do(h2, "GET", p); r.Body != "<html>app</html>" {
			t.Fatalf("%s: body = %q", p, r.Body)
		}
	}
}
