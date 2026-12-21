package diagram

import (
	"encoding/json"
	"strings"
)

type legacyEndpoint struct{ Element, Direction, Multiplicity, Role string }
type legacyRelationship struct {
	ID, Name, Type, FlowType, TextColor, StrokeColor string
	Source, Target                                   legacyEndpoint
	IsManuallyLayouted                               bool
	Path                                             []point
	Bounds                                           legacyBounds
	Messages                                         json.RawMessage
}

func (r *legacyRelationship) toEdge(straight bool) (edge, error) {
	kind := orDefault(legacyEdges[r.Type], r.Type)
	// Keep the v3 type until normalization so saved and raw transitions
	// get the same default for a cleared label.
	if r.Type == "SfcTransition" {
		kind = r.Type
	}
	if r.Type == "BPMNFlow" && r.FlowType != "" {
		kind = orDefault(legacyFlows[r.FlowType], edgeBPMNSequenceFlow)
	}
	e := edge{ID: r.ID, Type: kind, Source: r.Source.Element, Target: r.Target.Element,
		SourceHandle: legacyHandle(r.Source.Direction), TargetHandle: legacyHandle(r.Target.Direction)}
	data := &e.Data
	data.Label = r.Name
	data.TextColor, data.StrokeColor = r.TextColor, r.StrokeColor
	data.IsManuallyLayouted = &r.IsManuallyLayouted
	data.SourceMultiplicity, data.TargetMultiplicity = r.Source.Multiplicity, r.Target.Multiplicity
	data.SourceRole, data.TargetRole = r.Source.Role, r.Target.Role
	// Legacy path points are relative to the relationship bounds. Straight
	// connectors stored their rendered endpoints, never authored waypoints.
	if !straight {
		data.Points = r.Path
		for i := range data.Points {
			data.Points[i].X += r.Bounds.X
			data.Points[i].Y += r.Bounds.Y
		}
	}
	messages, err := legacyMessages(r.Messages)
	data.Messages = messages
	return e, err
}

func legacyHandle(direction string) string {
	if h, ok := legacyHandles[direction]; ok {
		return h
	}
	return strings.ToLower(direction)
}

// A v4 document previously saved by the old importer can still contain
// legacy messages. Decode both representations identically on every path.
type messageList []message

func (list *messageList) UnmarshalJSON(raw []byte) error {
	messages, err := legacyMessages(raw)
	if err == nil {
		*list = messages
	}
	return err
}

func legacyMessages(raw json.RawMessage) ([]message, error) {
	// The editor treats a non-collection as an empty message list.
	if len(raw) == 0 || (raw[0] != '[' && raw[0] != '{') || string(raw) == "[]" || string(raw) == "{}" {
		return nil, nil
	}
	items, err := legacyValues[json.RawMessage](raw, raw[0], 10000)
	if err != nil {
		return nil, err
	}
	result := make([]message, 0, len(items))
	for _, item := range items {
		var m struct {
			Name, Text any
			Direction  string
		}
		// Match editor recovery. A broken entry must not hide valid siblings.
		if json.Unmarshal(item, &m) != nil || (m.Direction != "source" && m.Direction != "target") {
			continue
		}
		if text, ok := m.Text.(string); ok {
			result = append(result, message{Text: text, Direction: m.Direction})
		} else if name, ok := m.Name.(string); ok {
			// Legacy directions identify the sender. v4 names the receiver.
			direction := "source"
			if m.Direction == "source" {
				direction = "target"
			}
			result = append(result, message{Text: name, Direction: direction})
		}
	}
	return result, nil
}
