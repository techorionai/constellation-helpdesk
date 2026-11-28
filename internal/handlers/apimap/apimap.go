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
	return gen.Ticket{
		Id: id, Number: t.Number, Subject: t.Subject, Description: t.Description,
		Status: gen.TicketStatus(t.Status), Priority: gen.TicketPriority(t.Priority),
		CustomerId: customerID, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}, nil
}
