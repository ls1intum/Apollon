package diagram

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// normalize handles historical v4 representations and the editor's v2/v3
// import output. Layout and drawing consume only the resulting v4 model.
func (d *diagram) normalize(spec notation) error {
	if d.Type == diagramBPMN {
		if err := d.removePoolMetadata(); err != nil {
			return err
		}
		d.repairDataAssociations()
	}
	for i := range d.Nodes {
		n := &d.Nodes[i]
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
		if edgeDefinitions[e.Type].annotation == sfcCondition {
			e.condition = parseCondition(e.Data.Label)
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

// The v2/v3 importer can leave legacy lane records inside a BPMN pool.
// The editor paints only the pool. Remove only pool-owned metadata before
// layout so a lane can't become an invisible obstacle or edge endpoint.
func (d *diagram) removePoolMetadata() error {
	const lane = "bpmnswimlane"
	if !slices.ContainsFunc(d.Nodes, func(n node) bool { return n.Type == lane }) {
		return nil
	}
	kinds := make(map[string]string, len(d.Nodes))
	for _, n := range d.Nodes {
		if _, ok := kinds[n.ID]; ok || n.ID == "" {
			return fmt.Errorf("invalid BPMN node ID %q", n.ID)
		}
		kinds[n.ID] = n.Type
	}
	for _, n := range d.Nodes {
		if n.Type == lane && kinds[n.ParentID] != nodeBpmnPool {
			return fmt.Errorf("invalid swimlane parent %q", n.ParentID)
		}
	}
	d.Nodes = slices.DeleteFunc(d.Nodes, func(n node) bool { return n.Type == lane })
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

func parseCondition(label string) transitionCondition {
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
	return c
}
