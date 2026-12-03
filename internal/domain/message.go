package domain

import (
	"crypto/sha256"
	"fmt"
	"time"
	"unicode/utf8"
)

// Limits of the reply fields. They are the limits of the contract.
const (
	// MaxReplyLength is the largest length of the text of a reply, in characters.
	MaxReplyLength = 65536
	// MaxSubjectHeaderLength is the largest length of the subject of an email.
	// RFC 5322 section 2.1.1 gives 998 characters for a line.
	MaxSubjectHeaderLength = 998
	// MaxReferences is the largest number of values in the field references of
	// the email service.
	MaxReferences = 100
	// MaxIdempotencyKeyLength is the largest length of an Idempotency-Key.
	MaxIdempotencyKeyLength = 255
)

// Delivery rules of a reply (plan 009 D5 and D6).
const (
	// AcceptedPollInitial is the first delay of a check of an accepted reply.
	AcceptedPollInitial = 10 * time.Second
	// RetryInitial and RetryMax are the bounds of the delay of a send retry. The
	// check of an accepted reply also stops growing at RetryMax.
	RetryInitial = 5 * time.Second
	RetryMax     = 5 * time.Minute
	// AcceptedExpiry is the time after the first accepted send, when an accepted
	// reply that has no final state gets the failure code expired. The email
	// service deletes a message 24 hours after its send time.
	AcceptedExpiry = 24 * time.Hour
)

// MessageKind is the kind of a ticket message.
type MessageKind string

// The kinds of a ticket message.
const (
	KindCustomerEmail MessageKind = "customer_email"
	KindAgentReply    MessageKind = "agent_reply"
	// KindCustomerWeb is a message that a person sent with the web form.
	KindCustomerWeb MessageKind = "customer_web"
)

// DeliveryStatus is the delivery status of a reply.
type DeliveryStatus string

// The delivery statuses of a reply.
const (
	DeliveryPending  DeliveryStatus = "pending"
	DeliveryAccepted DeliveryStatus = "accepted"
	DeliverySent     DeliveryStatus = "sent"
	DeliveryFailed   DeliveryStatus = "failed"
)

// Final tells whether the status is a final status.
func (s DeliveryStatus) Final() bool { return s == DeliverySent || s == DeliveryFailed }

// FailureCode is the reason why the delivery of a reply failed.
type FailureCode string

// The failure codes of a reply.
const (
	FailSenderNotAllowed    FailureCode = "sender_not_allowed"
	FailRecipientSuppressed FailureCode = "recipient_suppressed"
	FailRejected            FailureCode = "rejected"
	FailExpired             FailureCode = "expired"
)

// Attachment is the metadata of a file that came with a message.
type Attachment struct {
	Filename    *string `json:"filename,omitempty"`
	ContentType string  `json:"contentType"`
	SizeBytes   int64   `json:"sizeBytes"`
}

// EmailRequest is the part of an outgoing email that the command fixes when it
// makes the reply. The worker sends the same values at each attempt. The text
// is the body of the reply.
type EmailRequest struct {
	To         string   `json:"to"`
	Subject    string   `json:"subject"`
	InReplyTo  string   `json:"inReplyTo,omitempty"`
	References []string `json:"references,omitempty"`
}

// TicketMessage is a message of a ticket: an email from the customer or a reply
// of an agent.
type TicketMessage struct {
	ID       string
	TicketID string
	Kind     MessageKind
	// CustomerID is set for the kind customer_email.
	CustomerID *string
	// AuthorID is the sub of the principal of a reply.
	AuthorID *string
	// AuthorType is the type of the principal of a reply. It is empty for a reply
	// from before the SLA release.
	AuthorType AuthorType
	// ActID is the sub of the agent that acted for the user. It is nil if no agent
	// acted.
	ActID *string
	// Body is the text of the message. It never goes in an event, in an audit
	// entry, in a log, or in a metric.
	Body           string
	BodyTruncated  bool
	SenderVerified *bool
	Attachments    []Attachment
	// MessageIDHeader is the Message-ID header value of the message. A customer
	// message has the value of the inbound email. A reply has the value that the
	// provider sent.
	MessageIDHeader *string
	DeliveryStatus  DeliveryStatus
	FailureCode     FailureCode
	EmailMessageID  *string
	EmailRequest    *EmailRequest
	AcceptedAt      *time.Time
	Attempts        int
	NextAttemptAt   *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// ReplyInput is the input to make a reply.
type ReplyInput struct {
	Text string
}

// Validate checks the text of a reply. It returns one error for each incorrect
// field.
func (in ReplyInput) Validate() []FieldError {
	switch {
	case in.Text == "":
		return []FieldError{{Field: "/text", Code: CodeRequired, Message: "The text must have at least one character."}}
	case utf8.RuneCountInString(in.Text) > MaxReplyLength:
		return []FieldError{{Field: "/text", Code: CodeTooLong, Message: "The text has a maximum of 65536 characters."}}
	case !safeMultilineText(in.Text):
		return []FieldError{{Field: "/text", Code: CodeInvalidValue, Message: "The text must be valid text with no control characters except line breaks and tabs."}}
	}
	return nil
}

// ValidIdempotencyKey tells whether key is valid: 1 to 255 printable ASCII
// characters, with the space included.
func ValidIdempotencyKey(key string) bool {
	if key == "" || len(key) > MaxIdempotencyKeyLength {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] < ' ' || key[i] > '~' {
			return false
		}
	}
	return true
}

// ReplySubject returns the subject of the email of a reply:
// "Re: <subject> [#<number>]". The subject of the ticket is cut when the result
// would be longer than MaxSubjectHeaderLength. The token "[#<number>]" lets the
// inbound path find the ticket when a mail client drops the headers.
func ReplySubject(ticketSubject string, number int64) string {
	token := fmt.Sprintf(" [#%d]", number)
	budget := MaxSubjectHeaderLength - len("Re: ") - len(token)
	if utf8.RuneCountInString(ticketSubject) > budget {
		ticketSubject = string([]rune(ticketSubject)[:budget])
	}
	return "Re: " + ticketSubject + token
}

// ThreadHeader is the Message-ID header value of a message of a ticket.
type ThreadHeader struct {
	Kind  MessageKind
	Value string
}

// ThreadingOf returns the values of the threading fields of a reply from the
// header values of the ticket in time order. InReplyTo is the value of the
// newest customer message, or empty. References has the known values in time
// order. If there are more than MaxReferences values, it has the first value
// and the newest MaxReferences-1 values.
func ThreadingOf(headers []ThreadHeader) (inReplyTo string, references []string) {
	for _, h := range headers {
		if h.Value == "" {
			continue
		}
		references = append(references, h.Value)
		if h.Kind == KindCustomerEmail {
			inReplyTo = h.Value
		}
	}
	if len(references) > MaxReferences {
		trimmed := make([]string, 0, MaxReferences)
		trimmed = append(trimmed, references[0])
		trimmed = append(trimmed, references[len(references)-(MaxReferences-1):]...)
		references = trimmed
	}
	return inReplyTo, references
}

// NewEmailRequest makes the request data of a reply.
func NewEmailRequest(to, ticketSubject string, number int64, headers []ThreadHeader) EmailRequest {
	inReplyTo, refs := ThreadingOf(headers)
	return EmailRequest{To: to, Subject: ReplySubject(ticketSubject, number), InReplyTo: inReplyTo, References: refs}
}

// AuthorType is the type of the principal that wrote a reply. The values are the
// values of the contract.
type AuthorType string

// The author types of a reply.
const (
	AuthorUser     AuthorType = "user"
	AuthorAgent    AuthorType = "agent"
	AuthorService  AuthorType = "service"
	AuthorWorkflow AuthorType = "workflow"
)

// Valid tells whether a is an author type of the contract.
func (a AuthorType) Valid() bool {
	switch a {
	case AuthorUser, AuthorAgent, AuthorService, AuthorWorkflow:
		return true
	}
	return false
}

// ReplyAuthorType returns the author type of a reply (plan 012 D12). It is agent
// if the principal is an agent or if an agent acts for the principal. Else it is
// the type of the principal. It returns an empty value if the principal type is
// not known. actType is empty if no principal acts.
func ReplyAuthorType(principalType, actType string) AuthorType {
	if principalType == string(AuthorAgent) || actType == string(AuthorAgent) {
		return AuthorAgent
	}
	if a := AuthorType(principalType); a.Valid() {
		return a
	}
	return ""
}

// NewReply makes a reply with the delivery status pending. It is due at once.
// authorType is empty and actID is nil if the author data is not known.
func NewReply(id, ticketID, authorID string, authorType AuthorType, actID *string, text string, req EmailRequest, now time.Time) TicketMessage {
	due := now
	return TicketMessage{
		ID: id, TicketID: ticketID, Kind: KindAgentReply, AuthorID: &authorID, AuthorType: authorType, ActID: actID, Body: text,
		Attachments: []Attachment{}, DeliveryStatus: DeliveryPending, EmailRequest: &req,
		NextAttemptAt: &due, CreatedAt: now, UpdatedAt: now,
	}
}

// EmailStatus is the status of a message of the email service.
type EmailStatus string

// The statuses of a message of the email service that the helpdesk reads.
const (
	EmailQueued        EmailStatus = "queued"
	EmailSending       EmailStatus = "sending"
	EmailSent          EmailStatus = "sent"
	EmailPartiallySent EmailStatus = "partially_sent"
	EmailFailed        EmailStatus = "failed"
	EmailSuppressed    EmailStatus = "suppressed"
)

// EmailMessage is the data of a message of the email service that the helpdesk
// uses.
type EmailMessage struct {
	ID              string
	Status          EmailStatus
	MessageIDHeader string
}

// Decision is the next state of a reply after a call to the email service.
type Decision struct {
	// Status is the new delivery status. The status accepted means that the
	// worker checks the message again later.
	Status      DeliveryStatus
	FailureCode FailureCode
	// MessageIDHeader is the header value that the provider sent. It is empty
	// if the provider sent none.
	MessageIDHeader string
	// WarnNoHeader is true when the email was sent but has no header value.
	WarnNoHeader bool
	// Retry is true when the call failed and the worker sends or checks again.
	Retry bool
	// LogError is true when the failure is a configuration error that the
	// operator must fix, or an error of the helpdesk.
	LogError bool
	// RetryAfter is the wait time of the email service, or 0.
	RetryAfter time.Duration
}

// DecideMessage applies the rules of D5 (a 202 result of a send) and of D6 (the
// result of a check) for a message that the email service returned. A message
// that is not in a final state gives the status accepted.
func DecideMessage(m EmailMessage) Decision {
	switch m.Status {
	case EmailSent, EmailPartiallySent:
		return Decision{Status: DeliverySent, MessageIDHeader: m.MessageIDHeader, WarnNoHeader: m.MessageIDHeader == ""}
	case EmailFailed:
		return Decision{Status: DeliveryFailed, FailureCode: FailRejected}
	case EmailSuppressed:
		return Decision{Status: DeliveryFailed, FailureCode: FailRecipientSuppressed}
	default:
		// queued, sending, and a status that a later release of the email
		// service adds: the message has no final state yet.
		return Decision{Status: DeliveryAccepted}
	}
}

// MailFailureKind is the class of a failed call to the email service.
type MailFailureKind int

// The classes of a failed call.
const (
	// MailRetry is a failure that a retry can fix: 409, 429, 5xx, 408, and a
	// network error.
	MailRetry MailFailureKind = iota
	// MailDenied is a 401, a 403, or a failure to get a token. A retry can work
	// after the operator fixes the configuration.
	MailDenied
	// MailSenderNotAllowed is a 422 sender_not_allowed.
	MailSenderNotAllowed
	// MailKeyReused is a 422 idempotency_key_reused.
	MailKeyReused
	// MailRejected is another 4xx result.
	MailRejected
	// MailNotFound is a 404.
	MailNotFound
)

// MailOp is the call to the email service.
type MailOp int

// The calls to the email service.
const (
	OpSend MailOp = iota
	OpGet
)

// DecideFailure applies the failure rows of D5 and D6.
func DecideFailure(op MailOp, kind MailFailureKind, retryAfter time.Duration) Decision {
	switch kind {
	case MailSenderNotAllowed:
		return Decision{Status: DeliveryFailed, FailureCode: FailSenderNotAllowed}
	case MailKeyReused:
		return Decision{Status: DeliveryFailed, FailureCode: FailRejected, LogError: true}
	case MailNotFound:
		if op == OpGet {
			return Decision{Status: DeliveryFailed, FailureCode: FailExpired}
		}
		return Decision{Status: DeliveryFailed, FailureCode: FailRejected}
	case MailRejected:
		return Decision{Status: DeliveryFailed, FailureCode: FailRejected}
	case MailDenied:
		return Decision{Retry: true, LogError: true, RetryAfter: retryAfter}
	default:
		return Decision{Retry: true, RetryAfter: retryAfter}
	}
}

// ExpiredPending tells whether a pending reply is older than the maximum age.
func ExpiredPending(m TicketMessage, now time.Time, maxAge time.Duration) bool {
	return now.Sub(m.CreatedAt) > maxAge
}

// ExpiredAccepted tells whether an accepted reply is 24 hours or more after its
// first accepted send.
func ExpiredAccepted(m TicketMessage, now time.Time) bool {
	return m.AcceptedAt != nil && now.Sub(*m.AcceptedAt) >= AcceptedExpiry
}

// RetryDelay returns the wait time before the next call after attempt number
// attempt: a random value from 0 to min(initial * 2^(attempt-1), max), which is
// full jitter. rnd returns a value in [0, 1).
func RetryDelay(attempt int, initial, maxWait time.Duration, rnd func() float64) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	ceiling := initial
	for i := 1; i < attempt && ceiling < maxWait; i++ {
		ceiling *= 2
	}
	if ceiling > maxWait {
		ceiling = maxWait
	}
	return time.Duration(rnd() * float64(ceiling))
}

// ClampRetryAfter returns the wait time that the email service gave, limited to
// RetryMax.
func ClampRetryAfter(d time.Duration) time.Duration {
	return min(d, RetryMax)
}

// ReplyRequestHash returns the hash of a reply request for the idempotency key:
// the SHA-256 value of the ticket ID and the text.
func ReplyRequestHash(ticketID, text string) []byte {
	h := sha256.New()
	h.Write([]byte(ticketID))
	h.Write([]byte{0})
	h.Write([]byte(text))
	return h.Sum(nil)
}
