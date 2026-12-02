// Package inboundmail is the port that reads an inbound message of the email
// service. The domain does not import the client of the email service.
package inboundmail

import (
	"context"
	"errors"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

// Errors of a read. An error of the adapter wraps one of them. An error that
// wraps context.Canceled stays a context error. The text of an error has no
// address, no subject, and no text.
var (
	// ErrNotFound is a message that does not exist or that the email service
	// deleted after the retention time (404 inbound_message_not_found).
	ErrNotFound = errors.New("the inbound message does not exist")
	// ErrUnavailable is a failure that a retry can fix.
	ErrUnavailable = errors.New("the email service is not available")
	// ErrDenied is a 401, a 403, or a failure to get a token. The operator fixes
	// the config or the role.
	ErrDenied = errors.New("the email service denied the read")
	// ErrRejected is another 4xx result, or a response that is too large.
	ErrRejected = errors.New("the email service rejected the read")
	// ErrInvalid is a request that the email service refuses as not valid.
	ErrInvalid = errors.New("the email service refused the read as not valid")
	// ErrConflict is a request that conflicts with the state of the service.
	ErrConflict = errors.New("the email service has a conflict for the read")
)

// Reader reads inbound messages.
type Reader interface {
	// Get reads one inbound message. A failure wraps one of the errors above.
	Get(ctx context.Context, id string) (domain.InboundEmail, error)
}
