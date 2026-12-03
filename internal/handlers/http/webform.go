package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/netip"

	"github.com/techorionai/constellation-platform-go/clientinfo"

	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/http/gen"
)

// WebFormMaxBodyBytes is the largest body of a web form request (plan 014 D13).
const WebFormMaxBodyBytes = 64 << 10

// Codes of the Problem of the public operations.
const (
	CodeWebFormDisabled  = "web_form_disabled"
	CodeContentTooLarge  = "content_too_large"
	CodeUnsupportedMedia = "unsupported_media_type"
)

const webFormPrefix = "/v1/public/web-form/"

// publicOperations are the IDs of the operations that need no token (plan 014
// D11). An operation with x-public-operation that is not in this list stops the
// start, so a change of the contract cannot open an operation with no change of
// the code.
var publicOperations = map[string]bool{
	"WebForm_createChallenge": true,
	"WebForm_submit":          true,
}

// WebFormService is the use case of the two public operations.
type WebFormService interface {
	// LimitChallenge and LimitSubmit count one request of the client IP address.
	// They return a 429 error or a 503 error.
	LimitChallenge(ctx context.Context, ip netip.Addr) error
	LimitSubmit(ctx context.Context, ip netip.Addr) error
	// NewChallenge makes a challenge.
	NewChallenge(ctx context.Context) (domain.WebFormChallenge, error)
	// Submit does the checks of the proof, of the hidden field, and of the
	// limits of PostgreSQL, and makes the ticket.
	Submit(ctx context.Context, in domain.WebFormInput) error
	// CountInvalid counts a submission that the handler refused.
	CountInvalid(ctx context.Context)
}

// WebFormChallenge is not used by the router: the public handler does the
// operation. The method is here for the generated interface.
func (s *Server) WebFormCreateChallenge(context.Context, gen.WebFormCreateChallengeRequestObject) (gen.WebFormCreateChallengeResponseObject, error) {
	return nil, errors.New("the public web form operation must not run through the strict handler")
}

// WebFormSubmit is not used by the router. See WebFormCreateChallenge.
func (s *Server) WebFormSubmit(context.Context, gen.WebFormSubmitRequestObject) (gen.WebFormSubmitResponseObject, error) {
	return nil, errors.New("the public web form operation must not run through the strict handler")
}

func (s *Server) webFormOn() bool { return s.d.WebFormEnabled && s.d.WebForm != nil }

// publicHandler returns the handler of the two public operations. The chain has
// the security headers of D15 first, then CORS, then the route. It has no token
// check and no scope check (D11, D18).
func (s *Server) publicHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+webFormPrefix+"challenges", s.webFormChallenge)
	mux.HandleFunc("POST "+webFormPrefix+"submissions", s.webFormSubmit)
	mux.HandleFunc("OPTIONS "+webFormPrefix+"challenges", s.webFormPreflight)
	mux.HandleFunc("OPTIONS "+webFormPrefix+"submissions", s.webFormPreflight)
	return publicHeaders(s.webFormCORS(mux))
}

// publicHeaders sets the headers of D15 before the first check, so each response
// has them.
func publicHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", cacheControl)
		h.Set("Pragma", pragma)
		h.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// webFormCORS sets the CORS headers of an allowed origin on each response.
// Another origin gets no CORS header. The service sends no credentials header.
func (s *Server) webFormCORS(next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range s.d.WebFormOrigins {
		allowed[o] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(allowed) > 0 {
			w.Header().Add("Vary", "Origin")
			if origin := r.Header.Get("Origin"); origin != "" && allowed[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Expose-Headers", "Retry-After")
			}
		}
		next.ServeHTTP(w, r)
	})
}

// webFormPreflight answers a CORS preflight request. The CORS middleware has
// set the headers for an allowed origin.
func (s *Server) webFormPreflight(w http.ResponseWriter, r *http.Request) {
	if !s.webFormOn() {
		s.writeProblem(w, r, http.StatusNotFound, CodeWebFormDisabled, "Not Found", "The web form is not on.")
		return
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		h := w.Header()
		h.Set("Access-Control-Allow-Methods", "POST")
		h.Set("Access-Control-Allow-Headers", "Content-Type")
		h.Set("Access-Control-Max-Age", "600")
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) webFormDisabled(w http.ResponseWriter, r *http.Request) {
	s.writeProblem(w, r, http.StatusNotFound, CodeWebFormDisabled, "Not Found", "The web form is not on.")
}

func (s *Server) tooLarge(w http.ResponseWriter, r *http.Request) {
	s.writeProblem(w, r, http.StatusRequestEntityTooLarge, CodeContentTooLarge, "Content too large", "The request body is too large.")
}

// webFormChallenge does WebForm_createChallenge: the steps 1 and 3 of D16.
func (s *Server) webFormChallenge(w http.ResponseWriter, r *http.Request) {
	if !s.webFormOn() {
		s.webFormDisabled(w, r)
		return
	}
	info, _ := clientinfo.FromContext(r.Context())
	if err := s.d.WebForm.LimitChallenge(r.Context(), info.IP); err != nil {
		s.responseError(w, r, err)
		return
	}
	c, err := s.d.WebForm.NewChallenge(r.Context())
	if err != nil {
		s.responseError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"algorithm": c.Algorithm, "challenge": c.Challenge, "maxnumber": c.MaxNumber, "salt": c.Salt, "signature": c.Signature,
	})
}

// webFormBody is the JSON body of WebForm_submit.
type webFormBody struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
	Proof   string `json:"proof"`
	Website string `json:"website"`
}

// webFormSubmit does WebForm_submit: the steps 1 to 5 of D16, then the command.
func (s *Server) webFormSubmit(w http.ResponseWriter, r *http.Request) {
	// 1. The web form is on.
	if !s.webFormOn() {
		s.webFormDisabled(w, r)
		return
	}
	// 2. The body size.
	if r.ContentLength > WebFormMaxBodyBytes {
		s.tooLarge(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, WebFormMaxBodyBytes)
	// 3. The rate limit of the client IP address.
	info, _ := clientinfo.FromContext(r.Context())
	if err := s.d.WebForm.LimitSubmit(r.Context(), info.IP); err != nil {
		s.responseError(w, r, err)
		return
	}
	// 4. The media type.
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		s.writeProblem(w, r, http.StatusUnsupportedMediaType, CodeUnsupportedMedia, "Unsupported media type", "The media type must be application/json.")
		return
	}
	// 5. The decode and the input checks.
	raw, err := io.ReadAll(r.Body)
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		s.tooLarge(w, r)
		return
	}
	var body webFormBody
	if err != nil || decodeStrict(raw, &body) != nil {
		s.d.WebForm.CountInvalid(r.Context())
		s.responseError(w, r, &apperrors.ValidationError{Code: domain.CodeValidationFailed})
		return
	}
	in := domain.WebFormInput{
		Name: body.Name, Email: body.Email, Subject: body.Subject, Text: body.Text, Proof: body.Proof, Website: body.Website,
	}
	if errs := in.Validate(); len(errs) > 0 {
		fields := make([]apperrors.FieldError, 0, len(errs))
		for _, e := range errs {
			fields = append(fields, apperrors.FieldError{Field: e.Field, Code: e.Code, Message: e.Message})
		}
		s.d.WebForm.CountInvalid(r.Context())
		s.responseError(w, r, &apperrors.ValidationError{Code: domain.CodeValidationFailed, Fields: fields})
		return
	}
	// 6 to 8, and the ticket.
	if err := s.d.WebForm.Submit(r.Context(), in); err != nil {
		s.responseError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// decodeStrict decodes a JSON object. It refuses an unknown field, a duplicate
// key, a value that is not an object, and data after the object.
func decodeStrict(raw []byte, v any) error {
	if err := checkDuplicateKeys(raw); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("data after the object")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("data after the object")
	}
	return nil
}

// checkDuplicateKeys returns an error if the top-level object has a key more
// than once, or if the value is not an object.
func checkDuplicateKeys(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return errors.New("the body is not an object")
	}
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := tok.(string)
		if seen[key] {
			return errors.New("duplicate key")
		}
		seen[key] = true
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return err
		}
	}
	return nil
}
