// Package mailer is the port of the email service. The domain does not import
// the client of the email service.
package mailer

import (
	"context"
	"fmt"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

// Request is an email that the helpdesk sends.
type Request struct {
	// IdempotencyKey is the ID of the reply.
	IdempotencyKey string
	From           string
	FromName       string
	To             string
	Subject        string
	Text           string
	InReplyTo      string
	References     []string
}

// Failure is a failed call. The text has no address, no subject, and no text.
type Failure struct {
	Kind domain.MailFailureKind
	// RetryAfter is the wait time of the email service, or 0.
	RetryAfter time.Duration
	// Detail is a short text for the log. It has no address, no subject, and no
	// text.
	Detail string
}

// Error returns the detail.
func (f *Failure) Error() string { return fmt.Sprintf("email service: %s", f.Detail) }

// Mailer calls the email service.
type Mailer interface {
	// Send sends an email. The email service keeps the idempotency key for 24
	// hours. A failure is a *Failure.
	Send(ctx context.Context, r Request) (domain.EmailMessage, error)
	// Get reads a message of the email service. A failure is a *Failure.
	Get(ctx context.Context, id string) (domain.EmailMessage, error)
}
