package emailservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/clients/email"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/inboundmail"
)

// ScopeInboundRead is the scope of the client that reads inbound messages. The
// role email:inbound_reader of the email service gives it (plan 033 D14).
const ScopeInboundRead = "email:inbound:read"

// InboundGetter is the part of the email client that reads an inbound message.
type InboundGetter interface {
	InboundMessagesGetWithResponse(ctx context.Context, id email.ResourceId,
		reqEditors ...email.RequestEditorFn) (*email.InboundMessagesGetResponse, error)
}

// InboundReader implements inboundmail.Reader.
type InboundReader struct {
	get InboundGetter
}

var _ inboundmail.Reader = (*InboundReader)(nil)

// NewInboundReader makes the reader.
func NewInboundReader(get InboundGetter) *InboundReader { return &InboundReader{get: get} }

// Get reads one inbound message. A failure wraps an error of the inboundmail
// package. The error text has the status and the code only: no address, no
// subject, and no text.
func (a *InboundReader) Get(ctx context.Context, id string) (domain.InboundEmail, error) {
	var rid email.ResourceId
	if err := rid.UnmarshalText([]byte(id)); err != nil {
		return domain.InboundEmail{}, fmt.Errorf("%w: the message ID is not valid", inboundmail.ErrInvalid)
	}
	resp, err := a.get.InboundMessagesGetWithResponse(ctx, rid)
	if err != nil {
		return domain.InboundEmail{}, mapReadError(email.RequestError(err))
	}
	if err := email.ResponseError(resp.HTTPResponse, resp.Body); err != nil {
		return domain.InboundEmail{}, mapReadError(err)
	}
	if resp.JSON200 == nil {
		return domain.InboundEmail{}, fmt.Errorf("%w: the response has no message", inboundmail.ErrUnavailable)
	}
	return convertInbound(*resp.JSON200), nil
}

// mapReadError maps an error of the email client to an error of the port. A
// cancel of the context stays a context error.
func mapReadError(err error) error {
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("read the inbound message: %w", context.Canceled)
	}
	kind := inboundmail.ErrUnavailable
	switch {
	case errors.Is(err, email.ErrNotFound):
		kind = inboundmail.ErrNotFound
	case errors.Is(err, email.ErrDenied):
		kind = inboundmail.ErrDenied
	case errors.Is(err, email.ErrUnavailable):
		// A failure to get a token from identity is a configuration error.
		if errors.Is(err, auth.ErrTokenUnavailable) {
			kind = inboundmail.ErrDenied
		}
	case errors.Is(err, email.ErrInvalid):
		kind = inboundmail.ErrInvalid
	case errors.Is(err, email.ErrConflict):
		kind = inboundmail.ErrConflict
	case errors.Is(err, email.ErrRejected):
		kind = inboundmail.ErrRejected
	}
	var ee *email.Error
	if errors.As(err, &ee) {
		return fmt.Errorf("%w: status %d code %q", kind, ee.Status, ee.Code)
	}
	return fmt.Errorf("%w: the request failed before a response", kind)
}

func convertInbound(m email.InboundMessage) domain.InboundEmail {
	out := domain.InboundEmail{
		ID:            m.Id.String(),
		Recipients:    append([]string(nil), m.Recipients...),
		AutoSubmitted: m.AutoSubmitted,
		Text:          m.Text,
		HTML:          m.Html,
		TextTruncated: m.TextTruncated,
		HTMLTruncated: m.HtmlTruncated,
		Verdicts: domain.InboundVerdicts{
			Spam: domain.InboundVerdict(m.Verdicts.Spam), Virus: domain.InboundVerdict(m.Verdicts.Virus),
			SPF: domain.InboundVerdict(m.Verdicts.Spf), DKIM: domain.InboundVerdict(m.Verdicts.Dkim),
			DMARC: domain.InboundVerdict(m.Verdicts.Dmarc),
		},
		Attachments: []domain.Attachment{},
	}
	for _, f := range m.From {
		a := domain.InboundAddress{Address: f.Address}
		if f.Name != nil {
			a.Name = *f.Name
		}
		out.From = append(out.From, a)
	}
	if m.Subject != nil {
		out.Subject = *m.Subject
	}
	if m.MessageIdHeader != nil {
		out.MessageIDHeader = *m.MessageIdHeader
	}
	if m.InReplyTo != nil {
		out.InReplyTo = *m.InReplyTo
	}
	if m.References != nil {
		out.References = append([]string(nil), (*m.References)...)
	}
	for _, a := range m.Attachments {
		out.Attachments = append(out.Attachments, domain.Attachment{Filename: a.Filename, ContentType: a.ContentType, SizeBytes: a.SizeBytes})
	}
	return out
}
