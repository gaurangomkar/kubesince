package fieldmgr

import (
	"encoding/json"
	"sort"
	"strings"
)

// fieldPaths lists the leaf fields in a managedFields fieldsV1 document.
// Keys look like data.PAYMENTS_URL. Status fields are kept here; the caller drops them.
func fieldPaths(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	var out []string
	walkFields(v, "", &out)
	sort.Strings(out)
	return out
}

func walkFields(v any, prefix string, out *[]string) {
	m, ok := v.(map[string]any)
	if !ok || len(m) == 0 {
		if prefix != "" {
			*out = append(*out, prefix)
		}
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		next := prefix
		if name, ok := fieldName(k); ok {
			if prefix == "" {
				next = name
			} else {
				next = prefix + "." + name
			}
		}
		walkFields(m[k], next, out)
	}
}

func fieldName(k string) (string, bool) {
	if strings.HasPrefix(k, "f:") && len(k) > 2 {
		return k[2:], true
	}
	return "", false
}

func withoutStatus(paths []string) []string {
	var out []string
	for _, p := range paths {
		if p == "status" || strings.HasPrefix(p, "status.") {
			continue
		}
		out = append(out, p)
	}
	return out
}

func dataKeys(paths []string) []string {
	var out []string
	seen := map[string]struct{}{}
	for _, p := range paths {
		var key string
		switch {
		case strings.HasPrefix(p, "data."):
			key = strings.TrimPrefix(p, "data.")
		case strings.HasPrefix(p, "stringData."):
			key = strings.TrimPrefix(p, "stringData.")
		default:
			continue
		}
		if i := strings.Index(key, "."); i >= 0 {
			key = key[:i]
		}
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
