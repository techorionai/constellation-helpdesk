// Package mcp holds the MCP tools of the helpdesk service. They are primary
// adapters, as the HTTP handlers are. Each tool calls the same command or query
// as the REST handler of its operation.
package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
	// Output is the schema of the 200, 201, or 202 response.
	Output *jsonschema.Schema
}

// schemaKeys are the keywords of the OpenAPI schema that a tool schema keeps.
var schemaKeys = []string{
	"type", "format", "enum", "minLength", "maxLength", "minimum", "maximum", "pattern", "description", "default", "required", "minItems", "maxItems", "uniqueItems",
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
			// A public operation has no principal. It has no MCP tool (plan 014).
			if public, _ := raw["x-public-operation"].(bool); public {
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
		// The header Idempotency-Key of a REST call is the argument idempotencyKey
		// of a tool.
		if in, _ := pm["in"].(string); in == "header" {
			if name != "Idempotency-Key" {
				return op, fmt.Errorf("the header parameter %q is not supported", name)
			}
			name = "idempotencyKey"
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
	closeObjects(in)
	if len(required) > 0 {
		in["required"] = required
	}
	var err error
	if op.Input, err = toSchema(in); err != nil {
		return op, err
	}
	responses, _ := raw["responses"].(map[string]any)
	// A 204 response has no body. The output schema is the closed empty object,
	// and the tool returns {}.
	if _, ok := responses["204"].(map[string]any); ok {
		if op.Output, err = toSchema(map[string]any{"type": "object", "additionalProperties": false}); err != nil {
			return op, err
		}
	}
	for _, code := range []string{"200", "201", "202"} {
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
// and keeps the keywords of a JSON Schema that the tools use. It returns an
// error for a keyword that it does not know, so a change of the OpenAPI file
// never removes a check with no error. The parts of an allOf list and the
// schema itself are merged: the properties are joined and the required lists
// are joined.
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
	for _, k := range sortedKeys(m) {
		if !knownKeyword(k) {
			return nil, fmt.Errorf("the schema keyword %q is not supported", k)
		}
	}
	out := map[string]any{}
	if all, ok := m["allOf"].([]any); ok {
		for _, part := range all {
			sub, err := cleanSchema(root, part, depth+1)
			if err != nil {
				return nil, err
			}
			mergeSchema(out, sub)
		}
	}
	own := map[string]any{}
	for _, k := range schemaKeys {
		if v, ok := m[k]; ok {
			own[k] = v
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
		own["properties"] = cp
	}
	if items, ok := m["items"]; ok {
		sub, err := cleanSchema(root, items, depth+1)
		if err != nil {
			return nil, err
		}
		own["items"] = sub
	}
	mergeSchema(out, own)
	return out, nil
}

// knownKeyword tells if cleanSchema handles a keyword of a schema.
func knownKeyword(k string) bool {
	switch k {
	case "allOf", "properties", "items", "$ref":
		return true
	}
	return slices.Contains(schemaKeys, k)
}

// mergeSchema adds the keywords of src to dst. The properties and the required
// lists are joined. Another keyword of src replaces the keyword of dst.
func mergeSchema(dst, src map[string]any) {
	for k, v := range src {
		switch k {
		case "properties":
			props, _ := dst[k].(map[string]any)
			if props == nil {
				props = map[string]any{}
			}
			sp, _ := v.(map[string]any)
			for name, p := range sp {
				props[name] = p
			}
			dst[k] = props
		case "required":
			list, _ := dst[k].([]any)
			sl, _ := v.([]any)
			for _, item := range sl {
				if !slices.Contains(list, item) {
					list = append(list, item)
				}
			}
			dst[k] = list
		default:
			dst[k] = v
		}
	}
}

// closeObjects sets additionalProperties to false on each object schema that
// has properties, and on the schemas in its properties and items. A caller can
// send only the arguments that the schema names. The schema check and the
// decoder of the arguments then see the same keys.
func closeObjects(node any) {
	m, ok := node.(map[string]any)
	if !ok {
		return
	}
	if props, ok := m["properties"].(map[string]any); ok {
		m["additionalProperties"] = false
		for _, p := range props {
			closeObjects(p)
		}
	}
	if m["type"] == "object" {
		m["additionalProperties"] = false
	}
	closeObjects(m["items"])
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
