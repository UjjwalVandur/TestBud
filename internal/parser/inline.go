package parser

import (
	"sort"

	"github.com/getkin/kin-openapi/openapi3"
)

// kin-openapi serialises any reference (e.g. "#/components/schemas/Pet") as
// {"$ref": "..."} only, dropping the resolved value. Endpoint specs are stored
// as standalone JSON, so every reference must be inlined first; otherwise the
// generator, coverage analyzer, regression detector and response validation
// would all see empty schemas for anything defined under components.
//
// The helpers below build *copies* of the (already resolved) document parts
// with every Ref cleared. Recursive schemas are cut at the point where they
// re-enter themselves, and nesting is capped so pathological specs cannot
// explode in size.

const maxInlineDepth = 10

// recursionStubDescription marks a schema replaced because it re-entered itself.
const recursionStubDescription = "testbud: recursive schema truncated"

type inliner struct {
	stack map[*openapi3.Schema]bool
}

func newInliner() *inliner {
	return &inliner{stack: map[*openapi3.Schema]bool{}}
}

func (in *inliner) schemaRef(ref *openapi3.SchemaRef, depth int) *openapi3.SchemaRef {
	if ref == nil {
		return nil
	}
	if ref.Value == nil {
		// Unresolvable reference: an empty schema accepts anything.
		return &openapi3.SchemaRef{Value: &openapi3.Schema{}}
	}
	src := ref.Value
	if in.stack[src] || depth > maxInlineDepth {
		return &openapi3.SchemaRef{Value: &openapi3.Schema{Type: src.Type, Description: recursionStubDescription}}
	}
	in.stack[src] = true
	defer delete(in.stack, src)

	cp := *src
	cp.Origin = nil
	next := depth + 1
	cp.OneOf = in.schemaRefs(src.OneOf, next)
	cp.AnyOf = in.schemaRefs(src.AnyOf, next)
	cp.AllOf = in.schemaRefs(src.AllOf, next)
	cp.PrefixItems = in.schemaRefs(src.PrefixItems, next)
	cp.Not = in.schemaRef(src.Not, next)
	cp.Items = in.schemaRef(src.Items, next)
	cp.Contains = in.schemaRef(src.Contains, next)
	cp.PropertyNames = in.schemaRef(src.PropertyNames, next)
	cp.If = in.schemaRef(src.If, next)
	cp.Then = in.schemaRef(src.Then, next)
	cp.Else = in.schemaRef(src.Else, next)
	cp.ContentSchema = in.schemaRef(src.ContentSchema, next)
	cp.Properties = in.schemas(src.Properties, next)
	cp.PatternProperties = in.schemas(src.PatternProperties, next)
	cp.DependentSchemas = in.schemas(src.DependentSchemas, next)
	cp.AdditionalProperties = openapi3.AdditionalProperties{
		Has:    src.AdditionalProperties.Has,
		Schema: in.schemaRef(src.AdditionalProperties.Schema, next),
	}
	cp.UnevaluatedItems = openapi3.BoolSchema{Has: src.UnevaluatedItems.Has, Schema: in.schemaRef(src.UnevaluatedItems.Schema, next)}
	cp.UnevaluatedProperties = openapi3.BoolSchema{Has: src.UnevaluatedProperties.Has, Schema: in.schemaRef(src.UnevaluatedProperties.Schema, next)}
	cp.Defs = nil // definitions are only reachable through refs, which are inlined
	return &openapi3.SchemaRef{Value: &cp}
}

func (in *inliner) schemaRefs(refs openapi3.SchemaRefs, depth int) openapi3.SchemaRefs {
	if len(refs) == 0 {
		return nil
	}
	out := make(openapi3.SchemaRefs, 0, len(refs))
	for _, r := range refs {
		out = append(out, in.schemaRef(r, depth))
	}
	return out
}

func (in *inliner) schemas(m openapi3.Schemas, depth int) openapi3.Schemas {
	if len(m) == 0 {
		return nil
	}
	out := make(openapi3.Schemas, len(m))
	for k, v := range m {
		out[k] = in.schemaRef(v, depth)
	}
	return out
}

// content inlines media type schemas and folds named examples into Example
// (the first example by name), since Examples entries are references too.
func (in *inliner) content(c openapi3.Content) openapi3.Content {
	if len(c) == 0 {
		return nil
	}
	out := make(openapi3.Content, len(c))
	for mime, mt := range c {
		if mt == nil {
			continue
		}
		out[mime] = &openapi3.MediaType{
			Schema:  in.schemaRef(mt.Schema, 0),
			Example: firstExample(mt.Example, mt.Examples),
		}
	}
	return out
}

func (in *inliner) parameters(refs openapi3.Parameters) openapi3.Parameters {
	out := make(openapi3.Parameters, 0, len(refs))
	for _, ref := range refs {
		if ref == nil || ref.Value == nil {
			continue
		}
		p := *ref.Value
		p.Origin = nil
		p.Schema = in.schemaRef(ref.Value.Schema, 0)
		p.Content = in.content(ref.Value.Content)
		p.Example = firstExample(ref.Value.Example, ref.Value.Examples)
		p.Examples = nil
		out = append(out, &openapi3.ParameterRef{Value: &p})
	}
	return out
}

func (in *inliner) responses(responses *openapi3.Responses) *openapi3.Responses {
	out := openapi3.NewResponses()
	if responses == nil {
		return out
	}
	for code, ref := range responses.Map() {
		if ref == nil || ref.Value == nil {
			continue
		}
		out.Set(code, &openapi3.ResponseRef{Value: &openapi3.Response{
			Description: ref.Value.Description,
			Content:     in.content(ref.Value.Content),
		}})
	}
	return out
}

func firstExample(example any, examples openapi3.Examples) any {
	if example != nil || len(examples) == 0 {
		return example
	}
	names := make([]string, 0, len(examples))
	for name := range examples {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if ref := examples[name]; ref != nil && ref.Value != nil && ref.Value.Value != nil {
			return ref.Value.Value
		}
	}
	return nil
}
