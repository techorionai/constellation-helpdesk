// Package openapi holds the copies of the files of constellation-contracts
// that the service reads at run time: the OpenAPI file, for the
// x-required-scopes values of the operations, the permission manifest of the
// helpdesk service, and the event type registration of the helpdesk service.
package openapi

import "embed"

// Spec is the OpenAPI file of constellation-contracts.
//
//go:embed Constellation.Helpdesk.openapi.yaml
var Spec []byte

// Files holds the permission manifest as helpdesk-manifest.json and the event
// type registration as helpdesk-event-types.json.
//
//go:embed helpdesk-manifest.json helpdesk-event-types.json
var Files embed.FS

// Paths of the files in Files.
const (
	// HelpdeskManifestPath is the path of the permission manifest.
	HelpdeskManifestPath = "helpdesk-manifest.json"
	// HelpdeskEventTypesPath is the path of the event type registration.
	HelpdeskEventTypesPath = "helpdesk-event-types.json"
)
