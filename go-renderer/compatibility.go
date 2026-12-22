package diagram

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// normalize handles historical v4 representations and the editor's v2/v3
// import output. Layout and drawing consume only the resulting v4 model.
func (d *diagram) normalize(spec notation) error {
	switch d.Type {
	case diagramBPMN:
		d.repairLanes()
		d.repairDataAssociations()
	case diagramSfc:
		if err := d.foldActionRows(); err != nil {
			return err
		}
	}
	for i := range d.Nodes {
		n := &d.Nodes[i]
		if n.Type == "colorlegend" {
			n.Type = nodeColorDescription
		}
		if d.Type == diagramCommunicationDiagram && n.Type == nodeObjectName {
			n.Type = nodeCommunicationObjectName
		}
		if err := n.normalizeStereotype(); err != nil {
			return err
		}
	}
	// Prior to v4.2, straight links stored obsolete route coordinates.
	stalePoints := spec.straight && (strings.HasPrefix(d.Version, "4.0.") || strings.HasPrefix(d.Version, "4.1."))
	for i := range d.Edges {
		e := &d.Edges[i]
		if stalePoints {
			e.Data.Points = nil
		}
		legacy := e.Type == "SfcTransition"
		if legacy {
			e.Type = legacyEdges[e.Type]
		}
		if edgeDefinitions[e.Type].annotation == sfcCondition {
			e.condition = parseCondition(e.Data.Label, legacy)
		}
	}
	return nil
}

// Match the editor's repair of previously imported v4 BPMN edges. Use the
// old import marker and a data endpoint to distinguish stale sequence flows
// from explicit connector choices. Later edits use the canonical spelling.
func (d *diagram) repairDataAssociations() {
	dataNodes := make(map[string]bool)
	for i := range d.Nodes {
		n := &d.Nodes[i]
		if n.Type == nodeBpmnDataObject || n.Type == nodeBpmnDataStore {
			dataNodes[n.ID] = true
		}
	}
	for i := range d.Edges {
		e := &d.Edges[i]
		if e.Type == edgeBPMNSequenceFlow && e.Data.FlowType == "data association" &&
			e.Data.IsManuallyLayouted != nil && (dataNodes[e.Source] || dataNodes[e.Target]) {
			e.Type = edgeBPMNDataAssociationFlow
		}
	}
}

// Early v4 exports represented abstract classes as a stereotype.
func (n *node) normalizeStereotype() error {
	if n.Type == nodeDeploymentNode {
		return nil
	}
	d := &n.Data
	switch d.Stereotype {
	case "Abstract":
		d.IsAbstract = true
		d.Stereotype = ""
	case "Interface", "Enumeration", "interface", "enumeration":
		d.IsAbstract = false
		d.Stereotype = strings.ToLower(d.Stereotype)
	case "":
	default:
		return fmt.Errorf("unsupported stereotype %q on %q", d.Stereotype, n.ID)
	}
	return nil
}

// Older editor imports could retain v3 children with lowercased type names.
const (
	legacyLane = "bpmnswimlane"
	legacyRow  = "sfcactiontablerow"

	actionRowHeight = 30
)

// V4 has no lane. Like the editor, draw one as a named pool within its pool.
func (d *diagram) repairLanes() {
	lanes := make(map[string]string)
	for i := range d.Nodes {
		if n := &d.Nodes[i]; n.Type == legacyLane {
			n.Type = nodeBpmnPool
			lanes[n.ID] = n.ID
		}
	}
	d.reconnect(lanes)
}

// Point connectors at the shape that replaced a legacy child. The editor's
// placeholder had two unnamed ports, for targets at the top and for sources at
// the bottom.
func (d *diagram) reconnect(replacements map[string]string) {
	for i := range d.Edges {
		e := &d.Edges[i]
		if id, ok := replacements[e.Source]; ok {
			e.Source, e.SourceHandle = id, orDefault(e.SourceHandle, "bottom")
		}
		if id, ok := replacements[e.Target]; ok {
			e.Target, e.TargetHandle = id, orDefault(e.TargetHandle, "top")
		}
	}
}

// Fold saved rows into their table, regardless of parent/child order. A row
// dragged out of its table becomes a table of its own under the same ID.
func (d *diagram) foldActionRows() error {
	var rows []*node
	for i := range d.Nodes {
		if d.Nodes[i].Type == legacyRow {
			rows = append(rows, &d.Nodes[i])
		}
	}
	if len(rows) == 0 {
		return nil
	}
	ids := make(map[string]bool, len(d.Nodes))
	tables := make(map[string]*node)
	for i := range d.Nodes {
		n := &d.Nodes[i]
		if n.ID == "" || ids[n.ID] {
			return fmt.Errorf("invalid or duplicate node ID %q", n.ID)
		}
		ids[n.ID] = true
		if n.Type == nodeSfcActionTable {
			tables[n.ID] = n
		}
	}
	slices.SortStableFunc(rows, func(a, b *node) int { return cmp.Compare(a.Position.Y, b.Position.Y) })
	// Preserve newer edits to embedded rows in partially converted tables.
	seen := make(map[string]map[metadataString]bool)
	replacements := make(map[string]string, len(rows))
	for _, n := range rows {
		data := &n.Data
		row := decodeActionRow(actionRow{
			ID: metadataString(n.ID), Name: data.Name, FillColor: data.FillColor,
			StrokeColor: data.StrokeColor, TextColor: data.TextColor,
		})
		table := tables[n.ParentID]
		if table == nil {
			// The table draws no name or colors of its own.
			data.Name, data.FillColor, data.StrokeColor, data.TextColor = "", "", "", ""
			data.ActionRows = []actionRow{row}
			n.Type, n.Height = nodeSfcActionTable, actionRowHeight
			replacements[n.ID] = n.ID
			continue
		}
		replacements[n.ID] = table.ID
		embedded := seen[table.ID]
		if embedded == nil {
			embedded = make(map[metadataString]bool)
			for _, r := range table.Data.ActionRows {
				embedded[r.ID] = true
			}
			seen[table.ID] = embedded
		}
		if !embedded[row.ID] {
			embedded[row.ID] = true
			table.Data.ActionRows = append(table.Data.ActionRows, row)
		}
	}
	d.reconnect(replacements)
	d.Nodes = slices.DeleteFunc(d.Nodes, func(n node) bool { return n.Type == legacyRow })
	return nil
}

// The editor's importer emits the flag for both manual and generated
// legacy routes. In either case the old endpoints are stale.
func (e *edge) hasMigratedEndpoints() bool {
	return e.Data.IsManuallyLayouted != nil
}

// SfcDiagramEdge stores the transition as JSON inside a string. A missing
// label has no bar. Legacy plain text and objects default to showing one.
type transitionCondition struct {
	DisplayName string
	ShowBar     bool
	IsNegated   bool
}

func parseCondition(label string, legacy bool) transitionCondition {
	if label == "" {
		return transitionCondition{}
	}
	// A legacy condition can itself be valid JSON. Decoding directly into a
	// struct would also accept null, ignore unknown fields and fold key case.
	literal := transitionCondition{DisplayName: label, ShowBar: true}
	if !strings.HasPrefix(strings.TrimSpace(label), "{") {
		return literal
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(label), &fields); err != nil || len(fields) == 0 {
		return literal
	}
	c := transitionCondition{ShowBar: true}
	for key, value := range fields {
		var ok bool
		switch key {
		case "displayName":
			c.DisplayName, ok = value.(string)
		case "showBar":
			c.ShowBar, ok = value.(bool)
		case "isNegated":
			c.IsNegated, ok = value.(bool)
		}
		if !ok {
			return literal
		}
	}
	// The v3 editor suppressed the bar after clearing the display name.
	if _, explicit := fields["showBar"]; legacy && !explicit && fields["displayName"] == "" {
		c.ShowBar = false
	}
	return c
}
