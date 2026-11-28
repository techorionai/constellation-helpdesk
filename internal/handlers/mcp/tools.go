package mcp

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/executor"
	"github.com/techorionai/constellation-platform-go/mcpserver"

	"github.com/techorionai/constellation-helpdesk/api/openapi"
	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/app/queries"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/http/gen"
)

// AppKey is the app key of the service.
const AppKey = "helpdesk"

// Tool names.
const (
	ToolListCustomers  = "list_customers"
	ToolGetCustomer    = "get_customer"
	ToolLookupCustomer = "lookup_customer"
	ToolCreateCustomer = "create_customer"
	ToolUpdateCustomer = "update_customer"
	ToolListTickets    = "list_tickets"
	ToolGetTicket      = "get_ticket"
	ToolCreateTicket   = "create_ticket"
	ToolUpdateTicket   = "update_ticket"
)

// toolDef is the fixed data of a tool. The write tools have the audit data of
// the refused calls. A test compares Operation and Scopes with the OpenAPI file.
type toolDef struct {
	Name        string
	Operation   string
	Scopes      []string
	Description string
	// Action, TargetType, and IDProp are the audit data of a write tool. A read
	// tool has no Action. IDProp is the argument with the ID of the target. It
	// is empty for a create tool.
	Action     string
	TargetType string
	IDProp     string
}

func (d toolDef) write() bool { return d.Action != "" }

const (
	scopeCustomerRead  = "helpdesk:customer:read"
	scopeCustomerWrite = "helpdesk:customer:write"
	scopeTicketRead    = "helpdesk:ticket:read"
	scopeTicketWrite   = "helpdesk:ticket:write"
)

const invalidNote = " A bad argument gives the error code invalid_arguments."

var toolDefs = []toolDef{
	{
		Name: ToolListCustomers, Operation: "Customers_list", Scopes: []string{scopeCustomerRead},
		Description: "List the customers, newest first, one page at a time. It has no filter. To find a customer by email address, use lookup_customer. Scope: helpdesk:customer:read. Error codes: invalid_page_token, invalid_parameter, unavailable." + invalidNote,
	},
	{
		Name: ToolGetCustomer, Operation: "Customers_get", Scopes: []string{scopeCustomerRead},
		Description: "Get one customer by ID. Scope: helpdesk:customer:read. Error codes: customer_not_found, unavailable." + invalidNote,
	},
	{
		Name: ToolLookupCustomer, Operation: "Customers_lookup", Scopes: []string{scopeCustomerRead},
		Description: "Find one customer by email address. The match is exact and has no case. Scope: helpdesk:customer:read. Error codes: customer_not_found, unavailable." + invalidNote,
	},
	{
		Name: ToolCreateCustomer, Operation: "Customers_create", Scopes: []string{scopeCustomerWrite},
		Description: "Create a customer. Scope: helpdesk:customer:write. Error codes: customer_email_taken, validation_failed, unavailable." + invalidNote,
		Action:      commands.ActionCustomerCreate,
	},
	{
		Name: ToolUpdateCustomer, Operation: "Customers_update", Scopes: []string{scopeCustomerWrite},
		Description: "Change a customer. A field that is not present does not change. Scope: helpdesk:customer:write. Error codes: customer_not_found, customer_email_taken, empty_update, validation_failed, unavailable." + invalidNote,
		Action:      commands.ActionCustomerUpdate, TargetType: commands.TargetCustomer, IDProp: "customerId",
	},
	{
		Name: ToolListTickets, Operation: "Tickets_list", Scopes: []string{scopeTicketRead},
		Description: "List the tickets, newest first, one page at a time. The filters status, priority, and customerId combine with AND. Scope: helpdesk:ticket:read. Error codes: invalid_page_token, invalid_parameter, unavailable." + invalidNote,
	},
	{
		Name: ToolGetTicket, Operation: "Tickets_get", Scopes: []string{scopeTicketRead},
		Description: "Get one ticket by ID. Scope: helpdesk:ticket:read. Error codes: ticket_not_found, unavailable." + invalidNote,
	},
	{
		Name: ToolCreateTicket, Operation: "Tickets_create", Scopes: []string{scopeTicketWrite},
		Description: "Create a ticket. The status of a new ticket is open. Scope: helpdesk:ticket:write. Error codes: customer_unknown, validation_failed, unavailable." + invalidNote,
		Action:      commands.ActionTicketCreate, TargetType: commands.TargetTicket,
	},
	{
		Name: ToolUpdateTicket, Operation: "Tickets_update", Scopes: []string{scopeTicketWrite},
		Description: "Change a ticket. A field that is not present does not change. Scope: helpdesk:ticket:write. Error codes: ticket_not_found, empty_update, validation_failed, unavailable." + invalidNote,
		Action:      commands.ActionTicketUpdate, TargetType: commands.TargetTicket, IDProp: "ticketId",
	},
}

func defByName(name string) (toolDef, bool) {
	for _, d := range toolDefs {
		if d.Name == name {
			return d, true
		}
	}
	return toolDef{}, false
}

// Deps are the use cases that the tools call.
type Deps struct {
	CreateCustomer executor.ExecutorWithReturn[commands.CreateCustomer, domain.Customer]
	UpdateCustomer executor.ExecutorWithReturn[commands.UpdateCustomer, domain.Customer]
	GetCustomer    executor.ExecutorWithReturn[queries.GetCustomer, domain.Customer]
	LookupCustomer executor.ExecutorWithReturn[queries.LookupCustomer, domain.Customer]
	ListCustomers  executor.ExecutorWithReturn[queries.ListCustomers, queries.ListCustomersResult]
	CreateTicket   executor.ExecutorWithReturn[commands.CreateTicket, domain.Ticket]
	UpdateTicket   executor.ExecutorWithReturn[commands.UpdateTicket, domain.Ticket]
	GetTicket      executor.ExecutorWithReturn[queries.GetTicket, domain.Ticket]
	ListTickets    executor.ExecutorWithReturn[queries.ListTickets, queries.ListTicketsResult]
}

// Input types of the tools. The schemas come from the OpenAPI file.
type (
	listIn struct {
		PageToken *string `json:"pageToken,omitempty"`
		PageSize  *int    `json:"pageSize,omitempty"`
	}
	listTicketsIn struct {
		PageToken  *string `json:"pageToken,omitempty"`
		PageSize   *int    `json:"pageSize,omitempty"`
		Status     *string `json:"status,omitempty"`
		Priority   *string `json:"priority,omitempty"`
		CustomerID *string `json:"customerId,omitempty"`
	}
	getCustomerIn struct {
		CustomerID string `json:"customerId"`
	}
	getTicketIn struct {
		TicketID string `json:"ticketId"`
	}
	lookupIn struct {
		Email string `json:"email"`
	}
	createCustomerIn struct {
		Name  string  `json:"name"`
		Email string  `json:"email"`
		Phone *string `json:"phone,omitempty"`
	}
	updateCustomerIn struct {
		CustomerID string  `json:"customerId"`
		Name       *string `json:"name,omitempty"`
		Email      *string `json:"email,omitempty"`
		Phone      *string `json:"phone,omitempty"`
	}
	createTicketIn struct {
		Subject     string  `json:"subject"`
		Description *string `json:"description,omitempty"`
		Priority    *string `json:"priority,omitempty"`
		CustomerID  string  `json:"customerId"`
	}
	updateTicketIn struct {
		TicketID    string  `json:"ticketId"`
		Subject     *string `json:"subject,omitempty"`
		Description *string `json:"description,omitempty"`
		Priority    *string `json:"priority,omitempty"`
		Status      *string `json:"status,omitempty"`
	}
)

// Register adds the 9 tools to the server. The schemas come from the OpenAPI
// file of the service.
func Register(s *mcpserver.Server, d Deps) error {
	ops, err := loadOperations(openapi.Spec)
	if err != nil {
		return fmt.Errorf("read the tool schemas: %w", err)
	}
	for _, def := range toolDefs {
		if _, ok := ops[def.Operation]; !ok {
			return fmt.Errorf("the OpenAPI file has no operation %s", def.Operation)
		}
	}
	spec := func(name string) mcpserver.ToolSpec {
		def, _ := defByName(name)
		op := ops[def.Operation]
		return mcpserver.ToolSpec{
			Name: def.Name, Description: def.Description, Scopes: def.Scopes,
			ReadOnly: !def.write(), InputSchema: op.Input, OutputSchema: op.Output,
		}
	}
	return errors.Join(
		mcpserver.AddTool(s, spec(ToolListCustomers), d.listCustomers),
		mcpserver.AddTool(s, spec(ToolGetCustomer), d.getCustomer),
		mcpserver.AddTool(s, spec(ToolLookupCustomer), d.lookupCustomer),
		mcpserver.AddTool(s, spec(ToolCreateCustomer), d.createCustomer),
		mcpserver.AddTool(s, spec(ToolUpdateCustomer), d.updateCustomer),
		mcpserver.AddTool(s, spec(ToolListTickets), d.listTickets),
		mcpserver.AddTool(s, spec(ToolGetTicket), d.getTicket),
		mcpserver.AddTool(s, spec(ToolCreateTicket), d.createTicket),
		mcpserver.AddTool(s, spec(ToolUpdateTicket), d.updateTicket),
	)
}

func (d Deps) listCustomers(ctx context.Context, _ auth.Principal, in listIn) (gen.CustomerPage, error) {
	q := queries.ListCustomers{PageSize: in.PageSize}
	if in.PageToken != nil {
		q.PageToken = *in.PageToken
	}
	res, err := d.ListCustomers.Execute(commands.WithChannel(ctx, commands.ChannelMCP), q)
	if err != nil {
		return gen.CustomerPage{}, toolError(ToolListCustomers, err)
	}
	items := make([]gen.Customer, 0, len(res.Items))
	for _, c := range res.Items {
		items = append(items, customerToAPI(c))
	}
	page := gen.CustomerPage{Items: items}
	if res.NextPageToken != "" {
		next := res.NextPageToken
		page.NextPageToken = &next
	}
	return page, nil
}

func (d Deps) getCustomer(ctx context.Context, _ auth.Principal, in getCustomerIn) (gen.Customer, error) {
	c, err := d.GetCustomer.Execute(commands.WithChannel(ctx, commands.ChannelMCP), queries.GetCustomer{ID: canonicalID(in.CustomerID)})
	if err != nil {
		return gen.Customer{}, toolError(ToolGetCustomer, err)
	}
	return customerToAPI(c), nil
}

func (d Deps) lookupCustomer(ctx context.Context, _ auth.Principal, in lookupIn) (gen.Customer, error) {
	c, err := d.LookupCustomer.Execute(commands.WithChannel(ctx, commands.ChannelMCP), queries.LookupCustomer{Email: in.Email})
	if err != nil {
		return gen.Customer{}, toolError(ToolLookupCustomer, err)
	}
	return customerToAPI(c), nil
}

func (d Deps) createCustomer(ctx context.Context, p auth.Principal, in createCustomerIn) (gen.Customer, error) {
	c, err := d.CreateCustomer.Execute(commands.WithChannel(ctx, commands.ChannelMCP), commands.CreateCustomer{
		Input:     domain.NewCustomerInput{Name: in.Name, Email: in.Email, Phone: in.Phone},
		Principal: p,
	})
	if err != nil {
		return gen.Customer{}, toolError(ToolCreateCustomer, err)
	}
	return customerToAPI(c), nil
}

func (d Deps) updateCustomer(ctx context.Context, p auth.Principal, in updateCustomerIn) (gen.Customer, error) {
	c, err := d.UpdateCustomer.Execute(commands.WithChannel(ctx, commands.ChannelMCP), commands.UpdateCustomer{
		ID:        canonicalID(in.CustomerID),
		Input:     domain.UpdateCustomerInput{Name: in.Name, Email: in.Email, Phone: in.Phone},
		Principal: p,
	})
	if err != nil {
		return gen.Customer{}, toolError(ToolUpdateCustomer, err)
	}
	return customerToAPI(c), nil
}

func (d Deps) listTickets(ctx context.Context, _ auth.Principal, in listTicketsIn) (gen.TicketPage, error) {
	q := queries.ListTickets{PageSize: in.PageSize, Status: in.Status, Priority: in.Priority}
	if in.CustomerID != nil {
		id := canonicalID(*in.CustomerID)
		q.CustomerID = &id
	}
	if in.PageToken != nil {
		q.PageToken = *in.PageToken
	}
	res, err := d.ListTickets.Execute(commands.WithChannel(ctx, commands.ChannelMCP), q)
	if err != nil {
		return gen.TicketPage{}, toolError(ToolListTickets, err)
	}
	items := make([]gen.Ticket, 0, len(res.Items))
	for _, t := range res.Items {
		items = append(items, ticketToAPI(t))
	}
	page := gen.TicketPage{Items: items}
	if res.NextPageToken != "" {
		next := res.NextPageToken
		page.NextPageToken = &next
	}
	return page, nil
}

func (d Deps) getTicket(ctx context.Context, _ auth.Principal, in getTicketIn) (gen.Ticket, error) {
	t, err := d.GetTicket.Execute(commands.WithChannel(ctx, commands.ChannelMCP), queries.GetTicket{ID: canonicalID(in.TicketID)})
	if err != nil {
		return gen.Ticket{}, toolError(ToolGetTicket, err)
	}
	return ticketToAPI(t), nil
}

func (d Deps) createTicket(ctx context.Context, p auth.Principal, in createTicketIn) (gen.Ticket, error) {
	t, err := d.CreateTicket.Execute(commands.WithChannel(ctx, commands.ChannelMCP), commands.CreateTicket{
		Input: domain.NewTicketInput{
			Subject: in.Subject, Description: in.Description, Priority: priorityPtr(in.Priority),
			CustomerID: canonicalID(in.CustomerID),
		},
		Principal: p,
	})
	if err != nil {
		return gen.Ticket{}, toolError(ToolCreateTicket, err)
	}
	return ticketToAPI(t), nil
}

func (d Deps) updateTicket(ctx context.Context, p auth.Principal, in updateTicketIn) (gen.Ticket, error) {
	t, err := d.UpdateTicket.Execute(commands.WithChannel(ctx, commands.ChannelMCP), commands.UpdateTicket{
		ID: canonicalID(in.TicketID),
		Input: domain.UpdateTicketInput{
			Subject: in.Subject, Description: in.Description,
			Priority: priorityPtr(in.Priority), Status: statusPtr(in.Status),
		},
		Principal: p,
	})
	if err != nil {
		return gen.Ticket{}, toolError(ToolUpdateTicket, err)
	}
	return ticketToAPI(t), nil
}

// canonicalID returns an ID in lower case text form. The schema pattern lets only
// this form in, so the value does not change.
func canonicalID(s string) string {
	if id, err := uuid.Parse(s); err == nil {
		return id.String()
	}
	return s
}

func customerToAPI(c domain.Customer) gen.Customer {
	id, _ := uuid.Parse(c.ID) // The store gives IDs that are UUIDs.
	return gen.Customer{
		Id: id, Name: c.Name, Email: c.Email, Phone: c.Phone, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

func ticketToAPI(t domain.Ticket) gen.Ticket {
	id, _ := uuid.Parse(t.ID) // The store gives IDs that are UUIDs.
	customerID, _ := uuid.Parse(t.CustomerID)
	return gen.Ticket{
		Id: id, Number: t.Number, Subject: t.Subject, Description: t.Description,
		Status: gen.TicketStatus(t.Status), Priority: gen.TicketPriority(t.Priority),
		CustomerId: customerID, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func priorityPtr(p *string) *domain.TicketPriority {
	if p == nil {
		return nil
	}
	v := domain.TicketPriority(*p)
	return &v
}

func statusPtr(s *string) *domain.TicketStatus {
	if s == nil {
		return nil
	}
	v := domain.TicketStatus(*s)
	return &v
}

// Error codes of the tools.
const (
	// CodeInvalidArguments is the code of a bad argument. The mcpserver package
	// uses it for the schema check.
	CodeInvalidArguments = "invalid_arguments"
	codeInvalidRequest   = "invalid_request"
)

// toolError maps an error of a command or of a query to a ToolError with the
// code of the contract. An error that is not an application error stays as it
// is. The mcpserver package logs it and gives the caller the code internal.
func toolError(tool string, err error) error {
	if ve, ok := apperrors.AsValidationError(err); ok {
		te := &mcpserver.ToolError{Code: ve.Code, Message: "The content of the request is not valid."}
		for _, f := range ve.Fields {
			te.Fields = append(te.Fields, mcpserver.FieldError{Field: f.Field, Code: f.Code, Message: f.Message})
		}
		return te
	}
	if pe, ok := apperrors.AsProblem(err); ok {
		// The address check of the lookup is a bad argument. The error has no
		// value of the request.
		if tool == ToolLookupCustomer && pe.Code == codeInvalidRequest {
			return &mcpserver.ToolError{
				Code: CodeInvalidArguments, Message: "The arguments are not valid.",
				Fields: []mcpserver.FieldError{{Field: "/email", Code: "invalid_value", Message: "The email address is not valid."}},
			}
		}
		return &mcpserver.ToolError{Code: pe.Code, Message: pe.Detail}
	}
	return err
}
