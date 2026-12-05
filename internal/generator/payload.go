package generator

// TestCasePayload is the request a test case sends. It is stored as JSON in
// test_cases.payload_json and interpreted by the executor.
type TestCasePayload struct {
	Headers     map[string]string `json:"headers,omitempty"`
	QueryParams map[string]string `json:"query_params,omitempty"`
	PathParams  map[string]string `json:"path_params,omitempty"`
	Body        any               `json:"body,omitempty"`
	// RawBody, when set, is sent verbatim instead of Body (e.g. malformed JSON).
	RawBody *string `json:"raw_body,omitempty"`
	// ContentType of the body; defaults to application/json.
	ContentType string `json:"content_type,omitempty"`
	Description string `json:"description,omitempty"`

	// UseVariables lets project/run variables replace generated parameter
	// values with the same name (e.g. a real petId), except PinnedParams.
	UseVariables bool `json:"use_variables,omitempty"`
	// PinnedParams are parameters whose generated value is the point of the
	// test (e.g. a boundary value) and must not be replaced by variables.
	PinnedParams []string `json:"pinned_params,omitempty"`

	// Execution metadata flags for security probes.
	OmitAuth         bool `json:"omit_auth,omitempty"`
	UseOtherUserAuth bool `json:"use_other_user_auth,omitempty"`
	IsRateLimitProbe bool `json:"is_rate_limit_probe,omitempty"`
	RateLimitProbes  int  `json:"rate_limit_probes,omitempty"`
	IsOversizedProbe bool `json:"is_oversized_probe,omitempty"`
	OversizedBytes   int  `json:"oversized_bytes,omitempty"`
}

// IsPinned reports whether a parameter must keep its generated value.
func (p TestCasePayload) IsPinned(name string) bool {
	for _, n := range p.PinnedParams {
		if n == name {
			return true
		}
	}
	return false
}
