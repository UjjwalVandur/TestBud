package generator

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
)

// Values are fully deterministic: the same schema and seed always produce the
// same value. Nothing here may use time.Now, uuid.New or unseeded randomness.

// uuidNamespace scopes deterministic UUIDs generated for format: uuid.
var uuidNamespace = uuid.MustParse("6f1c3b6e-3f0e-4a9c-9a54-6b0f1c2d7e11")

const maxValueDepth = 8

// valueGen produces valid values for schemas.
type valueGen struct {
	seed string // stable per endpoint+rule, used for deterministic UUIDs
}

// valid returns a value that satisfies schema, preferring values the spec
// author provided (example, default, const, enum) over synthesized ones.
// path identifies the value within the request (e.g. "body.owner.id").
func (g valueGen) valid(s *openapi3.Schema, path string) any {
	return g.validDepth(s, path, 0)
}

func (g valueGen) validDepth(s *openapi3.Schema, path string, depth int) any {
	if s == nil || depth > maxValueDepth {
		return nil
	}
	if s.Const != nil {
		return s.Const
	}
	if s.Example != nil {
		return s.Example
	}
	if len(s.Examples) > 0 {
		return s.Examples[0]
	}
	if s.Default != nil {
		return s.Default
	}
	if len(s.Enum) > 0 {
		return s.Enum[0]
	}

	merged := mergeAllOf(s)
	if merged != s {
		return g.validDepth(merged, path, depth+1)
	}
	if v := firstVariant(s); v != nil {
		return g.validDepth(v, path, depth+1)
	}

	switch primaryType(s) {
	case "string":
		return g.validString(s, path)
	case "integer":
		return validInteger(s)
	case "number":
		return validNumber(s)
	case "boolean":
		return true
	case "array":
		n := int(s.MinItems)
		if n < 1 {
			n = 1
		}
		if s.MaxItems != nil && uint64(n) > *s.MaxItems {
			n = int(*s.MaxItems)
		}
		items := make([]any, 0, n)
		for i := 0; i < n; i++ {
			var item any
			if s.Items != nil {
				item = g.validDepth(s.Items.Value, fmt.Sprintf("%s[%d]", path, i), depth+1)
			}
			items = append(items, item)
		}
		return items
	case "object":
		obj := map[string]any{}
		for _, name := range sortedPropertyNames(s) {
			prop := s.Properties[name].Value
			if prop == nil || prop.ReadOnly {
				continue // readOnly properties must not be sent in requests
			}
			obj[name] = g.validDepth(prop, path+"."+name, depth+1)
		}
		return obj
	case "null":
		return nil
	}
	// Untyped schema without hints: any JSON value is valid.
	return "sample"
}

func (g valueGen) validString(s *openapi3.Schema, path string) string {
	var v string
	switch strings.ToLower(s.Format) {
	case "uuid":
		v = uuid.NewSHA1(uuidNamespace, []byte(g.seed+"|"+path)).String()
	case "email":
		v = "user@example.com"
	case "date":
		v = "2024-01-15"
	case "date-time":
		v = "2024-01-15T10:30:00Z"
	case "time":
		v = "10:30:00"
	case "uri", "url":
		v = "https://example.com/resource"
	case "hostname":
		v = "example.com"
	case "ipv4":
		v = "203.0.113.10"
	case "ipv6":
		v = "2001:db8::10"
	case "byte":
		v = "c2FtcGxl" // base64("sample")
	case "password":
		v = "Passw0rd!Passw0rd"
	default:
		v = "sample"
	}
	return fitLength(v, s.MinLength, s.MaxLength)
}

// fitLength pads (with 'x') or truncates v to satisfy length bounds.
func fitLength(v string, minLen uint64, maxLen *uint64) string {
	if uint64(len(v)) < minLen {
		v += strings.Repeat("x", int(minLen)-len(v))
	}
	if maxLen != nil && uint64(len(v)) > *maxLen {
		v = v[:*maxLen]
	}
	return v
}

func validInteger(s *openapi3.Schema) any {
	lo, hi := numericBounds(s, true)
	v := 1.0
	switch {
	case lo != nil && v < *lo:
		v = *lo
	case hi != nil && v > *hi:
		v = *hi
	}
	v = alignMultiple(v, s.MultipleOf, lo, hi)
	return int64(v)
}

func validNumber(s *openapi3.Schema) any {
	lo, hi := numericBounds(s, false)
	v := 1.5
	switch {
	case lo != nil && v < *lo:
		v = *lo
	case hi != nil && v > *hi:
		v = *hi
	}
	return alignMultiple(v, s.MultipleOf, lo, hi)
}

// numericBounds returns the inclusive bounds implied by minimum/maximum and
// their exclusive variants (OpenAPI 3.0 booleans and 3.1 numbers).
func numericBounds(s *openapi3.Schema, integer bool) (lo, hi *float64) {
	step := 1.0
	if !integer {
		step = 0.01
	}
	if s.ExclusiveMin.Value != nil {
		v := *s.ExclusiveMin.Value + step
		lo = &v
	} else if s.Min != nil {
		v := *s.Min
		if s.ExclusiveMin.Bool != nil && *s.ExclusiveMin.Bool {
			v += step
		}
		lo = &v
	}
	if s.ExclusiveMax.Value != nil {
		v := *s.ExclusiveMax.Value - step
		hi = &v
	} else if s.Max != nil {
		v := *s.Max
		if s.ExclusiveMax.Bool != nil && *s.ExclusiveMax.Bool {
			v -= step
		}
		hi = &v
	}
	if integer {
		if lo != nil {
			c := math.Ceil(*lo)
			lo = &c
		}
		if hi != nil {
			f := math.Floor(*hi)
			hi = &f
		}
	}
	return lo, hi
}

func alignMultiple(v float64, multipleOf, lo, hi *float64) float64 {
	if multipleOf == nil || *multipleOf <= 0 {
		return v
	}
	m := *multipleOf
	aligned := math.Ceil(v/m) * m
	if hi != nil && aligned > *hi {
		aligned = math.Floor(v/m) * m
	}
	if lo != nil && aligned < *lo {
		aligned = math.Ceil(*lo/m) * m
	}
	return aligned
}

// wrongType returns a value of a different JSON type than schema expects, or
// ok=false when every value would be acceptable (untyped/string-like schemas).
func wrongType(s *openapi3.Schema) (any, bool) {
	switch primaryType(s) {
	case "integer", "number":
		return "not-a-number", true
	case "boolean":
		return "not-a-boolean", true
	case "object":
		return "not-an-object", true
	case "array":
		return "not-an-array", true
	case "string":
		// A number is the wrong JSON type in a body. In a URL every value is
		// text, so callers skip string parameters.
		return 12345, true
	}
	return nil, false
}

// primaryType returns the schema's main type, inferring object/array from
// structure when type is omitted.
func primaryType(s *openapi3.Schema) string {
	if s.Type != nil {
		for _, t := range []string{"object", "array", "string", "integer", "number", "boolean"} {
			if s.Type.Includes(t) {
				return t
			}
		}
		if s.Type.Includes("null") {
			return "null"
		}
	}
	switch {
	case len(s.Properties) > 0:
		return "object"
	case s.Items != nil:
		return "array"
	case len(s.Enum) > 0:
		switch s.Enum[0].(type) {
		case string:
			return "string"
		case float64, int, int64:
			return "number"
		case bool:
			return "boolean"
		}
	}
	return ""
}

// mergeAllOf folds allOf members into one schema (properties and required
// fields are unioned; the first defined scalar constraint wins). Returns s
// itself when there is nothing to merge.
func mergeAllOf(s *openapi3.Schema) *openapi3.Schema {
	if len(s.AllOf) == 0 {
		return s
	}
	out := *s
	out.AllOf = nil
	out.Properties = openapi3.Schemas{}
	for k, v := range s.Properties {
		out.Properties[k] = v
	}
	required := map[string]bool{}
	for _, r := range s.Required {
		required[r] = true
	}
	for _, ref := range s.AllOf {
		if ref == nil || ref.Value == nil {
			continue
		}
		part := mergeAllOf(ref.Value)
		if out.Type == nil {
			out.Type = part.Type
		}
		for k, v := range part.Properties {
			if _, exists := out.Properties[k]; !exists {
				out.Properties[k] = v
			}
		}
		for _, r := range part.Required {
			required[r] = true
		}
		if out.Example == nil {
			out.Example = part.Example
		}
	}
	out.Required = make([]string, 0, len(required))
	for r := range required {
		out.Required = append(out.Required, r)
	}
	sort.Strings(out.Required)
	if out.Type == nil && len(out.Properties) > 0 {
		out.Type = &openapi3.Types{"object"}
	}
	return &out
}

// firstVariant returns the first oneOf/anyOf alternative (deterministic choice).
func firstVariant(s *openapi3.Schema) *openapi3.Schema {
	for _, refs := range []openapi3.SchemaRefs{s.OneOf, s.AnyOf} {
		for _, ref := range refs {
			if ref != nil && ref.Value != nil {
				return ref.Value
			}
		}
	}
	return nil
}

// objectSchema resolves allOf so callers can inspect properties/required.
func objectSchema(s *openapi3.Schema) *openapi3.Schema {
	if s == nil {
		return nil
	}
	s = mergeAllOf(s)
	if v := firstVariant(s); v != nil && len(s.Properties) == 0 {
		return objectSchema(v)
	}
	return s
}

func sortedPropertyNames(s *openapi3.Schema) []string {
	names := make([]string, 0, len(s.Properties))
	for name := range s.Properties {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func isRequired(s *openapi3.Schema, name string) bool {
	for _, r := range s.Required {
		if r == name {
			return true
		}
	}
	return false
}

// stringify renders a value for a path/query/header parameter.
func stringify(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(t), 'f', -1, 32)
	case int, int32, int64, uint64, bool:
		return fmt.Sprint(t)
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			parts = append(parts, stringify(item))
		}
		return strings.Join(parts, ",")
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprint(t)
		}
		return string(b)
	}
}
