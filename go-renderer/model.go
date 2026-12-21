package diagram

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
)

// The wire version is independent of Apollon's package version.
var v4Version = regexp.MustCompile(`^4\.\d+\.\d+$`)

type point struct{ X, Y float64 }
type member struct {
	ID, Name, FillColor, TextColor string
	IsAbstract                     bool
}
type lane struct {
	ID, Name string
	Size     float64
}
type actionRow struct{ Identifier, Name, FillColor, StrokeColor, TextColor string }
type message struct{ Text, Direction string }
type node struct {
	labelSide          string
	metrics            *typography
	ID, Type, ParentID string
	Position           point
	Width, Height      float64
	Data               struct {
		Tokens                                                  int
		EventType, GatewayType, TaskType, Marker                string
		Title, Description                                      string
		IsComponentHeaderShown, IsComponentSubsystemHeaderShown bool
		ActionRows                                              []actionRow
		Capacity                                                json.RawMessage
		IsInitialMarking, ShowHint                              bool
		Name, Stereotype, Orientation                           string
		Lanes                                                   []lane
		IsAbstract                                              bool
		Attributes, Methods                                     []member
		FillColor, StrokeColor, TextColor                       string
	}
}
type anchor struct {
	Side  string
	Ratio float64
}
type edge struct {
	condition                                            transitionCondition
	socketRadius                                         float64
	reducedSocket                                        bool
	ID, Type, Source, Target, SourceHandle, TargetHandle string
	Data                                                 struct {
		IsManuallyLayouted                                                   *bool
		Messages                                                             []message
		Points                                                               []point
		Label, StrokeColor, TextColor                                        string
		SourceAnchor, TargetAnchor                                           *anchor
		Name, SourceRole, TargetRole, SourceMultiplicity, TargetMultiplicity string
	}
}
type diagram struct {
	Type, Version string
	Nodes         []node
	Edges         []edge
}
type box struct{ x, y, w, h float64 }

func parse(raw []byte) (diagram, error) {
	var d diagram
	if len(raw) > 4<<20 {
		return d, errors.New("input exceeds 4 MiB")
	}
	var outer struct{ Model json.RawMessage }
	if err := json.Unmarshal(raw, &outer); err != nil {
		return d, err
	}
	if body := outer.Model; len(body) > 0 {
		if body[0] == '"' {
			var s string
			if err := json.Unmarshal(body, &s); err != nil {
				return d, err
			}
			raw = []byte(s)
		} else {
			raw = body
		}
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		return d, err
	}
	spec, ok := notations[d.Type]
	if !ok || !v4Version.MatchString(d.Version) {
		return d, errors.New("unsupported Apollon diagram type or version")
	}
	if len(d.Nodes) == 0 || len(d.Nodes) > 1000 || len(d.Edges) > 2000 {
		return d, errors.New("unsupported node or edge count")
	}
	if err := d.normalize(spec); err != nil {
		return d, err
	}
	for _, n := range d.Nodes {
		if !nodeDefinitions[n.Type].shared && !slices.Contains(spec.nodes, n.Type) {
			return d, fmt.Errorf("unsupported %s node %q", d.Type, n.Type)
		}
	}
	for _, e := range d.Edges {
		if edgeDefinitions[e.Type].diagram != d.Type {
			return d, fmt.Errorf("unsupported %s edge %q", d.Type, e.Type)
		}
	}
	return d, nil
}
