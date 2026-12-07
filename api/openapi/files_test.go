package openapi_test

import (
	"os"
	"strings"
	"testing"

	"github.com/techorionai/constellation-platform-go/eventtypes"
	"github.com/techorionai/constellation-platform-go/manifest"

	"github.com/techorionai/constellation-helpdesk/api/openapi"
)

// U10: the embedded manifest and the embedded event type registration load
// with the checks of platform-go. The registration has 10 event types (U1).
func TestU10_EmbeddedFiles(t *testing.T) {
	perms, err := manifest.Load(openapi.Files, openapi.HelpdeskManifestPath)
	if err != nil {
		t.Fatalf("manifest.Load: %v", err)
	}
	if perms.App != "helpdesk" || len(perms.Permissions) != 7 || len(perms.DefaultRoles) != 3 {
		t.Fatalf("manifest = %+v", perms)
	}

	reg, err := eventtypes.Load(openapi.Files, openapi.HelpdeskEventTypesPath)
	if err != nil {
		t.Fatalf("eventtypes.Load: %v", err)
	}
	if reg.App != "helpdesk" || reg.Source != "/helpdesk" || len(reg.EventTypes) != 10 {
		t.Fatalf("registration: app = %q, source = %q, types = %v", reg.App, reg.Source, reg.Types())
	}
}

// The version file names the tag of the copied contract files.
func TestContractsVersion(t *testing.T) {
	raw, err := os.ReadFile("CONTRACTS_VERSION")
	if err != nil {
		t.Fatal(err)
	}
	v := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(v, "v") || strings.Count(v, ".") != 2 {
		t.Fatalf("CONTRACTS_VERSION = %q", v)
	}
	// U1: the copies are the files of the release v0.22.0.
	if v != "v0.22.0" {
		t.Fatalf("CONTRACTS_VERSION = %q, want v0.22.0", v)
	}
}
