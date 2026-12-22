package diagram

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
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

// These extension fields are hints for recovering old imports. Other clients
// can use the same keys for unrelated metadata, including numeric revisions.
type metadataString string

func (s *metadataString) UnmarshalJSON(raw []byte) error {
	*s = ""
	if raw[0] != '"' {
		return nil
	}
	return json.Unmarshal(raw, (*string)(s))
}

type actionRow struct {
	ID                                                  metadataString
	Identifier, Name, FillColor, StrokeColor, TextColor string
}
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
		IsManuallyLayouted *bool          `json:"isManuallyLayouted"`
		FlowType           metadataString `json:"flowType,omitempty"`
		Messages           messageList    `json:"messages"`
		Points             []point        `json:"points"`
		Label              string         `json:"label"`
		StrokeColor        string         `json:"strokeColor"`
		TextColor          string         `json:"textColor"`
		SourceAnchor       *anchor        `json:"sourceAnchor"`
		TargetAnchor       *anchor        `json:"targetAnchor"`
		SourceRole         string         `json:"sourceRole"`
		TargetRole         string         `json:"targetRole"`
		SourceMultiplicity string         `json:"sourceMultiplicity"`
		TargetMultiplicity string         `json:"targetMultiplicity"`
	} `json:"data"`
}
type diagram struct {
	Type, Version string
	Nodes         []node
	Edges         []edge
}
type box struct{ x, y, w, h float64 }

// Include the edge ID for fields with the wrong JSON type as well as for
// unsupported values caught during validation.
func (e *edge) UnmarshalJSON(raw []byte) error {
	type wireEdge edge
	if err := json.Unmarshal(raw, (*wireEdge)(e)); err != nil {
		return fmt.Errorf("edge %q: %w", e.ID, err)
	}
	return nil
}

// A request may wrap a saved editor model in an additional string or object.
func decodeModel(raw []byte) (diagram, error) {
	var d diagram
	if len(raw) > 4<<20 {
		return d, errors.New("input exceeds 4 MiB")
	}
	for depth := 0; depth <= 2; depth++ {
		var envelope struct {
			Model   json.RawMessage
			Version metadataString
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return d, err
		}
		if len(envelope.Model) == 0 {
			// Only the inner version selects an importer. The v4 decoder below
			// still requires a string for the model's actual version.
			if version := string(envelope.Version); legacyVersion.MatchString(version) {
				return importLegacy(raw, version)
			}
			if err := json.Unmarshal(raw, &d); err != nil {
				return d, err
			}
			return d, nil
		}
		raw = envelope.Model
		if raw[0] == '"' {
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return d, err
			}
			raw = []byte(s)
		}
	}
	return d, errors.New("too many model wrappers")
}

func parse(raw []byte) (diagram, error) {
	d, err := decodeModel(raw)
	if err != nil {
		return d, err
	}
	spec, ok := notations[d.Type]
	if !ok || !v4Version.MatchString(d.Version) {
		return d, errors.New("unsupported Apollon diagram type or version")
	}
	if err := d.normalize(spec); err != nil {
		return d, err
	}
	// Count after normalization, which folds legacy action rows into tables.
	if len(d.Nodes) == 0 || len(d.Nodes) > 1000 || len(d.Edges) > 2000 {
		return d, errors.New("unsupported node or edge count")
	}
	nodes := make(map[string]bool, len(d.Nodes))
	for _, n := range d.Nodes {
		nodes[n.ID] = true
		if !nodeDefinitions[n.Type].shared && !slices.Contains(spec.nodes, n.Type) {
			return d, fmt.Errorf("unsupported %s node %q", d.Type, n.Type)
		}
	}
	seen := make(map[string]bool, len(d.Edges))
	for i, e := range d.Edges {
		if e.ID == "" {
			return d, fmt.Errorf("edge %d: missing id", i)
		}
		if seen[e.ID] {
			return d, fmt.Errorf("edge %q: duplicate id", e.ID)
		}
		seen[e.ID] = true
		if err := e.validate(d.Type, spec, nodes); err != nil {
			return d, fmt.Errorf("edge %q: %w", e.ID, err)
		}
	}
	return d, nil
}

func (e edge) validate(diagramType string, spec notation, nodes map[string]bool) error {
	switch {
	case edgeDefinitions[e.Type].diagram != diagramType:
		return fmt.Errorf("unsupported type %q for %s", e.Type, diagramType)
	case !nodes[e.Source]:
		return fmt.Errorf("unknown source %q", e.Source)
	case !nodes[e.Target]:
		return fmt.Errorf("unknown target %q", e.Target)
	case paint(e.Data.StrokeColor, "#000") == "":
		return errors.New("invalid data.strokeColor")
	case paint(e.Data.TextColor, "#000") == "":
		return errors.New("invalid data.textColor")
	case !e.Data.SourceAnchor.valid():
		return errors.New("invalid data.sourceAnchor")
	case !e.Data.TargetAnchor.valid():
		return errors.New("invalid data.targetAnchor")
	}
	return e.validatePoints(spec.straight)
}

func (a *anchor) valid() bool {
	if a == nil {
		return true
	}
	_, err := named(a.Side)
	return err == nil && !strings.Contains(a.Side, "-") && a.Ratio >= 0 && a.Ratio <= 1
}

// Straight links store only interior waypoints. A saved orthogonal route
// includes both endpoints, which may be stale after a legacy migration.
func (e edge) validatePoints(straight bool) error {
	points := e.Data.Points
	if len(points) > 512 || (!straight && len(points) == 1) {
		return fmt.Errorf("invalid data.points count %d", len(points))
	}
	for i, p := range points {
		if math.Abs(p.X) > 1e6 || math.Abs(p.Y) > 1e6 {
			return fmt.Errorf("data.points[%d] outside bounds", i)
		}
		if !straight && !e.hasMigratedEndpoints() && i > 0 && points[i-1].X != p.X && points[i-1].Y != p.Y {
			return fmt.Errorf("diagonal segment ending at data.points[%d]", i)
		}
	}
	return nil
}
