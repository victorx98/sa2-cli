package reports

import "github.com/victorx98/sa2-cli/internal/platform/catalog"

func MilestoneSchema() (any, error) {
	const path = "/api/reports/students/{studentId}/monthly-service-reports/{reportId}/milestones/{milestoneKey}"
	schema, err := catalog.RequestBody("PATCH", path)
	if err != nil {
		return nil, err
	}
	return map[string]any{"requestBody": schema, "method": "PATCH", "path": path}, nil
}
