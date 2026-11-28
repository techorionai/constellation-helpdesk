// Package mcp holds the MCP tools of the helpdesk service. They are primary
// adapters, as the HTTP handlers are. Each tool calls the same command or query
// as the REST handler of its operation.
package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"gopkg.in/yaml.v3"
)

// operation is the data of one operation of the OpenAPI file.
type operation struct {
	// Scopes are the values of x-required-scopes.
	Scopes []string
	// Input is the input schema of a tool: one object with the path
	// parameters, the query parameters, and the properties of the request body.
	Input *jsonschema.Schema
	// Output is the schema of the 200 or 201 response.
	Output *jsonschema.Schema
}

// schemaKeys are the keywords of the OpenAPI schema that a tool schema keeps.
var schemaKeys = []string{
	"type", "format", "enum", "minLength", "maxLength", "minimum", "maximum", "pattern", "description", "default", "required",
}

// loadOperations reads the operations of the OpenAPI file by operationId.
func loadOperations(spec []byte) (map[string]operation, error) {
	var root map[string]any
	if err := yaml.Unmarshal(spec, &root); err != nil {
		return nil, fmt.Errorf("read the OpenAPI file: %w", err)
	}
	paths, _ := root["paths"].(map[string]any)
	ops := map[string]operation{}
	var errs []error
	for _, path := range sortedKeys(paths) {
		item, _ := paths[path].(map[string]any)
		for _, method := range sortedKeys(item) {
			raw, ok := item[method].(map[string]any)
			if !ok {
				continue
			}
			id, _ := raw["operationId"].(string)
			if id == "" {
				continue
			}
			op, err := buildOperation(root, raw)
			if err != nil {
				errs = append(errs, fmt.Errorf("operation %s: %w", id, err))
				continue
			}
			ops[id] = op
		}
	}
	return ops, errors.Join(errs...)
}

func buildOperation(root, raw map[string]any) (operation, error) {
	var op operation
	if list, ok := raw["x-required-scopes"].([]any); ok {
		for _, s := range list {
			if str, ok := s.(string); ok {
				op.Scopes = append(op.Scopes, str)
			}
		}
	}
	in := map[string]any{"type": "object"}
	props := map[string]any{}
	var required []any
	params, _ := raw["parameters"].([]any)
	for _, p := range params {
		param, err := resolve(root, p, 0)
		if err != nil {
			return op, err
		}
		pm, _ := param.(map[string]any)
		name, _ := pm["name"].(string)
		if name == "" {
			return op, errors.New("a parameter has no name")
		}
		schema, err := cleanSchema(root, pm["schema"], 0)
		if err != nil {
			return op, err
		}
		if d, ok := pm["description"].(string); ok && d != "" {
			schema["description"] = d
		}
		props[name] = schema
		if req, _ := pm["required"].(bool); req {
			required = append(required, name)
		}
	}
	if body, ok := raw["requestBody"].(map[string]any); ok {
		bs, err := cleanSchema(root, jsonSchemaOf(body["content"]), 0)
		if err != nil {
			return op, err
		}
		if bp, ok := bs["properties"].(map[string]any); ok {
			for k, v := range bp {
				props[k] = v
			}
		}
		if br, ok := bs["required"].([]any); ok {
			required = append(required, br...)
		}
	}
	in["properties"] = props
	if len(required) > 0 {
		in["required"] = required
	}
	var err error
	if op.Input, err = toSchema(in); err != nil {
		return op, err
	}
	responses, _ := raw["responses"].(map[string]any)
	for _, code := range []string{"200", "201"} {
		resp, ok := responses[code].(map[string]any)
		if !ok {
			continue
		}
		out, err := cleanSchema(root, jsonSchemaOf(resp["content"]), 0)
		if err != nil {
			return op, err
		}
		if op.Output, err = toSchema(out); err != nil {
			return op, err
		}
	}
	return op, nil
}

// jsonSchemaOf returns the schema of the content type application/json.
func jsonSchemaOf(content any) any {
	m, _ := content.(map[string]any)
	j, _ := m["application/json"].(map[string]any)
	return j["schema"]
}

func toSchema(m map[string]any) (*jsonschema.Schema, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// resolve follows a $ref of the file.
func resolve(root map[string]any, node any, depth int) (any, error) {
	if depth > 16 {
		return nil, errors.New("too many references")
	}
	m, ok := node.(map[string]any)
	if !ok {
		return node, nil
	}
	ref, ok := m["$ref"].(string)
	if !ok {
		return node, nil
	}
	path, found := strings.CutPrefix(ref, "#/")
	if !found {
		return nil, fmt.Errorf("reference %q is not local", ref)
	}
	var cur any = root
	for _, part := range strings.Split(path, "/") {
		cm, ok := cur.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("reference %q is not found", ref)
		}
		if cur, ok = cm[part]; !ok {
			return nil, fmt.Errorf("reference %q is not found", ref)
		}
	}
	return resolve(root, cur, depth+1)
}

// cleanSchema resolves the references and the allOf lists of an OpenAPI schema
// and keeps the keywords of a JSON Schema that the tools use.
func cleanSchema(root map[string]any, node any, depth int) (map[string]any, error) {
	if depth > 16 {
		return nil, errors.New("schema is too deep")
	}
	resolved, err := resolve(root, node, 0)
	if err != nil {
		return nil, err
	}
	m, ok := resolved.(map[string]any)
	if !ok {
		return nil, errors.New("a schema is not an object")
	}
	out := map[string]any{}
	if all, ok := m["allOf"].([]any); ok {
		for _, part := range all {
			sub, err := cleanSchema(root, part, depth+1)
			if err != nil {
				return nil, err
			}
			for k, v := range sub {
				out[k] = v
			}
		}
	}
	for _, k := range schemaKeys {
		if v, ok := m[k]; ok {
			out[k] = v
		}
	}
	if props, ok := m["properties"].(map[string]any); ok {
		cp := map[string]any{}
		for name, p := range props {
			sub, err := cleanSchema(root, p, depth+1)
			if err != nil {
				return nil, err
			}
			cp[name] = sub
		}
		out["properties"] = cp
	}
	if items, ok := m["items"]; ok {
		sub, err := cleanSchema(root, items, depth+1)
		if err != nil {
			return nil, err
		}
		out["items"] = sub
	}
	return out, nil
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
