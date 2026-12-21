package diagram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

var legacyVersion = regexp.MustCompile(`^[23]\.\d+\.\d+$`)

// Legacy input is projected directly onto the renderer's model. Neither the
// source nor assessment/quiz metadata is ever written back to the editor.
type legacyModel struct {
	Type                    string
	Elements, Relationships json.RawMessage
}

type legacyBounds struct{ X, Y, Width, Height float64 }
type legacyElement struct {
	ID, Name, Type, Owner, FillColor, TextColor, StrokeColor, Stereotype string
	TaskType, Marker, EventType, GatewayType                             string
	DisplayStereotype                                                    *bool
	Bounds                                                               legacyBounds
	AmountOfTokens                                                       int
	Capacity                                                             json.RawMessage
	IsInitialMarking                                                     bool
}

func importLegacy(raw []byte, version string) (diagram, error) {
	var source legacyModel
	if err := json.Unmarshal(raw, &source); err != nil {
		return diagram{}, err
	}
	spec, ok := notations[source.Type]
	if !ok {
		return diagram{}, fmt.Errorf("unknown legacy diagram type %q", source.Type)
	}
	// v2 arrays became ID-keyed objects in v3. Class members are separate
	// records, so cap them independently of the final 1,000-node limit.
	shape := byte('[')
	if version[0] == '3' {
		shape = '{'
	}
	elements, err := legacyValues[legacyElement](source.Elements, shape, 10000)
	if err != nil {
		return diagram{}, fmt.Errorf("legacy elements: %w", err)
	}
	links, err := legacyValues[legacyRelationship](source.Relationships, shape, 2000)
	if err != nil {
		return diagram{}, fmt.Errorf("legacy relationships: %w", err)
	}
	// The editor reindexes v2 nodes and links by ID before enumerating
	// them. Message arrays keep their authored order.
	if shape == '[' {
		keys := make([]string, len(elements))
		for i := range elements {
			keys[i] = elements[i].ID
		}
		elements = objectValues(keys, elements)
		keys = make([]string, len(links))
		for i := range links {
			keys[i] = links[i].ID
		}
		links = objectValues(keys, links)
	}
	nodes, err := importNodes(elements)
	if err != nil {
		return diagram{}, err
	}
	d := diagram{Type: source.Type, Version: "4.2.0", Nodes: nodes, Edges: make([]edge, len(links))}
	for i, r := range links {
		d.Edges[i], err = r.toEdge(spec.straight)
		if err != nil {
			return diagram{}, fmt.Errorf("legacy relationship %q: %w", r.ID, err)
		}
	}
	return d, nil
}

// Preserve paint and message order. JavaScript enumerates canonical integer
// keys first, in ascending order, then all other keys in insertion order.
func legacyValues[T any](raw []byte, shape byte, limit int) ([]T, error) {
	if len(raw) == 0 || raw[0] != shape || (shape != '[' && shape != '{') {
		return nil, fmt.Errorf("expected a collection starting with %c", shape)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	var values []T
	var keys []string
	seen := map[string]bool{}
	for dec.More() {
		if len(values) >= limit {
			return nil, fmt.Errorf("more than %d entries", limit)
		}
		if shape == '{' {
			key, err := dec.Token()
			if err != nil {
				return nil, err
			}
			name, ok := key.(string)
			if !ok || seen[name] {
				return nil, fmt.Errorf("invalid or duplicate key %q", name)
			}
			seen[name] = true
			keys = append(keys, name)
		}
		var item T
		if err := dec.Decode(&item); err != nil {
			return nil, err
		}
		values = append(values, item)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return objectValues(keys, values), nil
}

func objectValues[T any](keys []string, values []T) []T {
	const last = 1<<32 - 1
	var order []int
	var ranks []uint64
	for i, key := range keys {
		rank, err := strconv.ParseUint(key, 10, 32)
		if err != nil || rank == last || strconv.FormatUint(rank, 10) != key {
			continue
		}
		if order == nil {
			order = make([]int, len(keys))
			ranks = make([]uint64, len(keys))
			for j := range order {
				order[j] = j
				ranks[j] = last
			}
		}
		ranks[i] = rank
	}
	if order == nil {
		return values
	}
	sort.SliceStable(order, func(i, j int) bool { return ranks[order[i]] < ranks[order[j]] })
	result := make([]T, len(values))
	for i, index := range order {
		result[i] = values[index]
	}
	return result
}

func (v legacyElement) isMember() bool {
	switch v.Type {
	case "ClassAttribute", "ClassMethod", "ObjectAttribute", "ObjectMethod", "SfcActionTableRow":
		return true
	}
	return false
}

func importNodes(elements []legacyElement) ([]node, error) {
	index := make(map[string]*legacyElement, len(elements))
	members := map[string][]*legacyElement{}
	for i := range elements {
		v := &elements[i]
		if v.ID == "" || index[v.ID] != nil {
			return nil, fmt.Errorf("invalid or duplicate legacy element ID %q", v.ID)
		}
		index[v.ID] = v
		if v.isMember() {
			members[v.Owner] = append(members[v.Owner], v)
		}
	}
	var nodes []node
	for i := range elements {
		v := &elements[i]
		if v.isMember() {
			owner := index[v.Owner]
			if owner == nil || !v.belongsTo(owner.Type) {
				return nil, fmt.Errorf("invalid owner of member %q", v.ID)
			}
			continue
		}
		if len(nodes) >= 1000 {
			return nil, fmt.Errorf("too many legacy nodes")
		}
		n := v.toNode(index[v.Owner])
		children := members[v.ID]
		sort.SliceStable(children, func(i, j int) bool { return children[i].Bounds.Y < children[j].Bounds.Y })
		for _, c := range children {
			if c.Type == "SfcActionTableRow" {
				row := actionRow{
					Name: c.Name, FillColor: c.FillColor, StrokeColor: c.StrokeColor, TextColor: c.TextColor,
				}
				n.Data.ActionRows = append(n.Data.ActionRows, decodeActionRow(row))
				continue
			}
			m := member{ID: c.ID, Name: c.Name, FillColor: c.FillColor, TextColor: c.TextColor}
			if strings.HasSuffix(c.Type, "Attribute") {
				n.Data.Attributes = append(n.Data.Attributes, m)
			} else {
				n.Data.Methods = append(n.Data.Methods, m)
			}
		}
		nodes = append(nodes, n)
	}
	return nodes, nil
}

func (v legacyElement) belongsTo(owner string) bool {
	if v.Type == "SfcActionTableRow" {
		return owner == "SfcActionTable"
	}
	if strings.HasPrefix(v.Type, "Class") {
		return legacyNodes[owner] == nodeClass
	}
	return owner == "ObjectName" || owner == "CommunicationObject"
}

// A v3 SFC row stores [identifier, name] as a JSON string. Preserve
// plain labels if the two cells cannot be decoded.
func decodeActionRow(row actionRow) actionRow {
	var cells []*string
	if json.Unmarshal([]byte(row.Name), &cells) == nil && len(cells) == 2 && cells[0] != nil && cells[1] != nil {
		row.Identifier, row.Name = *cells[0], *cells[1]
	}
	return row
}

func (v *legacyElement) toNode(parent *legacyElement) node {
	b := v.Bounds
	n := node{ID: v.ID, ParentID: v.Owner, Type: legacyNodes[v.Type], Width: b.Width, Height: b.Height, Position: point{b.X, b.Y}}
	if v.Type == "BPMNSwimlane" {
		n.Type = legacyLane
	}
	if parent != nil {
		n.Position.X -= parent.Bounds.X
		n.Position.Y -= parent.Bounds.Y
	}
	if n.Type == nodeComponentInterface || n.Type == nodeDeploymentInterface {
		n.Position.X += (n.Width - interfaceSize) / 2
		n.Position.Y += (n.Height - interfaceSize) / 2
		n.Width, n.Height = interfaceSize, interfaceSize
	}
	data := &n.Data
	data.Name, data.FillColor, data.TextColor, data.StrokeColor = v.Name, v.FillColor, v.TextColor, v.StrokeColor
	showHeader := v.DisplayStereotype == nil || *v.DisplayStereotype
	switch v.Type {
	case "AbstractClass":
		data.IsAbstract = true
	case "Interface", "Enumeration":
		data.Stereotype = strings.ToLower(v.Type)
	case "DeploymentNode":
		data.Stereotype = v.Stereotype
		data.IsComponentHeaderShown = showHeader
	case "DeploymentComponent", "Component":
		data.IsComponentHeaderShown = showHeader
	case "Subsystem", "ComponentSubsystem":
		data.IsComponentSubsystemHeaderShown = showHeader
	case "PetriNetPlace":
		data.Tokens = v.AmountOfTokens
		data.Capacity = legacyCapacity(v.Capacity)
	case "BPMNTask":
		data.TaskType = orDefault(v.TaskType, "default")
		data.Marker = orDefault(v.Marker, "none")
	case "BPMNGateway":
		data.GatewayType = orDefault(v.GatewayType, "exclusive")
	case "BPMNStartEvent", "BPMNIntermediateEvent", "BPMNEndEvent":
		data.EventType = orDefault(v.EventType, "default")
	case "ReachabilityGraphMarking":
		data.IsInitialMarking = v.IsInitialMarking
	}
	return n
}

func orDefault(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// JavaScript parseFloat consumes the longest decimal prefix, including
// an exponent only if it is complete. Go also accepts hex and underscores.
var decimalPrefix = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)

// ECMAScript whitespace includes the BOM and excludes the next-line control.
func jsWhitespace(r rune) bool {
	return r == '\uFEFF' || (r != '\u0085' && unicode.IsSpace(r))
}

func legacyCapacity(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	text := string(raw)
	if raw[0] == '"' {
		if json.Unmarshal(raw, &text) != nil {
			return nil
		}
		text = decimalPrefix.FindString(strings.TrimLeftFunc(text, jsWhitespace))
	}
	capacity, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil
	}
	if capacity == 0 {
		return json.RawMessage("0")
	}
	value, _ := json.Marshal(capacity)
	return value
}
