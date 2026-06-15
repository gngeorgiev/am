package tool

import (
	"slices"
	"strings"
)

// MergeEnv applies overrides to a base process environment.
func MergeEnv(base []string, overrides map[string]string) []string {
	if len(overrides) == 0 {
		return base
	}

	env := slices.Clone(base)
	indexes := make(map[string]int, len(env))
	for i, entry := range env {
		if key, _, ok := strings.Cut(entry, "="); ok {
			indexes[key] = i
		}
	}

	keys := make([]string, 0, len(overrides))
	for key := range overrides {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	for _, key := range keys {
		entry := key + "=" + overrides[key]
		if idx, ok := indexes[key]; ok {
			env[idx] = entry
		} else {
			env = append(env, entry)
		}
	}
	return env
}
