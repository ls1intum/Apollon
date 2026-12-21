package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
)

// These TypeScript records are identity maps. Parse every entry, including
// wrapped values, so a spread or a computed value cannot silently disappear.
func recordKeys(source, record string) ([]string, error) {
	definition := regexp.MustCompile(`(?m)^export\s+const\s+` + regexp.QuoteMeta(record) + `\s*=\s*\{([^}]*)\}\s*as\s+const[ \t]*\r?$`)
	matches := definition.FindAllStringSubmatch(source, -1)
	if len(matches) != 1 {
		return nil, fmt.Errorf("expected one literal %s record", record)
	}
	entry := regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9_]*)\s*:\s*"([a-zA-Z0-9_]+)"$`)
	fields := strings.Split(strings.TrimSuffix(strings.TrimSpace(matches[0][1]), ","), ",")
	seen := make(map[string]bool)
	for i, field := range fields {
		m := entry.FindStringSubmatch(strings.TrimSpace(field))
		if m == nil || m[1] != m[2] {
			return nil, fmt.Errorf("%s: expected an identifier and matching string, got %q", record, field)
		}
		key := m[1]
		if seen[upperFirst(key)] {
			return nil, fmt.Errorf("%s: duplicate Go identifier for %q", record, key)
		}
		seen[upperFirst(key)] = true
		fields[i] = key
	}
	return fields, nil
}

func upperFirst(s string) string {
	return strings.ToUpper(s[:1]) + s[1:]
}

func emitModelTypes(out *bytes.Buffer, lib fs.FS) error {
	nodes := make(map[string]string)
	for _, record := range []struct{ file, name, prefix string }{
		{"types/DiagramType.ts", "UMLDiagramType", "diagram"},
		{"modelElementTypes.ts", "DiagramNodeTypeRecord", "node"},
		{"modelElementTypes.ts", "DiagramEdgeTypeRecord", "edge"},
	} {
		source, err := fs.ReadFile(lib, record.file)
		if err != nil {
			return err
		}
		keys, err := recordKeys(string(source), record.name)
		if err != nil {
			return fmt.Errorf("%s: %w", record.file, err)
		}
		fmt.Fprintf(out, "// %s from %s.\nconst (\n", record.name, record.file)
		for _, key := range keys {
			id := record.prefix + upperFirst(key)
			fmt.Fprintf(out, "%s string = %q\n", id, key)
			if record.prefix == "node" {
				nodes[key] = id
			}
		}
		out.WriteString(")\n\n")
	}
	source, err := fs.ReadFile(lib, "utils/geometry/nodeGeometry.ts")
	if err != nil {
		return err
	}
	parents, err := parentTypes(source)
	if err != nil {
		return err
	}
	for i, parent := range parents {
		id, ok := nodes[parent]
		if !ok {
			return fmt.Errorf("routing parent %q is missing from DiagramNodeTypeRecord", parent)
		}
		parents[i] = id
	}
	out.WriteString("// Containers allow nested nodes and act as soft routing obstacles.\n")
	out.WriteString("func frame(kind string) bool {\nswitch kind {\ncase ")
	out.WriteString(strings.Join(parents, ", "))
	out.WriteString(":\nreturn true\n}\nreturn false\n}\n\n")
	return nil
}

// Only copy literal names. If the editor changes the representation, fail
// the drift check instead of silently omitting a supported parent.
func parentTypes(source []byte) ([]string, error) {
	set := regexp.MustCompile(`(?m)^const ROUTING_PARENT_NODE_TYPES\s*=\s*new Set\(\[([^\]]*)\]\)\r?$`).FindAllSubmatch(source, -1)
	if len(set) != 1 {
		return nil, fmt.Errorf("expected one ROUTING_PARENT_NODE_TYPES")
	}
	literal := regexp.MustCompile(`^"[a-zA-Z0-9_]+"$`)
	names := strings.Split(strings.TrimSuffix(strings.TrimSpace(string(set[0][1])), ","), ",")
	seen := make(map[string]bool)
	for i, name := range names {
		name = strings.TrimSpace(name)
		if !literal.MatchString(name) || seen[name] {
			return nil, fmt.Errorf("expected a unique literal parent node type, got %q", name)
		}
		seen[name] = true
		names[i] = strings.Trim(name, `"`)
	}
	return names, nil
}

// Only exact editor swatch references may be expanded in a drawing.
// Copy the export palette, never arbitrary CSS from a user model.
func emitSwatches(out *bytes.Buffer, source []byte) error {
	literal := regexp.MustCompile(`(?m)^\s*"(--apollon-swatch-[a-z0-9-]+)":\s*"(#[0-9a-fA-F]{6})",?\s*$`)
	pairs := literal.FindAllSubmatch(source, -1)
	if len(pairs) == 0 || len(pairs) != bytes.Count(source, []byte(`"--apollon-swatch-`)) {
		return fmt.Errorf("expected literal hex colors in the editor swatch palette")
	}
	out.WriteString("var editorSwatches = map[string]string{\n")
	for _, pair := range pairs {
		fmt.Fprintf(out, "%q: %q,\n", "var("+string(pair[1])+")", pair[2])
	}
	out.WriteString("}\n\n")
	return nil
}
