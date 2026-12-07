package domain

import "time"

// Types of the events of a customer. They are the types of the contract.
const (
	EventCustomerCreated = "helpdesk.customer.created"
	EventCustomerUpdated = "helpdesk.customer.updated"
)

// CustomerSubject returns the subject of the events of a customer.
func CustomerSubject(id string) string { return "customers/" + id }

// CustomerCreatedData is the data of the event helpdesk.customer.created. It
// has no personal data.
type CustomerCreatedData struct {
	CustomerID string `json:"customerId"`
}

// CustomerUpdatedData is the data of the event helpdesk.customer.updated. It
// names the changed fields and gives no value.
type CustomerUpdatedData struct {
	CustomerID    string   `json:"customerId"`
	ChangedFields []string `json:"changedFields"`
}

// Types of the events of a ticket. They are the types of the contract.
const (
	EventTicketCreated       = "helpdesk.ticket.created"
	EventTicketUpdated       = "helpdesk.ticket.updated"
	EventTicketStatusChanged = "helpdesk.ticket.status_changed"
	EventTicketAssigned      = "helpdesk.ticket.assigned"
)

// TicketSubject returns the subject of the events of a ticket.
func TicketSubject(id string) string { return "tickets/" + id }

// TicketCreatedData is the data of the event helpdesk.ticket.created. It has no
// subject and no description of the ticket.
type TicketCreatedData struct {
	TicketID   string         `json:"ticketId"`
	Number     int64          `json:"number"`
	Status     TicketStatus   `json:"status"`
	Priority   TicketPriority `json:"priority"`
	CustomerID string         `json:"customerId"`
}

// TicketUpdatedData is the data of the event helpdesk.ticket.updated. It names
// the changed fields and gives no value. It never names the status.
type TicketUpdatedData struct {
	TicketID      string   `json:"ticketId"`
	Number        int64    `json:"number"`
	ChangedFields []string `json:"changedFields"`
}

// TicketStatusChangedData is the data of the event helpdesk.ticket.status_changed.
type TicketStatusChangedData struct {
	TicketID string       `json:"ticketId"`
	Number   int64        `json:"number"`
	From     TicketStatus `json:"from"`
	To       TicketStatus `json:"to"`
}

// Types of the events of a message. They are the types of the contract. Only
// the inbound path of the helpdesk (idea 033) writes helpdesk.message.received.
const (
	EventMessageReceived = "helpdesk.message.received"
	EventReplyCreated    = "helpdesk.reply.created"
)

// ReplyCreatedData is the data of the event helpdesk.reply.created. It has no
// text and no address.
type ReplyCreatedData struct {
	TicketID  string `json:"ticketId"`
	Number    int64  `json:"number"`
	MessageID string `json:"messageId"`
}

// MessageReceivedData is the data of the event helpdesk.message.received. It has
// no text, no address, and no subject.
type MessageReceivedData struct {
	TicketID      string `json:"ticketId"`
	Number        int64  `json:"number"`
	MessageID     string `json:"messageId"`
	Channel       string `json:"channel"`
	TicketCreated bool   `json:"ticketCreated"`
}

// Types of the events of the SLA timers and of the SLA policies. They are the
// types of the contract.
const (
	EventSlaBreached      = "helpdesk.sla.breached"
	EventSlaPolicyUpdated = "helpdesk.sla_policy.updated"
)

// SlaPolicySubject returns the subject of the events of an SLA policy.
func SlaPolicySubject(priority TicketPriority) string { return "sla-policies/" + string(priority) }

// SlaBreachedData is the data of the event helpdesk.sla.breached. It has no free
// text.
type SlaBreachedData struct {
	TicketID string         `json:"ticketId"`
	Number   int64          `json:"number"`
	Target   SlaTarget      `json:"target"`
	Priority TicketPriority `json:"priority"`
	DueAt    time.Time      `json:"dueAt"`
}

// SlaPolicyUpdatedData is the data of the event helpdesk.sla_policy.updated. It
// names the changed fields and gives no value.
type SlaPolicyUpdatedData struct {
	Priority      TicketPriority `json:"priority"`
	ChangedFields []string       `json:"changedFields"`
}

// TicketAssignedData is the data of the event helpdesk.ticket.assigned. It has
// IDs only. A field of the assignment after the change that is empty is not in
// the data. A field of the assignment before the change that is empty is not in
// the data.
type TicketAssignedData struct {
	TicketID           string            `json:"ticketId"`
	Number             int64             `json:"number"`
	TeamID             string            `json:"teamId,omitempty"`
	AssigneeID         string            `json:"assigneeId,omitempty"`
	AssigneeType       TeamPrincipalType `json:"assigneeType,omitempty"`
	PreviousTeamID     string            `json:"previousTeamId,omitempty"`
	PreviousAssigneeID string            `json:"previousAssigneeId,omitempty"`
}
