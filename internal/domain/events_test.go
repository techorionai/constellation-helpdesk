package domain_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/techorionai/constellation-helpdesk/api/openapi"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

const customerID = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"

// dataSchema compiles the dataSchema of an event type of the embedded
// registration file.
func dataSchema(t *testing.T, eventType string) *jsonschema.Schema {
	t.Helper()
	raw, err := openapi.Files.ReadFile(openapi.HelpdeskEventTypesPath)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		EventTypes []struct {
			Type       string          `json:"type"`
			DataSchema json.RawMessage `json:"dataSchema"`
		} `json:"eventTypes"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for _, et := range file.EventTypes {
		if et.Type != eventType {
			continue
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(et.DataSchema))
		if err != nil {
			t.Fatal(err)
		}
		c := jsonschema.NewCompiler()
		c.AssertFormat()
		url := "mem:///" + eventType + ".json"
		if err := c.AddResource(url, doc); err != nil {
			t.Fatal(err)
		}
		s, err := c.Compile(url)
		if err != nil {
			t.Fatalf("compile the schema of %s: %v", eventType, err)
		}
		return s
	}
	t.Fatalf("the registration file has no event type %s", eventType)
	return nil
}

func instance(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// U3: the event data has no personal data. The subject is customers/<id>.
func TestU3_EventData(t *testing.T) {
	created, err := json.Marshal(domain.CustomerCreatedData{CustomerID: customerID})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := json.Marshal(domain.CustomerUpdatedData{CustomerID: customerID, ChangedFields: []string{"email", "phone"}})
	if err != nil {
		t.Fatal(err)
	}
	if string(created) != `{"customerId":"`+customerID+`"}` {
		t.Fatalf("created data = %s", created)
	}
	if string(updated) != `{"customerId":"`+customerID+`","changedFields":["email","phone"]}` {
		t.Fatalf("updated data = %s", updated)
	}
	for _, text := range []string{string(created), string(updated)} {
		for _, personal := range []string{"@", "Ada", "phone\":", "name\":", "email\":"} {
			if strings.Contains(text, personal) {
				t.Errorf("the data %s has the text %q", text, personal)
			}
		}
	}
	if got := domain.CustomerSubject(customerID); got != "customers/"+customerID {
		t.Fatalf("subject = %q", got)
	}
}

// U11: each event data value of the domain is valid against the dataSchema of
// the contract. Each bad value is invalid.
func TestU11_EventDataSchema(t *testing.T) {
	createdSchema := dataSchema(t, domain.EventCustomerCreated)
	updatedSchema := dataSchema(t, domain.EventCustomerUpdated)

	valid := []struct {
		schema *jsonschema.Schema
		value  any
	}{
		{createdSchema, domain.CustomerCreatedData{CustomerID: customerID}},
		{updatedSchema, domain.CustomerUpdatedData{CustomerID: customerID, ChangedFields: []string{"name"}}},
		{updatedSchema, domain.CustomerUpdatedData{CustomerID: customerID, ChangedFields: []string{"name", "email", "phone"}}},
	}
	for i, tc := range valid {
		if err := tc.schema.Validate(instance(t, tc.value)); err != nil {
			t.Errorf("valid value %d is invalid: %v", i, err)
		}
	}

	invalid := []struct {
		name   string
		schema *jsonschema.Schema
		value  any
	}{
		{"empty changedFields", updatedSchema, map[string]any{"customerId": customerID, "changedFields": []string{}}},
		{"duplicate item", updatedSchema, map[string]any{"customerId": customerID, "changedFields": []string{"name", "name"}}},
		{"item that is not a field", updatedSchema, map[string]any{"customerId": customerID, "changedFields": []string{"id"}}},
		{"unknown property", updatedSchema, map[string]any{"customerId": customerID, "changedFields": []string{"name"}, "email": "a@b.example"}},
		{"unknown property in created", createdSchema, map[string]any{"customerId": customerID, "email": "a@b.example"}},
		{"customer ID in upper case", createdSchema, map[string]any{"customerId": strings.ToUpper(customerID)}},
		{"no customer ID", createdSchema, map[string]any{}},
	}
	for _, tc := range invalid {
		if err := tc.schema.Validate(instance(t, tc.value)); err == nil {
			t.Errorf("%s: the value is valid, want invalid", tc.name)
		}
	}
}
