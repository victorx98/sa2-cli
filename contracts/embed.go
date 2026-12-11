package contracts

import _ "embed"

//go:embed openapi.cli.json
var OpenAPI []byte

//go:embed student-contracts/openapi.cli.json
var StudentContractsOpenAPI []byte
