package parser

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const refSpec = `openapi: 3.0.3
info: {title: t, version: "1"}
paths:
  /pets/{petId}:
    parameters:
      - $ref: '#/components/parameters/PetId'
      - {name: verbose, in: query, schema: {type: boolean}}
    put:
      parameters:
        - {name: verbose, in: query, required: true, schema: {type: string}}
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/Pet'}
            examples:
              b: {value: {name: second}}
              a: {value: {name: first}}
      responses:
        "200": {$ref: '#/components/responses/PetOK'}
components:
  parameters:
    PetId: {name: petId, in: path, required: true, schema: {type: integer, minimum: 1}}
  responses:
    PetOK:
      description: ok
      content:
        application/json:
          schema: {$ref: '#/components/schemas/Pet'}
  schemas:
    Pet:
      type: object
      required: [name]
      properties:
        name: {type: string, minLength: 1}
        parent: {$ref: '#/components/schemas/Pet'}
`

func parseOne(t *testing.T, spec string) Endpoint {
	t.Helper()
	ps, err := NewParser().Parse(context.Background(), []byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if len(ps.Endpoints) != 1 {
		t.Fatalf("endpoints = %d, want 1", len(ps.Endpoints))
	}
	return ps.Endpoints[0]
}

func TestParse_InlinesReferences(t *testing.T) {
	ep := parseOne(t, refSpec)
	for name, raw := range map[string]json.RawMessage{
		"parameters": ep.ParametersJSON, "request": ep.RequestSchemaJSON, "responses": ep.ResponseSchemaJSON,
	} {
		if strings.Contains(string(raw), `"$ref"`) {
			t.Errorf("%s still contains $ref: %s", name, raw)
		}
	}

	var req map[string]struct {
		Schema struct {
			Required   []string                   `json:"required"`
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"schema"`
		Example map[string]any `json:"example"`
	}
	if err := json.Unmarshal(ep.RequestSchemaJSON, &req); err != nil {
		t.Fatal(err)
	}
	body := req["application/json"]
	if len(body.Schema.Required) != 1 || body.Schema.Properties["name"] == nil {
		t.Fatalf("request schema not inlined: %s", ep.RequestSchemaJSON)
	}
	if body.Example["name"] != "first" {
		t.Fatalf("example = %v, want the first named example (sorted) folded in", body.Example)
	}
	if !strings.Contains(string(body.Schema.Properties["parent"]), recursionStubDescription) {
		t.Fatalf("recursive property must be truncated with a stub: %s", body.Schema.Properties["parent"])
	}

	if !strings.Contains(string(ep.ResponseSchemaJSON), `"minLength":1`) {
		t.Fatalf("response object reference not inlined: %s", ep.ResponseSchemaJSON)
	}
}

func TestParse_OperationParameterOverridesPathParameter(t *testing.T) {
	ep := parseOne(t, refSpec)
	var params []struct {
		Name     string `json:"name"`
		In       string `json:"in"`
		Required bool   `json:"required"`
		Schema   struct {
			Type    string   `json:"type"`
			Minimum *float64 `json:"minimum"`
		} `json:"schema"`
	}
	if err := json.Unmarshal(ep.ParametersJSON, &params); err != nil {
		t.Fatal(err)
	}
	byName := map[string]int{}
	for i, p := range params {
		byName[p.Name] = i
	}
	if len(params) != 2 {
		t.Fatalf("params = %+v, want petId + one verbose", params)
	}
	if v := params[byName["verbose"]]; !v.Required || v.Schema.Type != "string" {
		t.Fatalf("verbose = %+v, want the operation-level definition", v)
	}
	if p := params[byName["petId"]]; p.In != "path" || p.Schema.Minimum == nil || *p.Schema.Minimum != 1 {
		t.Fatalf("petId = %+v, want inlined component parameter", p)
	}
}

func TestParse_ComponentChangeChangesEndpointHash(t *testing.T) {
	a := parseOne(t, refSpec)
	b := parseOne(t, strings.Replace(refSpec, "name: {type: string, minLength: 1}", "name: {type: string, minLength: 3}", 1))
	if a.EndpointHash == b.EndpointHash {
		t.Fatal("changing a referenced component must change the endpoint hash")
	}
	c := parseOne(t, refSpec)
	if a.EndpointHash != c.EndpointHash {
		t.Fatal("parsing the same spec twice must give the same hash")
	}
}
