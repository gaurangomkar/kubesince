package source

import (
	"fmt"
	"sort"
	"strings"
)

// Select filters sources by name. An empty list means all of them.
func Select(all []Source, names []string) ([]Source, error) {
	if len(names) == 0 {
		return all, nil
	}
	want := map[string]struct{}{}
	var order []string
	for _, n := range names {
		n = strings.ToLower(strings.TrimSpace(n))
		if n == "" {
			continue
		}
		if _, ok := want[n]; ok {
			continue
		}
		want[n] = struct{}{}
		order = append(order, n)
	}
	byName := map[string]Source{}
	var known []string
	for _, s := range all {
		byName[s.Name()] = s
		known = append(known, s.Name())
	}
	sort.Strings(known)
	var out []Source
	for _, n := range order {
		s, ok := byName[n]
		if !ok {
			return nil, fmt.Errorf("unknown source %q (known: %s)", n, strings.Join(known, ", "))
		}
		out = append(out, s)
	}
	return out, nil
}
