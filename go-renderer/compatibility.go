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
	if err := d.recoverChildNodes(); err != nil {
		return err
	}
	if d.Type == diagramBPMN {
		d.repairDataAssociations()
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

const (
	legacyLane = "bpmnswimlane"
	legacyRow  = "sfcactiontablerow"
)

// Older editor imports could retain v3 children with lowercased type names.
// Validate IDs before removing records, regardless of parent/child order.
func (d *diagram) recoverChildNodes() error {
	var childType, parentType string
	switch d.Type {
	case diagramBPMN:
		childType, parentType = legacyLane, nodeBpmnPool
	case diagramSfc:
		childType, parentType = legacyRow, nodeSfcActionTable
	default:
		return nil
	}
	var children []*node
	for i := range d.Nodes {
		if d.Nodes[i].Type == childType {
			children = append(children, &d.Nodes[i])
		}
	}
	if len(children) == 0 {
		return nil
	}
	index := make(map[string]*node, len(d.Nodes))
	for i := range d.Nodes {
		n := &d.Nodes[i]
		if n.ID == "" || index[n.ID] != nil {
			return fmt.Errorf("invalid or duplicate node ID %q", n.ID)
		}
		index[n.ID] = n
	}
	for _, n := range children {
		if parent := index[n.ParentID]; parent == nil || parent.Type != parentType {
			return fmt.Errorf("invalid %s parent %q", childType, n.ParentID)
		}
	}
	if childType == legacyLane {
		d.flattenLanes(index)
	} else {
		foldActionRows(children, index)
	}
	// Any connector to a removed record will fail normal endpoint validation.
	d.Nodes = slices.DeleteFunc(d.Nodes, func(n node) bool { return n.Type == childType })
	return nil
}

// Legacy bounds are already parent-relative here. Compose both offsets
// once so a task keeps its canvas position when reparented to its pool.
func (d *diagram) flattenLanes(index map[string]*node) {
	for i := range d.Nodes {
		n := &d.Nodes[i]
		if lane := index[n.ParentID]; lane != nil && lane.Type == legacyLane {
			n.Position.X += lane.Position.X
			n.Position.Y += lane.Position.Y
			n.ParentID = lane.ParentID
		}
	}
}

func foldActionRows(rows []*node, index map[string]*node) {
	slices.SortStableFunc(rows, func(a, b *node) int { return cmp.Compare(a.Position.Y, b.Position.Y) })
	// Preserve newer edits to embedded rows in partially converted tables.
	seen := make(map[string]map[metadataString]bool)
	for _, n := range rows {
		table := index[n.ParentID]
		ids := seen[table.ID]
		if ids == nil {
			ids = make(map[metadataString]bool)
			for _, row := range table.Data.ActionRows {
				ids[row.ID] = true
			}
			seen[table.ID] = ids
		}
		if ids[metadataString(n.ID)] {
			continue
		}
		data := &n.Data
		row := actionRow{
			ID: metadataString(n.ID), Name: data.Name, FillColor: data.FillColor,
			StrokeColor: data.StrokeColor, TextColor: data.TextColor,
		}
		table.Data.ActionRows = append(table.Data.ActionRows, decodeActionRow(row))
	}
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
