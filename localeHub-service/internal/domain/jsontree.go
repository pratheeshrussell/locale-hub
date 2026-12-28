package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"
)

// ParseAndFlattenJSON strictly parses a nested JSON object into flat dotted keys -> canonical leaf JSON values.
// Rejects malformed JSON, non-UTF8, oversized payloads, non-object roots, duplicate object keys,
// excessive nesting depth, empty nested objects, and invalid key segments.
func ParseAndFlattenJSON(raw []byte, maxBytes, maxDepth, maxKeys int) (map[string]json.RawMessage, error) {
	if maxBytes > 0 && len(raw) > maxBytes {
		return nil, NewValidationError(fmt.Sprintf("JSON payload exceeds maximum allowed size of %d bytes", maxBytes), nil)
	}
	if !utf8.Valid(raw) {
		return nil, NewValidationError("JSON payload must be valid UTF-8", nil)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, NewValidationError("JSON payload is empty", nil)
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()

	tok, err := dec.Token()
	if err != nil {
		return nil, NewValidationError(fmt.Sprintf("malformed JSON: %v", err), nil)
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return nil, NewValidationError("root JSON value must be an object", nil)
	}

	flat := make(map[string]json.RawMessage)
	if err := parseObject(dec, "", 1, maxDepth, maxKeys, flat); err != nil {
		return nil, err
	}

	// Ensure no trailing tokens exist after the root object.
	if _, err := dec.Token(); err != io.EOF {
		return nil, NewValidationError("unexpected trailing data after JSON root object", nil)
	}

	return flat, nil
}

func parseObject(dec *json.Decoder, prefix string, depth, maxDepth, maxKeys int, flat map[string]json.RawMessage) error {
	if maxDepth > 0 && depth > maxDepth {
		return NewValidationError(fmt.Sprintf("JSON nesting exceeds maximum depth of %d", maxDepth), nil)
	}

	seenKeys := make(map[string]struct{})
	childCount := 0

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return NewValidationError(fmt.Sprintf("malformed JSON key: %v", err), nil)
		}
		seg, ok := keyTok.(string)
		if !ok {
			return NewValidationError("JSON object key must be a string", nil)
		}
		if seg == "" || strings.Contains(seg, ".") || !segmentRegexp.MatchString(seg) {
			return NewValidationError(
				fmt.Sprintf("invalid JSON key segment %q: keys must contain only letters, digits, '_', '-', or '@' (no dots)", seg),
				nil,
			)
		}
		if _, dup := seenKeys[seg]; dup {
			full := seg
			if prefix != "" {
				full = prefix + "." + seg
			}
			return NewValidationError(fmt.Sprintf("duplicate JSON key %q", full), nil)
		}
		seenKeys[seg] = struct{}{}
		childCount++

		fullKey := seg
		if prefix != "" {
			fullKey = prefix + "." + seg
		}

		valTok, err := dec.Token()
		if err != nil {
			return NewValidationError(fmt.Sprintf("malformed JSON value at %q: %v", fullKey, err), nil)
		}

		switch v := valTok.(type) {
		case json.Delim:
			switch v {
			case '{':
				if err := parseObject(dec, fullKey, depth+1, maxDepth, maxKeys, flat); err != nil {
					return err
				}
			case '[':
				arrVal, err := parseArrayValue(dec, depth+1, maxDepth)
				if err != nil {
					return NewValidationError(fmt.Sprintf("invalid array at %q: %v", fullKey, err), nil)
				}
				if err := recordLeaf(flat, fullKey, arrVal, maxKeys); err != nil {
					return err
				}
			default:
				return NewValidationError(fmt.Sprintf("unexpected delimiter %q at %q", v, fullKey), nil)
			}
		case string, bool, json.Number, nil:
			encoded, err := encodeNoHTML(v)
			if err != nil {
				return fmt.Errorf("encode value at %q: %w", fullKey, err)
			}
			if err := recordLeaf(flat, fullKey, encoded, maxKeys); err != nil {
				return err
			}
		default:
			return NewValidationError(fmt.Sprintf("unsupported JSON value at %q", fullKey), nil)
		}
	}

	// Consume closing '}'
	endTok, err := dec.Token()
	if err != nil {
		return NewValidationError(fmt.Sprintf("malformed JSON object closing: %v", err), nil)
	}
	if d, ok := endTok.(json.Delim); !ok || d != '}' {
		return NewValidationError("expected closing '}'", nil)
	}

	if prefix != "" && childCount == 0 {
		return NewValidationError(fmt.Sprintf("empty nested object at %q is not allowed", prefix), nil)
	}
	return nil
}

func parseArrayValue(dec *json.Decoder, depth, maxDepth int) (json.RawMessage, error) {
	if maxDepth > 0 && depth > maxDepth {
		return nil, fmt.Errorf("nesting exceeds maximum depth of %d", maxDepth)
	}
	items := make([]any, 0)
	for dec.More() {
		item, err := parseAnyValue(dec, depth, maxDepth)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	endTok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := endTok.(json.Delim); !ok || d != ']' {
		return nil, errors.New("expected closing ']'")
	}
	return encodeNoHTML(items)
}

func parseAnyValue(dec *json.Decoder, depth, maxDepth int) (any, error) {
	if maxDepth > 0 && depth > maxDepth {
		return nil, fmt.Errorf("nesting exceeds maximum depth of %d", maxDepth)
	}
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch v := tok.(type) {
	case json.Delim:
		switch v {
		case '[':
			arr := make([]any, 0)
			for dec.More() {
				elem, err := parseAnyValue(dec, depth+1, maxDepth)
				if err != nil {
					return nil, err
				}
				arr = append(arr, elem)
			}
			end, err := dec.Token()
			if err != nil {
				return nil, err
			}
			if d, ok := end.(json.Delim); !ok || d != ']' {
				return nil, errors.New("expected closing ']'")
			}
			return arr, nil
		case '{':
			obj := make(map[string]any)
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k, ok := kt.(string)
				if !ok {
					return nil, errors.New("object key must be string")
				}
				if _, dup := obj[k]; dup {
					return nil, fmt.Errorf("duplicate key %q inside array object", k)
				}
				val, err := parseAnyValue(dec, depth+1, maxDepth)
				if err != nil {
					return nil, err
				}
				obj[k] = val
			}
			end, err := dec.Token()
			if err != nil {
				return nil, err
			}
			if d, ok := end.(json.Delim); !ok || d != '}' {
				return nil, errors.New("expected closing '}'")
			}
			return obj, nil
		default:
			return nil, fmt.Errorf("unexpected delimiter %q", v)
		}
	default:
		return v, nil
	}
}

func recordLeaf(flat map[string]json.RawMessage, fullKey string, encoded json.RawMessage, maxKeys int) error {
	if maxKeys > 0 && len(flat) >= maxKeys {
		return NewValidationError(fmt.Sprintf("JSON exceeds maximum allowed key count of %d", maxKeys), nil)
	}
	flat[fullKey] = encoded
	return nil
}

// CanonicalizeLeafJSON validates that raw is a valid JSON leaf value (not an object) and returns canonical bytes.
func CanonicalizeLeafJSON(raw json.RawMessage, maxDepth int) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, NewValidationError("translation value is required", map[string]string{"value": "cannot be empty"})
	}
	if !utf8.Valid(trimmed) {
		return nil, NewValidationError("translation value must be valid UTF-8", nil)
	}
	if trimmed[0] == '{' {
		return nil, NewValidationError("translation leaf value cannot be a JSON object; use dotted keys instead", map[string]string{"value": "must be string, number, boolean, array, or null"})
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	val, err := parseAnyValue(dec, 1, maxDepth)
	if err != nil {
		return nil, NewValidationError(fmt.Sprintf("invalid JSON value: %v", err), nil)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, NewValidationError("unexpected trailing data in translation value", nil)
	}
	return encodeNoHTML(val)
}

// treeNode represents either a branch (children != nil) or a leaf (leaf != nil) for deterministic serialization.
type treeNode struct {
	children map[string]*treeNode
	leaf     json.RawMessage
}

// BuildNestedJSON reconstructs a nested JSON object from flat dotted keys using deterministic alphabetical key order.
// Returns the serialized JSON string and its SHA-256 hex digest.
func BuildNestedJSON(flat map[string]json.RawMessage, pretty bool) (string, string, error) {
	root := &treeNode{children: make(map[string]*treeNode)}

	keys := make([]string, 0, len(flat))
	for k := range flat {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, fullKey := range keys {
		segments := strings.Split(fullKey, ".")
		curr := root
		for i, seg := range segments {
			isLast := i == len(segments)-1
			if isLast {
				if existing, ok := curr.children[seg]; ok {
					if existing.children != nil {
						return "", "", NewValidationError(fmt.Sprintf("key conflict: %q is both an object and a value", fullKey), nil)
					}
				}
				curr.children[seg] = &treeNode{leaf: flat[fullKey]}
			} else {
				next, ok := curr.children[seg]
				if !ok {
					next = &treeNode{children: make(map[string]*treeNode)}
					curr.children[seg] = next
				} else if next.children == nil {
					return "", "", NewValidationError(fmt.Sprintf("key conflict: %q conflicts with parent leaf", fullKey), nil)
				}
				curr = next
			}
		}
	}

	var buf bytes.Buffer
	writeTreeNode(&buf, root, pretty, 0)
	if pretty {
		buf.WriteByte('\n')
	}

	out := buf.String()
	sum := sha256.Sum256([]byte(out))
	return out, hex.EncodeToString(sum[:]), nil
}

// BuildFlatJSON serializes a flat dotted-key map directly as a single-level JSON object
// (e.g. {"common.save":"Save"}) in deterministic alphabetical key order.
// Returns the serialized JSON string and its SHA-256 hex digest.
func BuildFlatJSON(flat map[string]json.RawMessage, pretty bool) (string, string, error) {
	if len(flat) == 0 {
		out := "{}"
		if pretty {
			out = "{}\n"
		}
		sum := sha256.Sum256([]byte(out))
		return out, hex.EncodeToString(sum[:]), nil
	}

	keys := make([]string, 0, len(flat))
	for k := range flat {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var buf bytes.Buffer
	buf.WriteByte('{')
	if pretty {
		buf.WriteByte('\n')
	}

	for i, k := range keys {
		if pretty {
			buf.WriteString("  ")
		}
		keyBytes, _ := encodeNoHTML(k)
		buf.Write(keyBytes)
		if pretty {
			buf.WriteString(": ")
			var indented bytes.Buffer
			if err := json.Indent(&indented, flat[k], "  ", "  "); err == nil {
				buf.Write(indented.Bytes())
			} else {
				buf.Write(flat[k])
			}
		} else {
			buf.WriteByte(':')
			buf.Write(flat[k])
		}
		if i < len(keys)-1 {
			buf.WriteByte(',')
		}
		if pretty {
			buf.WriteByte('\n')
		}
	}

	buf.WriteByte('}')
	if pretty {
		buf.WriteByte('\n')
	}

	out := buf.String()
	sum := sha256.Sum256([]byte(out))
	return out, hex.EncodeToString(sum[:]), nil
}

func writeTreeNode(buf *bytes.Buffer, node *treeNode, pretty bool, indent int) {
	if node.children == nil {
		if pretty {
			var indented bytes.Buffer
			if err := json.Indent(&indented, node.leaf, strings.Repeat("  ", indent), "  "); err == nil {
				buf.Write(indented.Bytes())
				return
			}
		}
		buf.Write(node.leaf)
		return
	}

	if len(node.children) == 0 {
		buf.WriteString("{}")
		return
	}

	names := make([]string, 0, len(node.children))
	for name := range node.children {
		names = append(names, name)
	}
	sort.Strings(names)

	buf.WriteByte('{')
	if pretty {
		buf.WriteByte('\n')
	}

	for i, name := range names {
		if pretty {
			buf.WriteString(strings.Repeat("  ", indent+1))
		}
		keyBytes, _ := encodeNoHTML(name)
		buf.Write(keyBytes)
		if pretty {
			buf.WriteString(": ")
		} else {
			buf.WriteByte(':')
		}
		writeTreeNode(buf, node.children[name], pretty, indent+1)
		if i < len(names)-1 {
			buf.WriteByte(',')
		}
		if pretty {
			buf.WriteByte('\n')
		}
	}

	if pretty {
		buf.WriteString(strings.Repeat("  ", indent))
	}
	buf.WriteByte('}')
}

func encodeNoHTML(v any) (json.RawMessage, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	// Trim trailing newline added by json.Encoder.Encode
	b := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	out := make(json.RawMessage, len(b))
	copy(out, b)
	return out, nil
}
