package contracts

import _ "embed"

//go:embed openapi.cli.json
var OpenAPI []byte

//go:embed student-contracts/openapi.cli.json
var StudentContractsOpenAPI []byte

//go:embed gap-analysis/openapi.cli.json
var GapAnalysisOpenAPI []byte

//go:embed placement/openapi.cli.json
var PlacementOpenAPI []byte

//go:embed student-documents/openapi.cli.json
var StudentDocumentsOpenAPI []byte

//go:embed student-records/openapi.cli.json
var StudentRecordsOpenAPI []byte

//go:embed email/openapi.cli.json
var EmailOpenAPI []byte

//go:embed financial/openapi.cli.json
var FinancialOpenAPI []byte

//go:embed monthly-reports/openapi.cli.json
var MonthlyReportsOpenAPI []byte

//go:embed permissions/openapi.cli.json
var PermissionsOpenAPI []byte

//go:embed written-tests/openapi.cli.json
var WrittenTestsOpenAPI []byte

//go:embed interview-knowledge/openapi.cli.json
var InterviewKnowledgeOpenAPI []byte
