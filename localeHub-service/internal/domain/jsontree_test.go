package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseAndFlattenAndBuildRoundTrip(t *testing.T) {
	input := `{
		"common": {
			"save": "Save & Continue",
			"cancel": "Cancel",
			"count": 42,
			"enabled": true,
			"emptyNote": null,
			"tags": ["alpha", "beta"]
		},
		"authentication": {
			"login": "Login",
			"logout": "Logout"
		}
	}`

	flat, err := ParseAndFlattenJSON([]byte(input), 1024*1024, 16, 1000)
	if err != nil {
		t.Fatalf("ParseAndFlattenJSON failed: %v", err)
	}
	if len(flat) != 8 {
		t.Fatalf("expected 8 flat keys, got %d", len(flat))
	}
	if string(flat["common.save"]) != `"Save & Continue"` {
		t.Fatalf("expected unescaped HTML string, got %s", string(flat["common.save"]))
	}
	if string(flat["common.emptyNote"]) != "null" {
		t.Fatalf("expected explicit null, got %s", string(flat["common.emptyNote"]))
	}
	if string(flat["common.tags"]) != `["alpha","beta"]` {
		t.Fatalf("expected array preserved, got %s", string(flat["common.tags"]))
	}

	compact, hash1, err := BuildNestedJSON(flat, false)
	if err != nil {
		t.Fatalf("BuildNestedJSON compact failed: %v", err)
	}
	// Deterministic check
	compact2, hash2, err := BuildNestedJSON(flat, false)
	if err != nil || compact != compact2 || hash1 != hash2 {
		t.Fatalf("expected deterministic output and hash")
	}
	// Alphabetical key order check ("authentication" before "common")
	if strings.Index(compact, `"authentication"`) > strings.Index(compact, `"common"`) {
		t.Fatalf("expected alphabetical key order in compact JSON: %s", compact)
	}
	// Unescaped '&' check
	if !strings.Contains(compact, "Save & Continue") {
		t.Fatalf("expected '&' not HTML-escaped in output: %s", compact)
	}

	// Round-trip re-parse must produce identical flat map
	reparsed, err := ParseAndFlattenJSON([]byte(compact), 1024*1024, 16, 1000)
	if err != nil {
		t.Fatalf("re-parse failed: %v", err)
	}
	for k, v := range flat {
		if !EqualJSONValues(v, reparsed[k]) {
			t.Fatalf("round-trip mismatch for %s: %s != %s", k, string(v), string(reparsed[k]))
		}
	}
}

func TestParseJSONRejections(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		maxBytes int
		maxDepth int
		maxKeys  int
	}{
		{"malformed json", `{"common": {"save": "Save"`, 1024, 16, 100},
		{"non-object root array", `["a", "b"]`, 1024, 16, 100},
		{"non-object root string", `"hello"`, 1024, 16, 100},
		{"duplicate keys", `{"a": "1", "a": "2"}`, 1024, 16, 100},
		{"nested duplicate keys", `{"a": {"b": "1", "b": "2"}}`, 1024, 16, 100},
		{"exceeds max depth", `{"a":{"b":{"c":{"d":"x"}}}}`, 1024, 3, 100},
		{"exceeds max bytes", `{"a":"1234567890"}`, 5, 16, 100},
		{"exceeds max keys", `{"a":"1","b":"2","c":"3"}`, 1024, 16, 2},
		{"empty nested object", `{"common": {}}`, 1024, 16, 100},
		{"dot inside key segment", `{"a.b": "val"}`, 1024, 16, 100},
		{"trailing garbage", `{"a":"1"} {"b":"2"}`, 1024, 16, 100},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseAndFlattenJSON([]byte(tc.raw), tc.maxBytes, tc.maxDepth, tc.maxKeys); err == nil {
				t.Fatalf("expected error for case %q, got nil", tc.name)
			}
		})
	}
}

func TestEmptyRootObjectValid(t *testing.T) {
	flat, err := ParseAndFlattenJSON([]byte(`{}`), 1024, 16, 100)
	if err != nil {
		t.Fatalf("expected empty root object to be valid, got %v", err)
	}
	if len(flat) != 0 {
		t.Fatalf("expected 0 keys, got %d", len(flat))
	}
	out, _, err := BuildNestedJSON(flat, false)
	if err != nil || out != "{}" {
		t.Fatalf("expected {}, got %q (err=%v)", out, err)
	}
}

func TestCanonicalizeLeafJSON(t *testing.T) {
	if _, err := CanonicalizeLeafJSON(json.RawMessage(`{"nested": "nope"}`), 16); err == nil {
		t.Fatal("expected object leaf to be rejected")
	}
	for _, valid := range []string{`"hello"`, `null`, `123`, `true`, `["a","b"]`} {
		if _, err := CanonicalizeLeafJSON(json.RawMessage(valid), 16); err != nil {
			t.Fatalf("expected %s to be valid leaf, got %v", valid, err)
		}
	}
}

func TestKeyPathValidationAndConflicts(t *testing.T) {
	ns, err := ValidateKeyPath("common.save", 16)
	if err != nil || ns != "common" {
		t.Fatalf("expected namespace 'common', got %q (err=%v)", ns, err)
	}
	if err := CheckKeyPathConflict([]string{"common.save"}, "common"); err == nil {
		t.Fatal("expected ancestor conflict when adding 'common'")
	}
	if err := CheckKeyPathConflict([]string{"common"}, "common.save"); err == nil {
		t.Fatal("expected descendant conflict when adding 'common.save'")
	}
	if err := CheckKeyPathConflict([]string{"common.save"}, "common.save_as"); err != nil {
		t.Fatalf("did not expect prefix false positive: %v", err)
	}
}

func TestDiffReleaseMaps(t *testing.T) {
	from := map[string]map[string]json.RawMessage{
		"en": {
			"common.save":   json.RawMessage(`"Save"`),
			"common.cancel": json.RawMessage(`"Cancel"`),
			"old.key":       json.RawMessage(`"Old"`),
		},
	}
	to := map[string]map[string]json.RawMessage{
		"en": {
			"common.save":   json.RawMessage(`"Save changes"`),
			"common.cancel": json.RawMessage(`"Cancel"`),
			"new.key":       json.RawMessage(`"New"`),
		},
	}
	diff := DiffReleaseMaps(1, 2, from, to, "")
	if diff.TotalAdded != 1 || diff.TotalModified != 1 || diff.TotalRemoved != 1 || diff.ChangedKeysCount != 3 {
		t.Fatalf("unexpected diff counts: %+v", diff)
	}
}

func TestBuildFlatJSON(t *testing.T) {
	flat := map[string]json.RawMessage{
		"common.save":          json.RawMessage(`"Save & Go"`),
		"authentication.login": json.RawMessage(`"Login"`),
		"common.nullable":      json.RawMessage(`null`),
	}
	compact, hash1, err := BuildFlatJSON(flat, false)
	if err != nil {
		t.Fatalf("BuildFlatJSON compact failed: %v", err)
	}
	expected := `{"authentication.login":"Login","common.nullable":null,"common.save":"Save & Go"}`
	if compact != expected {
		t.Fatalf("unexpected compact flat JSON:\ngot:  %s\nwant: %s", compact, expected)
	}
	compact2, hash2, err := BuildFlatJSON(flat, false)
	if err != nil || compact != compact2 || hash1 != hash2 {
		t.Fatalf("expected deterministic flat JSON and hash")
	}

	emptyOut, _, err := BuildFlatJSON(map[string]json.RawMessage{}, false)
	if err != nil || emptyOut != "{}" {
		t.Fatalf("expected {} for empty map, got %q", emptyOut)
	}
}
