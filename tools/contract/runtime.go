package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/victorx98/sa2-cli/internal/platform/api"
)

// Check the advertised wire contract independently of release metadata and other clients' routes.
func checkRuntime(target string, directories []string) error {
	origin, err := api.Origin(target)
	if err != nil {
		return err
	}
	res, err := api.NewHTTPClient().Get(origin + "/api/docs-json")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("OpenAPI returned HTTP %d", res.StatusCode)
	}
	const maxDocument = 16 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxDocument+1))
	if err != nil {
		return err
	}
	if len(raw) > maxDocument {
		return errors.New("runtime OpenAPI exceeds 16 MiB")
	}
	var live map[string]any
	if err := json.Unmarshal(raw, &live); err != nil {
		return err
	}
	var total int
	var failures []error
	for _, dir := range directories {
		var operations []operation
		if err := readJSON(filepath.Join(dir, "operations.json"), &operations); err != nil {
			return err
		}
		var pinned map[string]any
		if err := readJSON(filepath.Join(dir, "openapi.cli.json"), &pinned); err != nil {
			return err
		}
		if err := compareOperations(operations, pinned, live); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", dir, err))
		}
		total += len(operations)
	}
	if err := errors.Join(failures...); err != nil {
		return err
	}
	fmt.Printf("%s: all %d CLI operations match\n", origin, total)
	return nil
}

func compareOperations(operations []operation, pinned, live map[string]any) error {
	if len(operations) == 0 {
		return errors.New("empty CLI operation list")
	}
	var differences []error
	publishedAccess := publishesOperationAccess(live)
	for _, op := range operations {
		label := strings.ToUpper(op.Method) + " " + op.Path
		want, err := project(pinned, []operation{op})
		if err != nil {
			return fmt.Errorf("CLI snapshot: %w", err)
		}
		got, err := project(live, []operation{op})
		if err != nil {
			differences = append(differences, fmt.Errorf("%s: %w", label, err))
			continue
		}
		delete(want, "info")
		delete(got, "info")
		expected := object(wireShape(want, "", false))
		actual := object(wireShape(got, "", false))
		if !publishedAccess {
			omitUnpublishedAccess(expected, actual, op)
		}
		if !reflect.DeepEqual(expected, actual) {
			differences = append(differences, fmt.Errorf("%s: deployed contract differs", label))
		}
	}
	return errors.Join(differences...)
}

func publishesOperationAccess(doc map[string]any) bool {
	for _, path := range object(doc["paths"]) {
		for _, operation := range object(path) {
			if _, ok := object(operation)["x-sa2-access"]; ok {
				return true
			}
		}
	}
	return false
}

// The API generator enriches the CLI snapshot with access rules that live
// Swagger may omit. Compare published rules and keep the pinned document intact.
func omitUnpublishedAccess(expected, actual map[string]any, op operation) {
	operationSchema := func(doc map[string]any) map[string]any {
		return object(object(object(doc["paths"])[op.Path])[op.Method])
	}
	delete(operationSchema(expected), "x-sa2-access")
	schemas := func(doc map[string]any) map[string]any {
		return object(object(doc["components"])["schemas"])
	}
	liveSchemas := schemas(actual)
	for name, schema := range schemas(expected) {
		properties := object(object(liveSchemas[name])["properties"])
		for field, property := range object(object(schema)["properties"]) {
			for _, annotation := range []string{"x-sa2-visible-roles", "x-sa2-masked-roles", "x-sa2-writable-roles"} {
				if _, published := object(properties[field])[annotation]; !published {
					delete(object(property), annotation)
				}
			}
		}
	}
}

// Names inside properties, schemas and similar dictionaries can themselves be "description".
func wireShape(value any, field string, names bool) any {
	switch node := value.(type) {
	case map[string]any:
		out := make(map[string]any)
		for key, child := range node {
			if !names {
				switch key {
				case "description", "summary", "title", "examples", "example", "tags", "operationId", "externalDocs":
					continue
				case "properties", "schemas", "responses", "headers", "content", "paths", "securitySchemes":
					out[key] = wireShape(child, key, true)
					continue
				}
			}
			out[key] = wireShape(child, key, false)
		}
		return out
	case []any:
		out := make([]any, len(node))
		for i, item := range node {
			out[i] = wireShape(item, "", false)
		}
		switch field {
		case "parameters", "required", "enum":
			ordered := make([]string, len(out))
			for i, item := range out {
				b, _ := json.Marshal(item)
				ordered[i] = string(b)
			}
			sort.Strings(ordered)
			return ordered
		}
		return out
	default:
		return value
	}
}
