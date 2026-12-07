// Package apimap maps domain values to the types of the contract. The REST
// handlers and the MCP tools use it, so the two channels give the same data.
package apimap

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/http/gen"
)

// Customer maps a customer to the type of the contract. It returns an error if
// the ID is not a UUID.
func Customer(c domain.Customer) (gen.Customer, error) {
	id, err := uuid.Parse(c.ID)
	if err != nil {
		return gen.Customer{}, fmt.Errorf("the ID of a customer is not a UUID: %w", err)
	}
	return gen.Customer{
		Id: id, Name: c.Name, Email: c.Email, Phone: c.Phone, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}, nil
}

// Ticket maps a ticket to the type of the contract. It returns an error if the
// ID or the customer ID is not a UUID.
func Ticket(t domain.Ticket) (gen.Ticket, error) {
	id, err := uuid.Parse(t.ID)
	if err != nil {
		return gen.Ticket{}, fmt.Errorf("the ID of a ticket is not a UUID: %w", err)
	}
	customerID, err := uuid.Parse(t.CustomerID)
	if err != nil {
		return gen.Ticket{}, fmt.Errorf("the customer ID of a ticket is not a UUID: %w", err)
	}
	assignment, err := ticketAssignment(t.Assignment)
	if err != nil {
		return gen.Ticket{}, err
	}
	return gen.Ticket{
		Id: id, Number: t.Number, Subject: t.Subject, Description: t.Description,
		Status: gen.TicketStatus(t.Status), Priority: gen.TicketPriority(t.Priority), Channel: gen.TicketChannel(t.Channel),
		CustomerId: customerID, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, Sla: ticketSla(t.Sla.View()),
		Assignment: assignment,
	}, nil
}

// ticketAssignment maps the assignment of a ticket. It returns nil if the ticket
// has no team and no assignee. It returns an error if an ID is not a UUID.
func ticketAssignment(a *domain.Assignment) (*gen.TicketAssignment, error) {
	if a == nil || a.Empty() {
		return nil, nil
	}
	out := &gen.TicketAssignment{AssignedAt: a.AssignedAt}
	if a.TeamID != "" {
		id, err := uuid.Parse(a.TeamID)
		if err != nil {
			return nil, fmt.Errorf("the team ID of an assignment is not a UUID: %w", err)
		}
		out.TeamId = &id
	}
	if a.AssigneeID != "" {
		id, err := uuid.Parse(a.AssigneeID)
		if err != nil {
			return nil, fmt.Errorf("the assignee ID of an assignment is not a UUID: %w", err)
		}
		out.AssigneeId = &id
		typ := gen.TeamPrincipalType(a.AssigneeType)
		out.AssigneeType = &typ
	}
	return out, nil
}

// Team maps a team to the type of the contract. It returns an error if the ID is
// not a UUID.
func Team(t domain.Team) (gen.Team, error) {
	id, err := uuid.Parse(t.ID)
	if err != nil {
		return gen.Team{}, fmt.Errorf("the ID of a team is not a UUID: %w", err)
	}
	return gen.Team{
		Id: id, Name: t.Name, Description: t.Description, MemberCount: int32(t.MemberCount), //nolint:gosec // The limit is 200.
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}, nil
}

// TeamMember maps a team member to the type of the contract. It returns an error
// if the principal ID is not a UUID.
func TeamMember(m domain.TeamMember) (gen.TeamMember, error) {
	id, err := uuid.Parse(m.PrincipalID)
	if err != nil {
		return gen.TeamMember{}, fmt.Errorf("the principal ID of a team member is not a UUID: %w", err)
	}
	return gen.TeamMember{PrincipalId: id, PrincipalType: gen.TeamPrincipalType(m.PrincipalType), AddedAt: m.AddedAt}, nil
}

// TeamMemberList maps the members of a team to the list of the contract.
func TeamMemberList(items []domain.TeamMember) (gen.TeamMemberList, error) {
	out := gen.TeamMemberList{Items: make([]gen.TeamMember, 0, len(items))}
	for _, m := range items {
		item, err := TeamMember(m)
		if err != nil {
			return gen.TeamMemberList{}, err
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// ticketSla maps the SLA view of a ticket. It returns nil if the ticket has no
// timer.
func ticketSla(v *domain.SlaView) *gen.TicketSla {
	if v == nil {
		return nil
	}
	return &gen.TicketSla{FirstResponse: slaTarget(v.FirstResponse), Resolution: slaTarget(v.Resolution)}
}

func slaTarget(v *domain.SlaTargetView) *gen.SlaTarget {
	if v == nil {
		return nil
	}
	return &gen.SlaTarget{
		DueAt: v.DueAt, CompletedAt: v.CompletedAt, StoppedAt: v.StoppedAt, Breached: v.Breached,
		Paused: v.Paused, PausedAt: v.PausedAt,
	}
}

// SlaPolicy maps an SLA policy to the type of the contract.
func SlaPolicy(p domain.SlaPolicy) gen.SlaPolicy {
	return gen.SlaPolicy{
		Priority: gen.TicketPriority(p.Priority), FirstResponseMinutes: minutes(p.FirstResponseMinutes),
		ResolutionMinutes: minutes(p.ResolutionMinutes), UpdatedAt: p.UpdatedAt,
	}
}

// SlaPolicyList maps the SLA policies to the list of the contract.
func SlaPolicyList(items []domain.SlaPolicy) gen.SlaPolicyList {
	out := gen.SlaPolicyList{Items: make([]gen.SlaPolicy, 0, len(items))}
	for _, p := range items {
		out.Items = append(out.Items, SlaPolicy(p))
	}
	return out
}

func minutes(v *int) *int32 {
	if v == nil {
		return nil
	}
	m := int32(*v) //nolint:gosec // The store limits the value to 525600.
	return &m
}

// TicketMessage maps a ticket message to the type of the contract. The model has
// no email address and no header value. For the kind customer_email it always
// has senderVerified. It returns an error if an ID is not a UUID.
func TicketMessage(m domain.TicketMessage) (gen.TicketMessage, error) {
	id, err := uuid.Parse(m.ID)
	if err != nil {
		return gen.TicketMessage{}, fmt.Errorf("the ID of a message is not a UUID: %w", err)
	}
	ticketID, err := uuid.Parse(m.TicketID)
	if err != nil {
		return gen.TicketMessage{}, fmt.Errorf("the ticket ID of a message is not a UUID: %w", err)
	}
	out := gen.TicketMessage{
		Id: id, TicketId: ticketID, Kind: gen.TicketMessageKind(m.Kind), Text: m.Body, TextTruncated: m.BodyTruncated,
		Attachments: make([]gen.TicketMessageAttachment, 0, len(m.Attachments)), CreatedAt: m.CreatedAt,
	}
	for _, a := range m.Attachments {
		out.Attachments = append(out.Attachments, gen.TicketMessageAttachment{
			ContentType: a.ContentType, Filename: a.Filename, SizeBytes: a.SizeBytes,
		})
	}
	switch m.Kind {
	case domain.KindCustomerEmail:
		if m.CustomerID != nil {
			cid, err := uuid.Parse(*m.CustomerID)
			if err != nil {
				return gen.TicketMessage{}, fmt.Errorf("the customer ID of a message is not a UUID: %w", err)
			}
			out.CustomerId = &cid
		}
		// The service always sends the value. A missing value means not verified.
		verified := m.SenderVerified != nil && *m.SenderVerified
		out.SenderVerified = &verified
	case domain.KindCustomerWeb:
		// The contract (plan 014 D17): customerId, senderVerified false, and no
		// delivery fields. The address of a web form is never verified.
		if m.CustomerID != nil {
			cid, err := uuid.Parse(*m.CustomerID)
			if err != nil {
				return gen.TicketMessage{}, fmt.Errorf("the customer ID of a message is not a UUID: %w", err)
			}
			out.CustomerId = &cid
		}
		verified := false
		out.SenderVerified = &verified
	case domain.KindAgentReply:
		out.AuthorId = m.AuthorID
		if m.AuthorType != "" {
			at := gen.TicketMessageAuthorType(m.AuthorType)
			out.AuthorType = &at
		}
		out.ActId = m.ActID
		status := gen.TicketMessageDeliveryStatus(m.DeliveryStatus)
		out.DeliveryStatus = &status
		if m.FailureCode != "" {
			code := gen.TicketReplyFailureCode(m.FailureCode)
			out.FailureCode = &code
		}
	}
	return out, nil
}
