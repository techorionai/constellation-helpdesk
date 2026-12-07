package openapi_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/techorionai/constellation-platform-go/manifest"

	"github.com/techorionai/constellation-helpdesk/api/openapi"
)

const userGuidePath = "../../docs/user-guide.md"

// parseRolesTable reads the roles table of the user guide. It returns the
// permissions of each role, with the key "helpdesk:<role key>".
func parseRolesTable(doc string) (map[string][]string, error) {
	rows := map[string][]string{}
	inSection := false
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "## ") {
			inSection = strings.TrimSpace(line) == "## Roles"
			continue
		}
		if !inSection || !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if len(cells) < 2 {
			continue
		}
		role := strings.Trim(strings.TrimSpace(cells[0]), "`")
		if role == "Role" || strings.Trim(role, "-: ") == "" {
			continue
		}
		if !strings.HasPrefix(role, "helpdesk:") {
			return nil, fmt.Errorf("row %q of the roles table is not a role name with the prefix helpdesk:", role)
		}
		if _, dup := rows[role]; dup {
			return nil, fmt.Errorf("role %s is twice in the table", role)
		}
		var perms []string
		for _, p := range strings.Split(cells[1], ",") {
			p = strings.Trim(strings.TrimSpace(p), "`")
			if p != "" {
				perms = append(perms, p)
			}
		}
		rows[role] = perms
	}
	return rows, nil
}

// compareRoles returns an error when the table and the manifest roles differ.
func compareRoles(table, want map[string][]string) error {
	for role := range want {
		if _, ok := table[role]; !ok {
			return fmt.Errorf("role %s is missing in the table", role)
		}
	}
	for role, perms := range table {
		w, ok := want[role]
		if !ok {
			return fmt.Errorf("role %s is not in the manifest", role)
		}
		g := slices.Clone(perms)
		e := slices.Clone(w)
		slices.Sort(g)
		slices.Sort(e)
		if !slices.Equal(g, e) {
			return fmt.Errorf("role %s: table has %v, manifest has %v", role, g, e)
		}
	}
	return nil
}

func manifestRoles(t *testing.T) map[string][]string {
	t.Helper()
	perms, err := manifest.Load(openapi.Files, openapi.HelpdeskManifestPath)
	if err != nil {
		t.Fatalf("manifest.Load: %v", err)
	}
	want := map[string][]string{}
	for _, r := range perms.DefaultRoles {
		want[perms.App+":"+r.Key] = r.Permissions
	}
	return want
}

// U1: the roles table of docs/user-guide.md has the roles of the manifest
// with the same permissions.
func TestU1_UserGuideRolesTable(t *testing.T) {
	raw, err := os.ReadFile(userGuidePath)
	if err != nil {
		t.Fatal(err)
	}
	table, err := parseRolesTable(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	want := manifestRoles(t)
	if err := compareRoles(table, want); err != nil {
		t.Fatal(err)
	}
}

// U2: the compare function fails for a missing role, an extra role, and a
// missing permission.
func TestU2_CompareRolesFails(t *testing.T) {
	want := manifestRoles(t)
	copyTable := func() map[string][]string {
		c := map[string][]string{}
		for k, v := range want {
			c[k] = slices.Clone(v)
		}
		return c
	}
	if err := compareRoles(copyTable(), want); err != nil {
		t.Fatalf("equal tables: %v", err)
	}

	missing := copyTable()
	delete(missing, "helpdesk:viewer")
	if compareRoles(missing, want) == nil {
		t.Error("missing role: no error")
	}

	extra := copyTable()
	extra["helpdesk:owner"] = []string{"helpdesk:ticket:read"}
	if compareRoles(extra, want) == nil {
		t.Error("extra role: no error")
	}

	badRow := "## Roles\n\n| Role | Permissions |\n| ---- | ----------- |\n| `helpdsk:viewer` | `helpdesk:ticket:read` |\n"
	if _, err := parseRolesTable(badRow); err == nil || !strings.Contains(err.Error(), "helpdsk:viewer") {
		t.Errorf("bad role row: error %v does not name the row", err)
	}

	short := copyTable()
	short["helpdesk:admin"] = short["helpdesk:admin"][1:]
	if compareRoles(short, want) == nil {
		t.Error("missing permission: no error")
	}
}
