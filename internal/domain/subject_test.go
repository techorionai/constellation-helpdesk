package domain_test

import (
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/techorionai/constellation-helpdesk/api/openapi"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

// subjectPattern reads the pattern of the subject property of an event model of
// the embedded OpenAPI file.
func subjectPattern(t *testing.T, model string) *regexp.Regexp {
	t.Helper()
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Pattern string `yaml:"pattern"`
				} `yaml:"properties"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(openapi.Spec, &doc); err != nil {
		t.Fatal(err)
	}
	schema, ok := doc.Components.Schemas[model]
	if !ok {
		t.Fatalf("the OpenAPI file has no schema %s", model)
	}
	pattern := schema.Properties["subject"].Pattern
	if pattern == "" {
		t.Fatalf("the schema %s has no subject pattern", model)
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		t.Fatal(err)
	}
	return re
}

// U2: the subject of each helpdesk event matches the subject pattern of the
// contract. A subject with an upper case ID does not match.
func TestU2_EventSubjectPattern(t *testing.T) {
	const id = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"
	tests := []struct {
		eventType string
		model     string
		subject   func(string) string
	}{
		{domain.EventTicketCreated, "TicketCreatedEvent", domain.TicketSubject},
		{domain.EventTicketUpdated, "TicketUpdatedEvent", domain.TicketSubject},
		{domain.EventTicketStatusChanged, "TicketStatusChangedEvent", domain.TicketSubject},
		{domain.EventCustomerCreated, "CustomerCreatedEvent", domain.CustomerSubject},
		{domain.EventCustomerUpdated, "CustomerUpdatedEvent", domain.CustomerSubject},
	}
	for _, tc := range tests {
		t.Run(tc.eventType, func(t *testing.T) {
			re := subjectPattern(t, tc.model)
			if got := tc.subject(id); !re.MatchString(got) {
				t.Errorf("subject %q does not match %s", got, re)
			}
			if got := tc.subject(strings.ToUpper(id)); re.MatchString(got) {
				t.Errorf("subject %q matches %s, want no match", got, re)
			}
		})
	}
}
