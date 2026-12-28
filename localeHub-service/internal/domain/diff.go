package domain

import (
	"bytes"
	"encoding/json"
	"reflect"
	"sort"
)

// EqualJSONValues checks semantic equality of two JSON leaf values while preserving types
// (e.g. null != "", "1" != 1, [1,2] != [2,1]).
func EqualJSONValues(a, b json.RawMessage) bool {
	ta := bytes.TrimSpace(a)
	tb := bytes.TrimSpace(b)
	if bytes.Equal(ta, tb) {
		return true
	}
	var va, vb any
	decA := json.NewDecoder(bytes.NewReader(ta))
	decA.UseNumber()
	decB := json.NewDecoder(bytes.NewReader(tb))
	decB.UseNumber()
	if err := decA.Decode(&va); err != nil {
		return false
	}
	if err := decB.Decode(&vb); err != nil {
		return false
	}
	return reflect.DeepEqual(va, vb)
}

// DiffFlatMaps computes key-level diff between two flat maps for a single locale.
func DiffFlatMaps(locale string, from, to map[string]json.RawMessage) LocaleDiff {
	diff := LocaleDiff{
		Locale:   locale,
		Added:    make([]DiffEntry, 0),
		Modified: make([]DiffEntry, 0),
		Removed:  make([]DiffEntry, 0),
	}

	keys := make([]string, 0, len(from)+len(to))
	seen := make(map[string]struct{}, len(from)+len(to))
	for k := range from {
		seen[k] = struct{}{}
		keys = append(keys, k)
	}
	for k := range to {
		if _, ok := seen[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	for _, k := range keys {
		oldVal, inFrom := from[k]
		newVal, inTo := to[k]
		switch {
		case !inFrom && inTo:
			diff.Added = append(diff.Added, DiffEntry{Key: k, After: newVal})
		case inFrom && !inTo:
			diff.Removed = append(diff.Removed, DiffEntry{Key: k, Before: oldVal})
		case !EqualJSONValues(oldVal, newVal):
			diff.Modified = append(diff.Modified, DiffEntry{Key: k, Before: oldVal, After: newVal})
		default:
			diff.UnchangedCount++
		}
	}

	return diff
}

// DiffReleaseMaps compares two multi-locale flat translation maps (locale -> key -> value).
func DiffReleaseMaps(fromVersion, toVersion int, fromLocales, toLocales map[string]map[string]json.RawMessage, filterLocale string) ReleaseDiff {
	res := ReleaseDiff{
		FromVersion: fromVersion,
		ToVersion:   toVersion,
		Locales:     make([]LocaleDiff, 0),
	}

	localeSet := make(map[string]struct{})
	for l := range fromLocales {
		localeSet[l] = struct{}{}
	}
	for l := range toLocales {
		localeSet[l] = struct{}{}
	}

	locales := make([]string, 0, len(localeSet))
	for l := range localeSet {
		if filterLocale != "" && l != filterLocale {
			continue
		}
		locales = append(locales, l)
	}
	sort.Strings(locales)

	changedKeys := make(map[string]struct{})
	for _, l := range locales {
		ld := DiffFlatMaps(l, fromLocales[l], toLocales[l])
		res.Locales = append(res.Locales, ld)
		res.TotalAdded += len(ld.Added)
		res.TotalModified += len(ld.Modified)
		res.TotalRemoved += len(ld.Removed)
		for _, e := range ld.Added {
			changedKeys[e.Key] = struct{}{}
		}
		for _, e := range ld.Modified {
			changedKeys[e.Key] = struct{}{}
		}
		for _, e := range ld.Removed {
			changedKeys[e.Key] = struct{}{}
		}
	}
	res.ChangedKeysCount = len(changedKeys)
	return res
}

// ParseSnapshotMap flattens a map of locale -> serialized JSON snapshot strings into flat key maps.
func ParseSnapshotMap(snapshots map[string]string, maxDepth int) (map[string]map[string]json.RawMessage, error) {
	result := make(map[string]map[string]json.RawMessage, len(snapshots))
	for locale, raw := range snapshots {
		flat, err := ParseAndFlattenJSON([]byte(raw), 0, maxDepth, 0)
		if err != nil {
			return nil, err
		}
		result[locale] = flat
	}
	return result, nil
}
