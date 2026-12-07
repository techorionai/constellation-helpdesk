package domain

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits of the ticket fields. They are the limits of the contract.
const (
	MaxSubjectLength     = 200
	MaxDescriptionLength = 10000
)

// TicketStatus is the status of a ticket.
type TicketStatus string

// The statuses of a ticket. Each status can change to each other status.
const (
	StatusOpen     TicketStatus = "open"
	StatusPending  TicketStatus = "pending"
	StatusResolved TicketStatus = "resolved"
	StatusClosed   TicketStatus = "closed"
)

// Valid tells whether s is a status of the contract.
func (s TicketStatus) Valid() bool {
	switch s {
	case StatusOpen, StatusPending, StatusResolved, StatusClosed:
		return true
	}
	return false
}

// TicketPriority is the priority of a ticket.
type TicketPriority string

// The priorities of a ticket.
const (
	PriorityLow    TicketPriority = "low"
	PriorityNormal TicketPriority = "normal"
	PriorityHigh   TicketPriority = "high"
	PriorityUrgent TicketPriority = "urgent"
)

// Valid tells whether p is a priority of the contract.
func (p TicketPriority) Valid() bool {
	switch p {
	case PriorityLow, PriorityNormal, PriorityHigh, PriorityUrgent:
		return true
	}
	return false
}

// Names of the fields of a ticket. FieldSubject, FieldDescription, and
// FieldPriority are also the values of changedFields in the data of the event
// helpdesk.ticket.updated. FieldStatus is in the details of an audit entry only.
const (
	FieldSubject     = "subject"
	FieldDescription = "description"
	FieldPriority    = "priority"
	FieldStatus      = "status"
)

// Ticket is a ticket of the helpdesk.
type Ticket struct {
	ID string
	// Number is set by the database.
	Number int64
	// Subject and Description are text of the customer. They never go in an event
	// or in an audit entry.
	Subject string
	// Description is nil when the ticket has no description.
	Description *string
	Status      TicketStatus
	Priority    TicketPriority
	// Channel tells how the ticket came in: api, email, or web.
	Channel    TicketChannel
	CustomerID string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	// Sla is the state of the SLA timers of the ticket.
	Sla SlaState
	// Assignment is the team and the assignee of the ticket. It is nil when the
	// ticket has neither.
	Assignment *Assignment
}

// TicketChannel is the channel of a ticket.
type TicketChannel string

// The channels of a ticket. The inbound email path makes a ticket with the channel
// email. The web form makes a ticket with the channel web.
const (
	ChannelAPI   TicketChannel = "api"
	ChannelEmail TicketChannel = "email"
	ChannelWeb   TicketChannel = "web"
)

// NewTicketInput is the input to create a ticket.
type NewTicketInput struct {
	Subject     string
	Description *string
	// Priority is nil for the default priority.
	Priority   *TicketPriority
	CustomerID string
}

// EffectivePriority returns the priority of the input, or the default.
func (in NewTicketInput) EffectivePriority() TicketPriority {
	if in.Priority == nil {
		return PriorityNormal
	}
	return *in.Priority
}

// Validate checks the input of a create. It returns one error for each
// incorrect field.
func (in NewTicketInput) Validate() []FieldError {
	var errs []FieldError
	errs = append(errs, checkSubject("/subject", in.Subject)...)
	if in.Description != nil {
		errs = append(errs, checkDescription("/description", *in.Description)...)
	}
	if in.Priority != nil {
		errs = append(errs, checkPriority("/priority", *in.Priority)...)
	}
	return errs
}

// NewTicket returns the new ticket of the input: the status is open and the
// priority is the default if the input has none. The number comes from the
// database.
func NewTicket(id string, in NewTicketInput, now time.Time) Ticket {
	return Ticket{
		ID: id, Subject: in.Subject, Description: in.Description, Status: StatusOpen,
		Priority: in.EffectivePriority(), Channel: ChannelAPI, CustomerID: in.CustomerID, CreatedAt: now, UpdatedAt: now,
	}
}

// UpdateTicketInput is the input to change a ticket. A nil field does not
// change.
type UpdateTicketInput struct {
	Subject     *string
	Description *string
	Priority    *TicketPriority
	Status      *TicketStatus
}

// Empty tells whether the input has no field.
func (u UpdateTicketInput) Empty() bool {
	return u.Subject == nil && u.Description == nil && u.Priority == nil && u.Status == nil
}

// Validate checks the fields of an update that are set.
func (u UpdateTicketInput) Validate() []FieldError {
	var errs []FieldError
	if u.Subject != nil {
		errs = append(errs, checkSubject("/subject", *u.Subject)...)
	}
	if u.Description != nil {
		errs = append(errs, checkDescription("/description", *u.Description)...)
	}
	if u.Priority != nil {
		errs = append(errs, checkPriority("/priority", *u.Priority)...)
	}
	if u.Status != nil && !u.Status.Valid() {
		errs = append(errs, FieldError{Field: "/status", Code: CodeInvalidValue, Message: "The status must be open, pending, resolved, or closed."})
	}
	return errs
}

// TicketChanges is the result of the comparison of a ticket with an update.
type TicketChanges struct {
	// Fields names the changed fields in the order subject, description,
	// priority. It never has the status. It is the changedFields value of the
	// event helpdesk.ticket.updated.
	Fields []string
	// StatusChanged is true when the status changes. From and To then have the
	// old and the new status.
	StatusChanged bool
	From, To      TicketStatus
}

// None tells whether the update changes nothing.
func (c TicketChanges) None() bool { return len(c.Fields) == 0 && !c.StatusChanged }

// AllFields returns the names of all changed fields, with the status last. It is
// the list in the details of the audit entry.
func (c TicketChanges) AllFields() []string {
	out := append([]string(nil), c.Fields...)
	if c.StatusChanged {
		out = append(out, FieldStatus)
	}
	return out
}

// ChangesOf compares a ticket with an update. A value is equal when the text is
// equal.
func ChangesOf(current Ticket, u UpdateTicketInput) TicketChanges {
	var c TicketChanges
	if u.Subject != nil && *u.Subject != current.Subject {
		c.Fields = append(c.Fields, FieldSubject)
	}
	if u.Description != nil && (current.Description == nil || *u.Description != *current.Description) {
		c.Fields = append(c.Fields, FieldDescription)
	}
	if u.Priority != nil && *u.Priority != current.Priority {
		c.Fields = append(c.Fields, FieldPriority)
	}
	if u.Status != nil && *u.Status != current.Status {
		c.StatusChanged, c.From, c.To = true, current.Status, *u.Status
	}
	return c
}

// Apply returns the ticket with the fields of the update. It does not change the
// time of the ticket.
func (t Ticket) Apply(u UpdateTicketInput) Ticket {
	if u.Subject != nil {
		t.Subject = *u.Subject
	}
	if u.Description != nil {
		d := *u.Description
		t.Description = &d
	}
	if u.Priority != nil {
		t.Priority = *u.Priority
	}
	if u.Status != nil {
		t.Status = *u.Status
	}
	return t
}

func checkSubject(ptr, v string) []FieldError {
	if strings.TrimSpace(v) == "" {
		return []FieldError{{Field: ptr, Code: CodeRequired, Message: "The subject must have at least one character that is not a space."}}
	}
	if utf8.RuneCountInString(v) > MaxSubjectLength {
		return []FieldError{{Field: ptr, Code: CodeTooLong, Message: "The subject has a maximum of 200 characters."}}
	}
	if !safeText(v) {
		return []FieldError{{Field: ptr, Code: CodeInvalidValue, Message: "The subject must be valid text with no control characters."}}
	}
	return nil
}

func checkDescription(ptr, v string) []FieldError {
	if v == "" {
		return []FieldError{{Field: ptr, Code: CodeRequired, Message: "The description must have at least one character."}}
	}
	if utf8.RuneCountInString(v) > MaxDescriptionLength {
		return []FieldError{{Field: ptr, Code: CodeTooLong, Message: "The description has a maximum of 10000 characters."}}
	}
	if !safeMultilineText(v) {
		return []FieldError{{Field: ptr, Code: CodeInvalidValue, Message: "The description must be valid text with no control characters except line breaks and tabs."}}
	}
	return nil
}

func checkPriority(ptr string, p TicketPriority) []FieldError {
	if !p.Valid() {
		return []FieldError{{Field: ptr, Code: CodeInvalidValue, Message: "The priority must be low, normal, high, or urgent."}}
	}
	return nil
}

// safeMultilineText is like safeText, but it allows a line feed, a carriage
// return, and a tab.
func safeMultilineText(v string) bool {
	if !utf8.ValidString(v) {
		return false
	}
	for _, r := range v {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return false
		}
	}
	return true
}
