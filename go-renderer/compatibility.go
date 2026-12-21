package diagram

import (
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
	if spec.straight && (strings.HasPrefix(d.Version, "4.0.") || strings.HasPrefix(d.Version, "4.1.")) {
		for i := range d.Edges {
			d.Edges[i].Data.Points = nil
		}
	}
	return nil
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
