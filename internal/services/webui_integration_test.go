//go:build integration

package services_test

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

func uiFiles() fstest.MapFS {
	return fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}}
}

// I1: the UI handler serves app routes. /v1/ paths and /v1 go to the REST
// handler and keep its Problem 404 and its no-store header.
func TestWebUI_I1_Routes(t *testing.T) {
	srv := started(t, testserver.WithWebFS(uiFiles()))
	page := srv.Do(t, http.MethodGet, "/tickets", "", nil)
	if page.Status != 200 || string(page.Body) != "<html>app</html>" ||
		!strings.Contains(page.Header.Get("Content-Security-Policy"), "connect-src 'self' "+env.IssuerURL) {
		t.Fatalf("/tickets: status %d, headers %v", page.Status, page.Header)
	}
	agent := agentToken(t)
	for _, p := range []string{"/v1/unknown", "/v1"} {
		r := srv.Do(t, http.MethodGet, p, agent, nil)
		if r.Status != 404 || r.Header.Get("Cache-Control") != "no-store" ||
			!strings.Contains(r.Header.Get("Content-Type"), "json") || strings.Contains(string(r.Body), "<html>") {
			t.Fatalf("%s: status %d, headers %v, body %s", p, r.Status, r.Header, r.Body)
		}
	}
}

// I2: the API still needs a token.
func TestWebUI_I2_APIUnchanged(t *testing.T) {
	srv := started(t, testserver.WithWebFS(uiFiles()))
	r := srv.Do(t, http.MethodGet, "/v1/tickets", "", nil)
	if r.Status != 401 || strings.Contains(string(r.Body), "<html>") {
		t.Fatalf("status %d, body %s", r.Status, r.Body)
	}
}

// I3: the MCP endpoint and its metadata path do not change.
func TestWebUI_I3_MCPUnchanged(t *testing.T) {
	srv := started(t, testserver.WithWebFS(uiFiles()))
	md := srv.Do(t, http.MethodGet, "/.well-known/oauth-protected-resource/mcp", "", nil)
	if md.Status != 200 || !strings.Contains(string(md.Body), testserver.TestPublicBaseURL+"/mcp") {
		t.Fatalf("metadata: status %d, body %s", md.Status, md.Body)
	}
	mcp := srv.Do(t, http.MethodPost, "/mcp", "", []byte("{}"))
	if mcp.Status != 401 {
		t.Fatalf("/mcp with no token: status %d, body %s", mcp.Status, mcp.Body)
	}
	s := mcpConnect(t, srv, agentToken(t))
	if _, err := s.ListTools(t.Context(), nil); err != nil {
		t.Fatalf("list tools: %v", err)
	}
}

// I14: a path under /.well-known/ with no handler gives 404 and no HTML.
func TestWebUI_I14_WellKnown(t *testing.T) {
	srv := started(t, testserver.WithWebFS(uiFiles()))
	r := srv.Do(t, http.MethodGet, "/.well-known/oauth-authorization-server", "", nil)
	if r.Status != 404 || strings.Contains(string(r.Body), "<html>") {
		t.Fatalf("status %d, body %s", r.Status, r.Body)
	}
}
