package domain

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
