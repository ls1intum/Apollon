package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type field struct{ name, key string }

var layoutSources = []struct {
	file   string
	fields []field
}{
	{"constants.ts", []field{
		{"headerHeight", "DEFAULT_HEADER_HEIGHT"},
		{"stereotypeHeight", "DEFAULT_HEADER_HEIGHT_WITH_STEREOTYPE"},
		{"attributeHeight", "DEFAULT_ATTRIBUTE_HEIGHT"},
		{"methodHeight", "DEFAULT_METHOD_HEIGHT"},
		{"padding", "DEFAULT_PADDING"},
		{"nodeStroke", "LINE_WIDTH"},
		{"edgeStroke", "LINE_WIDTH_EDGE"},
		{"iconStroke", "ICON_LINE_WIDTH"},
		{"arrowStroke", "arrow"},
		{"triangleStroke", "triangle"},
		{"rhombusStroke", "rhombus"},
		{"circleStroke", "circle"},
		{"socketStroke", "semicircle"},
		{"stereotypeLineHeight", "STEREOTYPE_LINE_HEIGHT"},
		{"stereotypeNameGap", "STEREOTYPE_NAME_GAP"},
		{"markerSize", "MARKER_BASE_SIZE"},
		{"bpmnMarkerSize", "BPMN_MARKER_SIZE"},
		{"rhombusSize", "RHOMBUS_MARKER_SIZE"},
		{"rhombusHeightFactor", "RHOMBUS_HEIGHT_FACTOR"},
	}},
	{"utils/exportUtils.ts", []field{
		{"centralBaselineShiftEm", "central"},
	}},
	{"components/svgs/nodes/HeaderSection.tsx", []field{
		{"classStereotypeHalfGap", "STEREOTYPE_HALF_GAP"},
	}},
	{"components/svgs/nodes/componentDiagram/ComponentSubsystemNodeSVG.tsx", []field{
		{"subsystemSideReserve", "SUBSYSTEM_SIDE_RESERVE"},
	}},
	{"utils/edgeUtils.ts", []field{
		{"handleSnap", "HANDLE_SNAP_STEP_PX"},
		{"arcLength", "ARC_LENGTH_PX"},
	}},
	{"utils/geometry/nodeGeometry.ts", []field{
		{"packageTabHeight", "PACKAGE_TAB_HEIGHT"},
	}},
	{"utils/geometry/routingConstants.ts", []field{
		{"snap", "SNAP_TO_GRID_PX"},
		{"extension", "EXTRA_SPACE_FOR_EXTENSION"},
		{"loopStub", "STUB_LENGTH"},
		{"bridgeWidth", "EDGE_LINE_JUMP_WIDTH"},
		{"bridgeHeight", "EDGE_LINE_JUMP_HEIGHT"},
		{"labelGap", "LABEL_GAP"},
		{"labelLineHeight", "LABEL_LINE_HEIGHT"},
		{"labelHalfExtent", "LABEL_NOMINAL_HALF_EXTENT"},
		{"interfaceSize", "INTERFACE_SIZE"},
		{"interfaceStroke", "INTERFACE_STROKE_WIDTH"},
		{"socketGap", "INTERFACE_SOCKET_GAP"},
	}},
	{"utils/geometry/edgeLabelLayout.ts", []field{
		{"labelClearance", "LABEL_CLEARANCE"},
		{"maxArmSamples", "MAX_ARM_SAMPLES"},
	}},
	{"utils/geometry/orthogonalRouter.ts", []field{
		{"maxRouterCells", "MAX_CELLS"},
		{"maxRouterExpansions", "MAX_EXPANSIONS"},
	}},
	{"utils/geometry/routingCost.ts", []field{
		{"bendCells", "bendInGridCells"},
		{"crossingCost", "edgeCrossing"},
		{"overlapRate", "overlapPerPx"},
		{"cornerDistance", "crossingCornerClearance"},
		{"cornerCost", "crossingNearCorner"},
		{"softRate", "softCrossingPerPx"},
		{"hugRate", "huggingPerPx"},
		{"crowdRate", "crowdingPerPx"},
		{"crowdCells", "parallelCrowdingClearanceInGridCells"},
		{"clearanceRate", "clearancePerPxAtFullDeficit"},
		{"channelTieBreak", "channelImbalanceTieBreakPerPx"},
		{"sideChange", "preferredSideChangeInGridCells"},
		{"portDisplacement", "preferredPortDisplacementPerPx"},
	}},
}

// Go and TypeScript share these decimal spellings, including digit separators.
// Preserve precision for small routing rates and reject octal-looking literals.
const decimal = `(?:0|[1-9](?:_?[0-9])*)(?:\.[0-9]+)?`

func number(source, key string) (string, error) {
	return matchValue(source, key, decimal)
}

// A standalone const ends before the next top-level declaration, allowing
// intervening comments. Reject a continued expression on a later line.
var declarationEnd = regexp.MustCompile(`(?s)^\s*(?:(?://[^\n]*|/\*.*?\*/)\s*)*(?:$|(?:export|const|type|function|interface)\s)`)

// Only accept the known arithmetic shapes in the editor. Capture numeric
// operands, never copy or evaluate arbitrary TypeScript expressions.
func matchValue(source, key, pattern string) (string, error) {
	k := regexp.QuoteMeta(key)
	re := regexp.MustCompile(`(?m)^[ \t]*(?:(?:export\s+)?const\s+` + k + `\s*=|` + k + `\s*:)`)
	matches := re.FindAllStringIndex(source, -1)
	if len(matches) != 1 {
		return "", fmt.Errorf("expected one definition for %s", key)
	}
	start := matches[0][1]
	line, rest, _ := strings.Cut(strings.TrimSpace(source[start:]), "\n")
	expr := strings.TrimSpace(line)
	if source[start-1] == ':' {
		// A marker's width may include a trailing explanatory comment.
		expr, _, _ = strings.Cut(expr, "//")
		expr = strings.TrimSpace(expr)
		if !strings.HasSuffix(expr, ",") {
			return "", fmt.Errorf("expected a comma-terminated property for %s", key)
		}
		expr = strings.TrimSuffix(expr, ",")
	} else if !declarationEnd.MatchString(rest) {
		return "", fmt.Errorf("unexpected continuation of %s", key)
	}
	match := regexp.MustCompile("^" + pattern + "$").FindStringSubmatch(expr)
	if match == nil {
		return "", fmt.Errorf("unsupported %s expression %q", key, expr)
	}
	return match[len(match)-1], nil
}

func emitLayout(out *bytes.Buffer, lib fs.FS) error {
	font, err := fs.ReadFile(lib, "fontStack.ts")
	if err != nil {
		return err
	}
	size, err := number(string(font), "DEFAULT_FONT_SIZE")
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "const (\nfontSize = %s\n", size)
	for _, source := range layoutSources {
		data, err := fs.ReadFile(lib, source.file)
		if err != nil {
			return err
		}
		body := string(data)
		for _, f := range source.fields {
			value, err := number(body, f.key)
			if err != nil {
				return fmt.Errorf("%s: %w", source.file, err)
			}
			// Strokes may be fractional. Keep half-width arithmetic and SVG
			// formatting consistent even when TypeScript uses integer literals.
			if strings.HasSuffix(f.name, "Stroke") && !strings.Contains(value, ".") {
				value += ".0"
			}
			fmt.Fprintf(out, "%s = %s\n", f.name, value)
		}
		switch source.file {
		case "constants.ts":
			err = emitTextAndSockets(out, body, size)
		case "utils/geometry/routingConstants.ts":
			err = emitGeometry(out, body)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", source.file, err)
		}
	}
	out.WriteString(")\n\n")
	return nil
}

func emitTextAndSockets(out *bytes.Buffer, source, size string) error {
	if _, err := matchValue(source, "NAME_FONT_SIZE", "DEFAULT_FONT_SIZE"); err != nil {
		return err
	}
	scale, err := matchValue(source, "NAME_LINE_HEIGHT", `Math\.round\(DEFAULT_FONT_SIZE\s*\*\s*(`+decimal+`)\)`)
	if err != nil {
		return err
	}
	fontSize, err := strconv.ParseFloat(size, 64)
	if err != nil {
		return err
	}
	lineScale, err := strconv.ParseFloat(scale, 64)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "nameLineHeight = %.0f\n", math.Round(fontSize*lineScale))

	for _, arc := range []field{
		{"socketArcDegrees", "required-interface"},
		{"quarterSocketArcDegrees", "required-interface-quarter"},
		{"threeQuarterSocketArcDegrees", "required-interface-threequarter"},
	} {
		re := regexp.MustCompile(`"` + arc.key + `"\s*:\s*\{([^}]*)\}`)
		matches := re.FindAllStringSubmatch(source, -1)
		if len(matches) != 1 {
			return fmt.Errorf("expected one marker for %s", arc.key)
		}
		degrees, err := number(matches[0][1], "arcSpanDegrees")
		if err != nil {
			return fmt.Errorf("%s: %w", arc.key, err)
		}
		fmt.Fprintf(out, "%s = %s\n", arc.name, degrees)
	}
	return nil
}

func emitGeometry(out *bytes.Buffer, source string) error {
	// Check the public aliases as well as the private declarations they use.
	for _, alias := range []struct{ key, pattern string }{
		{"SIZE", "INTERFACE_SIZE"},
		{"RADIUS", "INTERFACE_RADIUS"},
		{"STROKE_WIDTH", "INTERFACE_STROKE_WIDTH"},
		{"SOCKET_GAP", "INTERFACE_SOCKET_GAP"},
		{"INTERFACE_RADIUS", `INTERFACE_SIZE\s*/\s*2`},
		{"MIN_STUB_LENGTH", `CANVAS\.SNAP_TO_GRID_PX`},
	} {
		if _, err := matchValue(source, alias.key, alias.pattern); err != nil {
			return err
		}
	}
	out.WriteString("interfaceRadius = interfaceSize / 2.0\nminStubLength = snap\n")
	for _, f := range []field{
		{"nodeClearance", "NODE_CLEARANCE_PX"},
		{"minNodeClearance", "MIN_NODE_CLEARANCE_PX"},
	} {
		cells, err := matchValue(source, f.key, `(`+decimal+`)\s*\*\s*CANVAS\.SNAP_TO_GRID_PX`)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s = %s * snap\n", f.name, cells)
	}
	stubs, err := matchValue(source, "EDGE_ROUTING_CORRIDOR_PAD_PX", `(`+decimal+`)\s*\*\s*EDGES\.STUB_LENGTH\s*\+\s*EDGES\.NODE_CLEARANCE_PX`)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "corridorPad = %s * loopStub + nodeClearance\n", stubs)
	return nil
}
