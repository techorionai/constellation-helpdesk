// Package emailservice is the adapter of the email service. It uses the email
// client of platform-go. The helpdesk makes two clients, one with the scope
// email:message:send and one with the scope email:message:read (plan 009 D7).
package emailservice

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/clients/email"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/mailer"
)

// Scopes of the two clients.
const (
	ScopeSend = "email:message:send"
	ScopeRead = "email:message:read"
)

// Sender is the part of the email client that sends a message.
type Sender interface {
	MessagesSendWithResponse(ctx context.Context, params *email.MessagesSendParams, body email.MessagesSendJSONRequestBody,
		reqEditors ...email.RequestEditorFn) (*email.MessagesSendResponse, error)
}

// Reader is the part of the email client that reads a message.
type Reader interface {
	MessagesGetWithResponse(ctx context.Context, id email.ResourceId, reqEditors ...email.RequestEditorFn) (*email.MessagesGetResponse, error)
}

// Adapter implements mailer.Mailer.
type Adapter struct {
	send Sender
	read Reader
}

var _ mailer.Mailer = (*Adapter)(nil)

// New makes the adapter.
func New(send Sender, read Reader) *Adapter { return &Adapter{send: send, read: read} }

// Send sends an email with the idempotency key of the request.
func (a *Adapter) Send(ctx context.Context, r mailer.Request) (domain.EmailMessage, error) {
	req := email.ContentSendRequest{
		From:    r.From,
		To:      []email.EmailAddress{r.To},
		Content: email.MessageContent{Subject: r.Subject, Text: r.Text},
	}
	if r.FromName != "" {
		name := r.FromName
		req.FromName = &name
	}
	if r.InReplyTo != "" || len(r.References) > 0 {
		th := email.MessageThreading{}
		if r.InReplyTo != "" {
			v := r.InReplyTo
			th.InReplyTo = &v
		}
		if len(r.References) > 0 {
			refs := append([]email.MessageIdText(nil), r.References...)
			th.References = &refs
		}
		req.Threading = &th
	}
	var body email.SendMessageRequest
	if err := body.FromContentSendRequest(req); err != nil {
		return domain.EmailMessage{}, &mailer.Failure{Kind: domain.MailRejected, Detail: "the request is not valid"}
	}
	key := r.IdempotencyKey
	resp, err := a.send.MessagesSendWithResponse(ctx, &email.MessagesSendParams{IdempotencyKey: &key}, body)
	if err != nil {
		return domain.EmailMessage{}, fail(email.RequestError(err))
	}
	if err := email.ResponseError(resp.HTTPResponse, resp.Body); err != nil {
		return domain.EmailMessage{}, fail(err)
	}
	if resp.JSON202 == nil {
		return domain.EmailMessage{}, &mailer.Failure{Kind: domain.MailRetry, Detail: "the response has no message"}
	}
	return convert(*resp.JSON202), nil
}

// Get reads a message of the email service.
func (a *Adapter) Get(ctx context.Context, id string) (domain.EmailMessage, error) {
	var rid email.ResourceId
	if err := rid.UnmarshalText([]byte(id)); err != nil {
		return domain.EmailMessage{}, &mailer.Failure{Kind: domain.MailRejected, Detail: "the message ID is not valid"}
	}
	resp, err := a.read.MessagesGetWithResponse(ctx, rid)
	if err != nil {
		return domain.EmailMessage{}, fail(email.RequestError(err))
	}
	if err := email.ResponseError(resp.HTTPResponse, resp.Body); err != nil {
		return domain.EmailMessage{}, fail(err)
	}
	if resp.JSON200 == nil {
		return domain.EmailMessage{}, &mailer.Failure{Kind: domain.MailRetry, Detail: "the response has no message"}
	}
	return convert(*resp.JSON200), nil
}

func convert(m email.Message) domain.EmailMessage {
	out := domain.EmailMessage{ID: m.Id.String(), Status: domain.EmailStatus(m.Status)}
	if m.MessageIdHeader != nil {
		out.MessageIDHeader = *m.MessageIdHeader
	}
	return out
}

// fail maps an error of the email client to a *mailer.Failure. A cancel of the
// context stays a context error, so that the worker gives the reply back.
func fail(err error) error {
	if errors.Is(err, context.Canceled) {
		return err
	}
	f := &mailer.Failure{Kind: kindOf(err)}
	var ee *email.Error
	if errors.As(err, &ee) {
		f.Detail = fmt.Sprintf("status %d code %q", ee.Status, ee.Code)
		// Plan D5: only a 429 or a 503 gives a wait time.
		if ee.Status != http.StatusTooManyRequests && ee.Status != http.StatusServiceUnavailable {
			return f
		}
	} else {
		f.Detail = "the request failed before a response"
	}
	if d, ok := email.RetryAfter(err); ok {
		f.RetryAfter = d
	}
	return f
}

func kindOf(err error) domain.MailFailureKind {
	switch {
	case errors.Is(err, email.ErrSenderNotAllowed):
		return domain.MailSenderNotAllowed
	case errors.Is(err, email.ErrIdempotencyKeyReused):
		return domain.MailKeyReused
	case errors.Is(err, email.ErrIdempotencyInProgress), errors.Is(err, email.ErrConflict):
		return domain.MailRetry
	case errors.Is(err, email.ErrDenied):
		return domain.MailDenied
	case errors.Is(err, email.ErrUnavailable):
		// A failure to get a token from identity is a configuration error.
		if errors.Is(err, auth.ErrTokenUnavailable) {
			return domain.MailDenied
		}
		return domain.MailRetry
	case errors.Is(err, email.ErrNotFound):
		return domain.MailNotFound
	case errors.Is(err, email.ErrInvalid), errors.Is(err, email.ErrRejected),
		errors.Is(err, email.ErrTemplateNotFound), errors.Is(err, email.ErrTemplateVariablesInvalid):
		return domain.MailRejected
	default:
		return domain.MailRetry
	}
}
