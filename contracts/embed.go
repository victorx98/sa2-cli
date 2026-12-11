package contracts

import _ "embed"

//go:embed openapi.cli.json
var OpenAPI []byte

//go:embed student-contracts/openapi.cli.json
var StudentContractsOpenAPI []byte

//go:embed gap-analysis/openapi.cli.json
var GapAnalysisOpenAPI []byte

//go:embed student-documents/openapi.cli.json
var StudentDocumentsOpenAPI []byte
