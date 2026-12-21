package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

// Read only literal records. A spread, computed value, duplicate key or new
// expression must stop generation instead of quietly changing legacy exports.
func emitLegacyMaps(out *bytes.Buffer, source string) error {
	for _, item := range []struct{ ts, goName string }{
		{"handleMap", "legacyHandles"}, {"typeMap", "legacyNodes"},
		{"edgeTypeMap", "legacyEdges"}, {"flowTypeMap", "legacyFlows"},
	} {
		entries, err := legacyEntries(source, item.ts)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "var %s = map[string]string{\n", item.goName)
		for _, e := range entries {
			fmt.Fprintf(out, "%q: %q,\n", e[0], e[1])
		}
		out.WriteString("}\n\n")
	}
	return nil
}

func legacyEntries(source, name string) ([][2]string, error) {
	pattern := regexp.MustCompile("const " + regexp.QuoteMeta(name) + `:\s*Record<string, string>\s*=\s*\{([^{}]+)\}`)
	found := pattern.FindAllStringSubmatch(source, -1)
	if len(found) != 1 {
		return nil, fmt.Errorf("expected exactly one %s literal in versionConverter.ts", name)
	}
	line := regexp.MustCompile(`^(\w+|"[a-zA-Z0-9 ]+"):\s*"([a-zA-Z0-9-]+)"$`)
	var entries [][2]string
	seen := map[string]bool{}
	body := regexp.MustCompile(`//[^\n]*`).ReplaceAllString(found[0][1], "")
	for _, code := range strings.Split(strings.TrimSuffix(strings.TrimSpace(body), ","), ",") {
		m := line.FindStringSubmatch(strings.TrimSpace(code))
		if m == nil {
			return nil, fmt.Errorf("%s: unsupported entry %q", name, code)
		}
		key := strings.Trim(m[1], `"`)
		if seen[key] {
			return nil, fmt.Errorf("%s: duplicate key %q", name, key)
		}
		seen[key] = true
		entries = append(entries, [2]string{key, m[2]})
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%s: empty record", name)
	}
	return entries, nil
}
