package diagram

import (
	"encoding/json"
	"fmt"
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

func legacyMessages(raw json.RawMessage) ([]message, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	type entry struct {
		Name, Text *string
		Direction  string
	}
	items, err := legacyValues[entry](raw, raw[0], 10000)
	if err != nil {
		return nil, err
	}
	result := make([]message, len(items))
	for i, m := range items {
		if m.Direction != "source" && m.Direction != "target" {
			return nil, fmt.Errorf("invalid direction for message %d", i)
		}
		// Old messages name the sender. A message with text is already in v4
		// and names the receiver, including in mixed arrays.
		switch {
		case m.Text != nil:
			result[i] = message{Text: *m.Text, Direction: m.Direction}
		case m.Name != nil:
			direction := "source"
			if m.Direction == "source" {
				direction = "target"
			}
			result[i] = message{Text: *m.Name, Direction: direction}
		default:
			return nil, fmt.Errorf("missing text for message %d", i)
		}
	}
	return result, nil
}
