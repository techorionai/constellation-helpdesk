// Package httpapi holds the HTTP handlers of the helpdesk service. They are the
// primary adapters. They call internal/app only.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/executor"
	"github.com/techorionai/constellation-platform-go/requestid"
	"go.opentelemetry.io/otel/trace"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/app/queries"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/http/gen"
)

// MaxBodyBytes is the largest request body. The largest body of the contract is
// a ticket with a description, and it has less than this size.
const MaxBodyBytes = 256 << 10

// Cache headers of each response (contract decision D6 of the helpdesk contract).
const (
	cacheControl = "no-store"
	pragma       = "no-cache"
)

// writeRoute describes a route that changes data. The denied step of the audit
// trail runs on these routes.
type writeRoute struct {
	action     string
	targetType string
	// idParam is the name of the path parameter with the ID of the target. It
	// is empty if the route has no target.
	idParam string
}

// writeRoutes are the routes that change data, by route pattern.
var writeRoutes = map[string]writeRoute{
	"POST /v1/customers":               {action: commands.ActionCustomerCreate},
	"PATCH /v1/customers/{customerId}": {action: commands.ActionCustomerUpdate, targetType: commands.TargetCustomer, idParam: "customerId"},
	"POST /v1/tickets":                 {action: commands.ActionTicketCreate},
	"PATCH /v1/tickets/{ticketId}":     {action: commands.ActionTicketUpdate, targetType: commands.TargetTicket, idParam: "ticketId"},
}

// Server implements the generated strict server interface.
type Server struct {
	d      Deps
	log    *slog.Logger
	authMW func(http.Handler) http.Handler
}

var _ gen.StrictServerInterface = (*Server)(nil)

// Deps are the use cases that the handlers call, and the token check of /v1.
type Deps struct {
	CreateCustomer executor.ExecutorWithReturn[commands.CreateCustomer, domain.Customer]
	UpdateCustomer executor.ExecutorWithReturn[commands.UpdateCustomer, domain.Customer]
	GetCustomer    executor.ExecutorWithReturn[queries.GetCustomer, domain.Customer]
	LookupCustomer executor.ExecutorWithReturn[queries.LookupCustomer, domain.Customer]
	ListCustomers  executor.ExecutorWithReturn[queries.ListCustomers, queries.ListCustomersResult]
	// Verifier checks the bearer token of each /v1 request. Scopes gives the
	// scopes of each /v1 operation. Without them, each /v1 request fails with
	// a 500 Problem, because the service fails closed.
	Verifier auth.Verifier
	Scopes   ScopeTable
	Log      *slog.Logger
	// AuditDenied writes the audit entry of a change that the scope check
	// denies. The server calls it before RequireScopes sends the 403. The
	// target ID is empty when the route has no target or the ID is not valid. A
	// nil value writes no entry.
	AuditDenied func(ctx context.Context, p auth.Principal, action, targetType, targetID string)
}

// New makes the server.
func New(d Deps) *Server {
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	s := &Server{d: d, log: log}
	if d.Verifier != nil {
		s.authMW = auth.Middleware(d.Verifier)
	}
	return s
}

// Handler returns the router of all operations of the contract, with the
// error handlers that write Problem bodies. The chain of each /v1 route is
// the cache headers, the token check, the scope check, and then the handler.
// The cache headers are the outer layer, so that each response has them,
// also the Problem responses of the token check and of the scope check.
func (s *Server) Handler() http.Handler {
	strict := gen.NewStrictHandlerWithOptions(s, nil, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  s.requestError,
		ResponseErrorHandlerFunc: s.responseError,
	})
	api := gen.HandlerWithOptions(strict, gen.StdHTTPServerOptions{
		ErrorHandlerFunc: s.requestError,
		Middlewares:      []gen.MiddlewareFunc{s.protect},
	})
	return noStore(limitBody(api))
}

// noStore sets the cache headers of the contract on each response.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", cacheControl)
		h.Set("Pragma", pragma)
		next.ServeHTTP(w, r)
	})
}

// limitBody limits the size of the request body.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}

// protect runs the token check on the /v1 routes. The route pattern gives the
// scopes. A route with no entry in the scope table is an error of the service,
// and the request fails (fail closed).
func (s *Server) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v1/") {
			next.ServeHTTP(w, r)
			return
		}
		scopes, ok := s.d.Scopes[r.Pattern]
		if !ok || s.authMW == nil {
			s.log.ErrorContext(r.Context(), "a /v1 route has no scope table entry or the service has no verifier", "pattern", r.Pattern)
			s.writeProblem(w, r, http.StatusInternalServerError, "auth_not_configured", "Authentication not configured", "The server has an internal error.")
			return
		}
		inner := auth.RequireScopes(scopes...)(next)
		if route, isWrite := writeRoutes[r.Pattern]; isWrite {
			inner = s.auditDenied(route, scopes, inner)
		}
		s.authMW(inner).ServeHTTP(w, r)
	})
}

// auditDenied writes the audit entry of a change by a principal that has not
// all scopes. It runs after the token check and before RequireScopes, so the
// entry does not depend on the response status or on the connection of the
// client. RequireScopes then sends the 403.
func (s *Server) auditDenied(route writeRoute, scopes []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := auth.PrincipalFromContext(r.Context()); ok && s.d.AuditDenied != nil && len(p.MissingScopes(scopes...)) > 0 {
			s.d.AuditDenied(r.Context(), p, route.action, route.targetType, targetID(route, r))
		}
		next.ServeHTTP(w, r)
	})
}

// targetID returns the ID of the target of a route in lower case text form, or
// an empty text if the route has no target or the ID is not a UUID.
func targetID(route writeRoute, r *http.Request) string {
	if route.idParam == "" {
		return ""
	}
	id, err := uuid.Parse(r.PathValue(route.idParam))
	if err != nil {
		return ""
	}
	return id.String()
}

// principal returns the verified principal of the request.
func principal(ctx context.Context) (auth.Principal, error) {
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return auth.Principal{}, errors.New("the request has no principal")
	}
	return p, nil
}

func notImplemented() error {
	return apperrors.NewProblem(http.StatusNotImplemented, "not_implemented", "The operation is not implemented in this version.")
}

func (s *Server) requestError(w http.ResponseWriter, r *http.Request, _ error) {
	s.writeProblem(w, r, http.StatusBadRequest, "invalid_request", "Invalid request", "The request is not valid.")
}

func (s *Server) responseError(w http.ResponseWriter, r *http.Request, err error) {
	if ve, ok := apperrors.AsValidationError(err); ok {
		s.writeValidation(w, r, ve)
		return
	}
	if pe, ok := apperrors.AsProblem(err); ok {
		if pe.RetryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int((pe.RetryAfter+time.Second-1)/time.Second)))
		}
		s.writeProblem(w, r, pe.Status, pe.Code, http.StatusText(pe.Status), pe.Detail)
		return
	}
	// The error text can hold internal data. It goes to the log only.
	s.log.ErrorContext(r.Context(), "request failed", "error", err)
	s.writeProblem(w, r, http.StatusInternalServerError, "internal_error", "Internal error", "The server has an internal error.")
}

func (s *Server) problem(r *http.Request, status int, code, title, detail string) gen.HelpdeskBadRequest {
	p := gen.HelpdeskBadRequest{
		Type:   "about:blank",
		Title:  title,
		Status: int32(status), //nolint:gosec // The status is a small constant.
		Code:   code,
		Detail: &detail,
	}
	if id := requestid.FromContext(r.Context()); id != "" {
		p.RequestId = &id
	}
	if sc := trace.SpanContextFromContext(r.Context()); sc.HasTraceID() {
		t := sc.TraceID().String()
		p.TraceId = &t
	}
	return p
}

func (s *Server) writeProblem(w http.ResponseWriter, r *http.Request, status int, code, title, detail string) {
	p := s.problem(r, status, code, title, detail)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}

// writeValidation writes a 422 Problem with the field errors.
func (s *Server) writeValidation(w http.ResponseWriter, r *http.Request, ve *apperrors.ValidationError) {
	p := s.problem(r, http.StatusUnprocessableEntity, ve.Code, "Unprocessable content", "The content of the request is not valid.")
	if len(ve.Fields) > 0 {
		fields := make([]gen.FieldError, 0, len(ve.Fields))
		for _, f := range ve.Fields {
			fields = append(fields, gen.FieldError{Code: f.Code, Field: f.Field, Message: f.Message})
		}
		p.Errors = &fields
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(p)
}
