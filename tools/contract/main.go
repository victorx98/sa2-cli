package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type operation struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

func main() {
	bundle := flag.String("bundle", "", "select the legacy, classes, student-contracts, gap-analysis, placement, student-documents, student-records, email, financial, monthly-reports, permissions, written-tests or interview-knowledge contract")
	source := flag.String("source", "", "pinned upstream OpenAPI document")
	check := flag.Bool("check", false, "check the committed snapshot")
	runtime := flag.String("runtime", "", "compare the deployed API at this origin to the CLI snapshot (read only)")
	flag.Parse()
	err := execute(*bundle, *source, *check, *runtime)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func execute(bundle, source string, check bool, runtime string) error {
	directories := []string{"contracts", "contracts/classes", "contracts/student-contracts", "contracts/gap-analysis", "contracts/placement", "contracts/student-documents", "contracts/student-records", "contracts/email", "contracts/financial", "contracts/monthly-reports", "contracts/permissions", "contracts/written-tests", "contracts/interview-knowledge"}
	switch bundle {
	case "":
		if source != "" {
			directories = directories[:1]
		}
	case "legacy":
		directories = directories[:1]
	case "classes":
		directories = directories[1:2]
	case "student-contracts":
		directories = directories[2:3]
	case "gap-analysis":
		directories = directories[3:4]
	case "placement":
		directories = directories[4:5]
	case "student-documents":
		directories = directories[5:6]
	case "student-records":
		directories = directories[6:7]
	case "email":
		directories = directories[7:8]
	case "financial":
		directories = directories[8:9]
	case "monthly-reports":
		directories = directories[9:10]
	case "permissions":
		directories = directories[10:11]
	case "written-tests":
		directories = directories[11:12]
	case "interview-knowledge":
		directories = directories[12:13]
	default:
		return errors.New("choose legacy, classes, student-contracts, gap-analysis, placement, student-documents, student-records, email, financial, monthly-reports, permissions, written-tests or interview-knowledge for -bundle")
	}
	if runtime != "" {
		if source != "" {
			return errors.New("choose -runtime or -source")
		}
		return checkRuntime(runtime, directories)
	}
	var failures []error
	for _, dir := range directories {
		if err := run(dir, source, check); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", dir, err))
		}
	}
	return errors.Join(failures...)
}

func run(dir, source string, check bool) error {
	snapshot := filepath.Join(dir, "openapi.cli.json")
	var operations []operation
	if err := readJSON(filepath.Join(dir, "operations.json"), &operations); err != nil {
		return err
	}
	if source == "" && !check {
		return errors.New("provide -source to generate the snapshot")
	}
	if source == "" {
		source = snapshot
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if source != snapshot {
		var metadata struct {
			Blob string `json:"blob"`
		}
		if err := readJSON(filepath.Join(dir, "source.json"), &metadata); err != nil {
			return err
		}
		digest := sha1.New()
		fmt.Fprintf(digest, "blob %d\x00", len(raw))
		digest.Write(raw)
		if fmt.Sprintf("%x", digest.Sum(nil)) != metadata.Blob {
			return errors.New("upstream OpenAPI Git blob differs from contracts/source.json")
		}
	}

	doc := make(map[string]any)
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&doc); err != nil {
		return err
	}
	selected, err := project(doc, operations)
	if err != nil {
		return err
	}
	formatted, err := json.MarshalIndent(selected, "", "  ")
	if err != nil {
		return err
	}
	formatted = append(formatted, '\n')
	if !check {
		return os.WriteFile(snapshot, formatted, 0644)
	}
	onDisk, err := os.ReadFile(snapshot)
	if err != nil {
		return err
	}
	if !bytes.Equal(onDisk, formatted) {
		return errors.New("CLI OpenAPI snapshot must be regenerated from the pinned source")
	}
	return nil
}

func readJSON(path string, target any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
}

func project(source map[string]any, operations []operation) (map[string]any, error) {
	if len(operations) == 0 || source["openapi"] != "3.0.0" || source["info"] == nil {
		return nil, errors.New("expected an OpenAPI 3.0.0 source and a nonempty list of operations")
	}
	paths := make(map[string]any)
	components := make(map[string]any)
	selected := map[string]any{"openapi": source["openapi"], "info": source["info"], "paths": paths, "components": components}
	p := projector{source: source, components: components}
	for _, op := range operations {
		original := object(object(source["paths"])[op.Path])
		entry := object(original[op.Method])
		if entry == nil {
			return nil, fmt.Errorf("missing operation %s %s", op.Method, op.Path)
		}
		item := object(paths[op.Path])
		if item == nil {
			item = make(map[string]any)
			paths[op.Path] = item
			if parameters, ok := original["parameters"]; ok {
				item["parameters"] = parameters
				if err := p.references(parameters); err != nil {
					return nil, err
				}
			}
		}
		if item[op.Method] != nil {
			return nil, fmt.Errorf("duplicate operation %s %s", op.Method, op.Path)
		}
		item[op.Method] = entry
		if err := p.references(entry); err != nil {
			return nil, err
		}
		security, declared := entry["security"]
		if !declared {
			security = source["security"]
			if security != nil {
				selected["security"] = security
			}
		}
		if schemes, ok := security.([]any); ok {
			for _, scheme := range schemes {
				for name := range object(scheme) {
					if err := p.include("securitySchemes", name); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	return selected, nil
}

type projector struct {
	source     map[string]any
	components map[string]any
}

func (p projector) references(value any) error {
	switch node := value.(type) {
	case map[string]any:
		for key, child := range node {
			if key != "$ref" {
				if err := p.references(child); err != nil {
					return err
				}
				continue
			}
			ref, ok := child.(string)
			parts := strings.Split(ref, "/")
			if !ok || len(parts) != 4 || parts[0] != "#" || parts[1] != "components" {
				return fmt.Errorf("unsupported OpenAPI reference %q", ref)
			}
			unescape := strings.NewReplacer("~1", "/", "~0", "~")
			if err := p.include(parts[2], unescape.Replace(parts[3])); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range node {
			if err := p.references(child); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p projector) include(kind, name string) error {
	group := object(p.components[kind])
	if group == nil {
		group = make(map[string]any)
		p.components[kind] = group
	}
	if group[name] != nil {
		return nil
	}
	component := object(object(p.source["components"])[kind])[name]
	if component == nil {
		return fmt.Errorf("OpenAPI component %s/%s is missing", kind, name)
	}
	group[name] = component
	return p.references(component)
}

func object(value any) map[string]any {
	object, _ := value.(map[string]any)
	return object
}
