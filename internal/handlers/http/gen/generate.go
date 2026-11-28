// Package gen holds the server code that oapi-codegen makes from the
// Constellation helpdesk contract.
package gen

//go:generate go tool oapi-codegen -config oapi-codegen.yaml ../../../../api/openapi/Constellation.Helpdesk.openapi.yaml
