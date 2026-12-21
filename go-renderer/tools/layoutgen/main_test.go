package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestParentTypes(t *testing.T) {
	const prefix = "const ROUTING_PARENT_NODE_TYPES = new Set(["
	for _, invalid := range []string{"", prefix + "])", prefix + "otherType])", prefix + `"package", ...extra])`, prefix + `"package", "package"])`} {
		if _, err := parentTypes([]byte(invalid)); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
	source := prefix + `
		"package",
		"bpmnCallActivity",
	])`
	names, err := parentTypes([]byte(source))
	if err != nil || !slices.Equal(names, []string{"package", "bpmnCallActivity"}) {
		t.Errorf("got %v, %v", names, err)
	}
}

func TestModelTypes(t *testing.T) {
	lib := fstest.MapFS{
		"types/DiagramType.ts": {Data: []byte(`export const UMLDiagramType = { BPMN: "BPMN" } as const`)},
		"modelElementTypes.ts": {Data: []byte(`export const DiagramNodeTypeRecord = {
			bpmnPool: "bpmnPool",
		} as const
export const DiagramEdgeTypeRecord = {
			BPMNMessageFlow:
				"BPMNMessageFlow",
		} as const`)},
		"utils/geometry/nodeGeometry.ts": {Data: []byte(`const ROUTING_PARENT_NODE_TYPES = new Set(["bpmnPool"])`)},
	}
	var out bytes.Buffer
	if err := emitModelTypes(&out, lib); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`diagramBPMN string = "BPMN"`, `nodeBpmnPool string = "bpmnPool"`, `edgeBPMNMessageFlow string = "BPMNMessageFlow"`, "case nodeBpmnPool:"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, &out)
		}
	}
	lib["utils/geometry/nodeGeometry.ts"].Data = []byte(`const ROUTING_PARENT_NODE_TYPES = new Set(["unknown"])`)
	if err := emitModelTypes(&out, lib); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Errorf("missing validation of unknown routing parent: %v", err)
	}
}

func TestRecordDrift(t *testing.T) {
	for _, fields := range []string{
		"", `x: "x", ...extra`, `x: Other.x`, `x: "different"`, `x: "x", x: "x"`,
		`x: "x", X: "X"`, `x: "x" y: "y"`, `x: "x", [key]: "y"`,
	} {
		if _, err := recordKeys("export const Types = {"+fields+"} as const", "Types"); err == nil {
			t.Errorf("accepted %q", fields)
		}
	}
}

func TestNumericConstant(t *testing.T) {
	for _, s := range []string{"", " X: 4 * y,", " X: 4,\n X: 5,", " X: 7+3,", " X: 4,\n X: expr,", " X: 00,", " X: 4__0,", " X: 4\n + 3,", "const X = 5\n * grid"} {
		if _, err := number(s, "X"); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	for source, want := range map[string]string{
		"  X: 30,":                "30",
		"  X: 0.000001,\r\n":      "0.000001",
		"export const X = 40_000": "40_000",
	} {
		if n, err := number(source, "X"); n != want || err != nil {
			t.Errorf("%s: got %s %v", source, n, err)
		}
	}
}

func TestGeometry(t *testing.T) {
	const source = `
const INTERFACE_RADIUS = INTERFACE_SIZE / 2
export const INTERFACE = Object.freeze({
  SIZE: INTERFACE_SIZE,
  RADIUS: INTERFACE_RADIUS,
  STROKE_WIDTH: INTERFACE_STROKE_WIDTH,
  SOCKET_GAP: INTERFACE_SOCKET_GAP,
} as const)
export const EDGES = Object.freeze({
  NODE_CLEARANCE_PX: 7 * CANVAS.SNAP_TO_GRID_PX,
  MIN_NODE_CLEARANCE_PX: 3 * CANVAS.SNAP_TO_GRID_PX,
  MIN_STUB_LENGTH: CANVAS.SNAP_TO_GRID_PX,
} as const)
export const EDGE_ROUTING_CORRIDOR_PAD_PX =
  4 * EDGES.STUB_LENGTH + EDGES.NODE_CLEARANCE_PX
`
	var out bytes.Buffer
	if err := emitGeometry(&out, source); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"interfaceRadius = interfaceSize / 2.0", "nodeClearance = 7 * snap", "minNodeClearance = 3 * snap", "corridorPad = 4 * loopStub + nodeClearance"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, &out)
		}
	}
	for _, old := range []string{"INTERFACE_SIZE / 2", "INTERFACE_SOCKET_GAP", "7 * CANVAS.SNAP_TO_GRID_PX", "EDGES.NODE_CLEARANCE_PX"} {
		if err := emitGeometry(&out, strings.Replace(source, old, "other", 1)); err == nil {
			t.Errorf("accepted changed %s", old)
		}
	}
}

func TestLineHeightAndSocketArcs(t *testing.T) {
	const source = `
  NAME_FONT_SIZE: DEFAULT_FONT_SIZE,
  NAME_LINE_HEIGHT: Math.round(DEFAULT_FONT_SIZE * 1.25),
  "required-interface": {
    arcSpanDegrees: 170,
  },
  "required-interface-threequarter": {
    arcSpanDegrees: 270,
  },
  "required-interface-quarter": {
    arcSpanDegrees: 90,
  },
`
	var out bytes.Buffer
	if err := emitTextAndSockets(&out, source, "18"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"nameLineHeight = 23", "socketArcDegrees = 170", "quarterSocketArcDegrees = 90", "threeQuarterSocketArcDegrees = 270"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, &out)
		}
	}
	for _, old := range []string{"Math.round", "required-interface-quarter", "270"} {
		if err := emitTextAndSockets(&out, strings.Replace(source, old, "other", 1), "18"); err == nil {
			t.Errorf("accepted changed %s", old)
		}
	}
}
