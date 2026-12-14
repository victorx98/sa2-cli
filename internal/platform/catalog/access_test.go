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

func TestCollectNestedFieldAccess(t *testing.T) {
	schemas := map[string]json.RawMessage{
		"ContractList": json.RawMessage(`{"properties":{"data":{"items":{"$ref":"#/components/schemas/Contract"}}}}`),
		"Contract":     json.RawMessage(`{"properties":{"status":{"x-sa2-visible-roles":["admin"],"x-sa2-masked-roles":["student"]}}}`),
	}
	fields := collectFieldAccess(schemas, "#/components/schemas/ContractList")
	status := fields["/data/*/status"]
	if len(status.VisibleRoles) != 1 || status.VisibleRoles[0] != "admin" || len(status.MaskedRoles) != 1 || status.MaskedRoles[0] != "student" {
		t.Fatalf("nested field rule lost: %#v", fields)
	}
}

func TestPinnedStudentPermissionOperations(t *testing.T) {
	operations, err := AccessOperations("")
	if err != nil {
		t.Fatal(err)
	}
	foundProfile, foundContract := false, false
	for _, operation := range operations {
		switch operation.ID {
		case "StudentProfileController_getProfile":
			if len(operation.Access) == 0 || len(operation.Fields["/status"].MaskedRoles) == 0 {
				t.Fatalf("student profile access metadata missing: %#v", operation)
			}
			foundProfile = true
		case "ContractsController_getStudentContractsWithStats":
			if len(operation.Fields["/data/*/status"].VisibleRoles) == 0 {
				t.Fatalf("nested contract access metadata missing: %#v", operation)
			}
			foundContract = true
		}
	}
	if !foundProfile || !foundContract {
		t.Fatalf("permission operations missing: profile=%t contract=%t", foundProfile, foundContract)
	}
}
