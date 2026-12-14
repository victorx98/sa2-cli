package catalog

import (
	"encoding/json"
	"testing"
)

func TestCollectFieldAccess(t *testing.T) {
	schemas := map[string]json.RawMessage{"Report": json.RawMessage(`{"properties":{"createdBy":{"x-sa2-visible-roles":["admin"]},"sectionVisibility":{"x-sa2-writable-roles":["counselor"]},"publicSummary":{"type":"string"}}}`)}
	fields := collectFieldAccess(schemas, "#/components/schemas/Report")
	if len(fields) != 2 || fields["/createdBy"].VisibleRoles[0] != "admin" || fields["/sectionVisibility"].WritableRoles[0] != "counselor" {
		t.Fatalf("field rules lost: %#v", fields)
	}
}
