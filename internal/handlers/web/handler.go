// Package webui is the primary adapter that serves the single-page web UI. It
// does not call the application layer.
package webui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// NotInBuildText is the body of a 404 when the binary has no UI.
const NotInBuildText = "The web UI is not in this build."

// Handler serves the UI.
type Handler struct {
	files    fs.FS
	config   []byte
	csp      string
	index    []byte
	hasIndex bool
	// supportIndex is the index for the public page: the index with the meta
	// element of the organization name. It is the same as index when the index
	// has no "</head>".
	supportIndex []byte
}

// metaName is the name of the meta element that gives the organization name to
// the public page.
const metaName = "helpdesk-org-name"

// withOrgName puts the meta element before the first "</head>" of index. It
// returns a copy. If index has no "</head>", the copy has the same bytes.
func withOrgName(index []byte, orgName string) []byte {
	out := bytes.Clone(index)
	i := bytes.Index(out, []byte("</head>"))
	if i < 0 {
		return out
	}
	meta := `<meta name="` + metaName + `" content="` + html.EscapeString(orgName) + `">`
	res := make([]byte, 0, len(out)+len(meta))
	res = append(res, out[:i]...)
	res = append(res, meta...)
	return append(res, out[i:]...)
}

// isSupportPath is true for the paths of the public web form page.
func isSupportPath(p string) bool { return p == "/support" || p == "/support/" }

// New makes a handler. files is the built UI or nil. The issuer must be an
// absolute http or https URL. orgName is the organization name that the public
// page at /support shows. An empty name gives no meta element.
func New(files fs.FS, issuer, clientID, orgName string) (*Handler, error) {
	u, err := url.Parse(issuer)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("the issuer %q is not an absolute http or https URL", issuer)
	}
	cfg, err := json.Marshal(struct {
		Issuer   string `json:"issuer"`
		ClientID string `json:"clientId"`
	}{issuer, clientID})
	if err != nil {
		return nil, fmt.Errorf("encode the config: %w", err)
	}
	h := &Handler{
		files:  files,
		config: cfg,
		csp: "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
			"connect-src 'self' " + u.Scheme + "://" + u.Host + "; object-src 'none'; base-uri 'self'; " +
			"form-action 'self'; frame-ancestors 'none'",
	}
	if files != nil {
		if b, err := fs.ReadFile(files, "index.html"); err == nil {
			h.index, h.hasIndex = b, true
			h.supportIndex = b
			if orgName != "" {
				h.supportIndex = withOrgName(b, orgName)
			}
		}
	}
	return h, nil
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	hd := w.Header()
	hd.Set("Content-Security-Policy", h.csp)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("Cross-Origin-Opener-Policy", "same-origin")

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		hd.Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)
		return
	}
	p := r.URL.Path
	if p == "/config.json" {
		hd.Set("Content-Type", "application/json")
		hd.Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(h.config)
		}
		return
	}
	if h.files == nil {
		http.Error(w, NotInBuildText, http.StatusNotFound)
		return
	}
	if p == "/.well-known" || strings.HasPrefix(p, "/.well-known/") {
		http.Error(w, "Not found.", http.StatusNotFound)
		return
	}
	// A path with ".." segments or a double slash: net/http cleans it with a
	// redirect in the mux. Here, refuse anything not clean.
	if p != "/" && path.Clean(p) != strings.TrimSuffix(p, "/") {
		http.Error(w, "Not found.", http.StatusNotFound)
		return
	}
	name := strings.TrimPrefix(p, "/")
	if name != "" && !strings.HasSuffix(p, "/") && h.serveFile(w, r, name) {
		return
	}
	last := path.Base(p)
	if strings.HasPrefix(p, "/assets/") || strings.Contains(last, ".") {
		http.Error(w, "Not found.", http.StatusNotFound)
		return
	}
	if !h.hasIndex {
		http.Error(w, "Not found.", http.StatusNotFound)
		return
	}
	h.serveIndex(w, r)
}

func (h *Handler) serveIndex(w http.ResponseWriter, r *http.Request) {
	hd := w.Header()
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		if isSupportPath(r.URL.Path) {
			_, _ = w.Write(h.supportIndex)
			return
		}
		_, _ = w.Write(h.index)
	}
}

// serveFile serves a regular file of the UI. It returns false if there is no
// such file.
func (h *Handler) serveFile(w http.ResponseWriter, r *http.Request, name string) bool {
	if !fs.ValidPath(name) {
		return false
	}
	f, err := h.files.Open(name)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	if name == "index.html" {
		h.serveIndex(w, r)
		return true
	}
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	// The name passed fs.ValidPath and the clean-path check, and the FS is the embedded UI.
	http.ServeFileFS(w, r, h.files, name) //nolint:gosec // See the comment above.
	return true
}
