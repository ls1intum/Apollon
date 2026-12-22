/* eslint-disable @typescript-eslint/no-explicit-any --
 * The v3 → v4 converter walks legacy JSON payloads with no shared schema, so
 * every entry point has to accept `any` until it's narrowed inline. Replacing
 * these with proper types would require defining the full v3/v2 envelope and
 * isn't in scope here. */
import type { UMLModel, ApollonNode, ApollonEdge, Assessment } from "../typings"
import { normalizeLegacyDrawing } from "./legacyDrawing"
import { importTransitionLabel } from "../edges/labelTypes/sfcCondition"
import { transformEdges } from "../services/migration/EdgeTransformer"
import { STRAIGHT_HOOK_EDGE_TYPES } from "../edges/edgeRoutingBehavior"
import { UMLDiagramType } from "../types/DiagramType"
import { ClassStereotype } from "../types/nodes/enums"
import type { IPoint } from "../edges/Connection"
import type {
  V3DiagramFormat,
  V3UMLModel,
  V3UMLElement,
  V3UMLRelationship,
  V3Assessment,
} from "./v3Typings"
import { log } from "../logger"
import { applyTags, taggableElements } from "./tagUtils"
import { INTERFACE } from "./geometry/routingConstants"

import type {
  ClassNodeProps,
  ObjectNodeProps,
  CommunicationObjectNodeProps,
  ComponentNodeProps,
  ComponentSubsystemNodeProps,
  DeploymentNodeProps,
  DeploymentComponentProps,
  PetriNetPlaceProps,
  BPMNTaskProps,
  BPMNGatewayProps,
  BPMNEventProps,
  ReachabilityGraphMarkingProps,
} from "../types/nodes/NodeProps"
import type { MessageData } from "@/edges/EdgeProps"

/** Version 4.2 introduces authored INTERIOR waypoints for straight-hook edges.
 * Earlier 4.x files stored a full computed/rendered route in `data.points`; those
 * values must not be reinterpreted as user-authored bends. */
export const CURRENT_MODEL_VERSION = "4.2.0" as const
const STRAIGHT_WAYPOINT_MODEL_MINOR = 2

function normalizeImportedInterfaceGeometry(
  nodeType: string,
  position: { x: number; y: number },
  width: number,
  height: number
): { position: { x: number; y: number }; width: number; height: number } {
  const isInterfaceNode =
    nodeType === "componentInterface" || nodeType === "deploymentInterface"

  if (!isInterfaceNode) {
    return { position, width, height }
  }

  if (width === INTERFACE.SIZE && height === INTERFACE.SIZE) {
    return { position, width, height }
  }

  // Keep the node center stable while normalizing to the standard interface size.
  return {
    position: {
      x: position.x + (width - INTERFACE.SIZE) / 2,
      y: position.y + (height - INTERFACE.SIZE) / 2,
    },
    width: INTERFACE.SIZE,
    height: INTERFACE.SIZE,
  }
}

interface V2DiagramFormat {
  version: string
  size: {
    width: number
    height: number
  }
  type: string
  interactive: {
    elements: string[]
    relationships: string[]
  }
  elements: V3UMLElement[]
  relationships: V3UMLRelationship[]
  assessments: V3Assessment[]
}

/**
 * Convert v2 format to v4 format
 */
export function convertV2ToV4(v2Data: V2DiagramFormat): UMLModel {
  // First convert v2 to v3 structure
  const v3Data: V3DiagramFormat = {
    id: "converted-diagram-" + Date.now(), // Generate a unique ID
    title: "Converted Diagram",
    model: {
      version: "3.0.0",
      type: v2Data.type,
      size: v2Data.size,
      interactive: {
        elements: {},
        relationships: {},
      },
      elements: {},
      relationships: {},
      assessments: {},
    },
  }

  if (v2Data.interactive?.elements) {
    v2Data.interactive.elements.forEach((id) => {
      v3Data.model.interactive.elements[id] = true
    })
  }

  if (v2Data.interactive?.relationships) {
    v2Data.interactive.relationships.forEach((id) => {
      v3Data.model.interactive.relationships[id] = true
    })
  }

  if (v2Data.elements) {
    v2Data.elements.forEach((element) => {
      v3Data.model.elements[element.id] = element
    })
  }
  if (v2Data.relationships) {
    v2Data.relationships.forEach((relationship) => {
      v3Data.model.relationships[relationship.id] = relationship
    })
  }

  if (v2Data.assessments) {
    v2Data.assessments.forEach((assessment) => {
      v3Data.model.assessments[assessment.modelElementId] = assessment
    })
  }

  return convertV3ToV4(v3Data)
}

/**
 * Check if data is in v2 format
 */
export function isV2Format(data: any): data is V2DiagramFormat {
  return (
    data &&
    typeof data.version === "string" &&
    data.version.startsWith("2.") &&
    data.size &&
    data.type &&
    Array.isArray(data.elements) &&
    Array.isArray(data.relationships) &&
    Array.isArray(data.assessments) &&
    data.interactive &&
    Array.isArray(data.interactive.elements) &&
    Array.isArray(data.interactive.relationships) &&
    !data.model
  )
}

/**
 * Convert v3 handle directions to v4 handle IDs
 * V3 uses Direction enum, V4 uses HandleId enum
 */
export function convertV3HandleToV4(v3Handle: string): string {
  const handleMap: Record<string, string> = {
    // Main directions
    Up: "top",
    Right: "right",
    Down: "bottom",
    Left: "left",

    // Diagonal/corner handles
    Upright: "right-top",
    Upleft: "left-top",
    Downright: "right-bottom",
    Downleft: "left-bottom",

    // Handle intermediate positions if they exist in V3
    RightTop: "top-right",
    RightBottom: "bottom-right",
    LeftTop: "top-left",
    LeftBottom: "bottom-left",

    // Legacy iOS dialect for the top/bottom-edge quarter handles (web v3 uses
    // RightTop/LeftBottom for the same ports). Without these they hit the
    // lowercase fallback below, producing invalid handle ids that mis-route.
    Topright: "top-right",
    Topleft: "top-left",
    Bottomright: "bottom-right",
    Bottomleft: "bottom-left",
  }

  return handleMap[v3Handle] || v3Handle.toLowerCase()
}

/**
 * Convert v3 node types to v4 node types
 */
export function convertV3NodeTypeToV4(v3Type: string): string {
  const typeMap: Record<string, string> = {
    // Class Diagram
    Class: "class",
    AbstractClass: "class",
    Interface: "class",
    Enumeration: "class",
    Package: "package",
    ClassAttribute: "classAttribute",
    ClassMethod: "classMethod",

    // Activity Diagram
    ActivityInitialNode: "activityInitialNode",
    ActivityFinalNode: "activityFinalNode",
    ActivityActionNode: "activityActionNode",
    ActivityObjectNode: "activityObjectNode",
    ActivityForkNode: "activityForkNode",
    ActivityForkNodeHorizontal: "activityForkNodeHorizontal",
    ActivityMergeNode: "activityMergeNode",
    ActivityDecisionNode: "activityMergeNode",
    Activity: "activity",

    // Use Case Diagram
    UseCase: "useCase",
    UseCaseActor: "useCaseActor",
    UseCaseSystem: "useCaseSystem",

    // Communication Diagram
    CommunicationObject: "communicationObjectName",

    // Component Diagram
    Component: "component",
    ComponentInterface: "componentInterface",
    Subsystem: "componentSubsystem",
    ComponentSubsystem: "componentSubsystem",

    // Deployment Diagram
    DeploymentNode: "deploymentNode",
    DeploymentComponent: "deploymentComponent",
    DeploymentArtifact: "deploymentArtifact",
    DeploymentInterface: "deploymentInterface",

    // Object Diagram
    ObjectName: "objectName",
    ObjectAttribute: "objectAttribute",
    ObjectMethod: "objectMethod",

    // Petri Net
    PetriNetPlace: "petriNetPlace",
    PetriNetTransition: "petriNetTransition",

    // Reachability Graph
    ReachabilityGraphMarking: "reachabilityGraphMarking",

    // Syntax Tree
    SyntaxTreeNonterminal: "syntaxTreeNonterminal",
    SyntaxTreeTerminal: "syntaxTreeTerminal",

    // Flowchart
    FlowchartProcess: "flowchartProcess",
    FlowchartDecision: "flowchartDecision",
    FlowchartInputOutput: "flowchartInputOutput",
    FlowchartFunctionCall: "flowchartFunctionCall",
    FlowchartTerminal: "flowchartTerminal",

    // BPMN
    BPMNTask: "bpmnTask",
    BPMNGateway: "bpmnGateway",
    BPMNStartEvent: "bpmnStartEvent",
    BPMNIntermediateEvent: "bpmnIntermediateEvent",
    BPMNEndEvent: "bpmnEndEvent",
    BPMNSubprocess: "bpmnSubprocess",
    BPMNTransaction: "bpmnTransaction",
    BPMNCallActivity: "bpmnCallActivity",
    BPMNAnnotation: "bpmnAnnotation",
    BPMNDataObject: "bpmnDataObject",
    BPMNDataStore: "bpmnDataStore",
    BPMNPool: "bpmnPool",
    // v4 has no lane. A pool within the pool draws the same named rectangle.
    BPMNSwimlane: "bpmnPool",
    BPMNGroup: "bpmnGroup",

    // SFC Diagram
    SfcStart: "sfcStart",
    SfcStep: "sfcStep",
    SfcActionTable: "sfcActionTable",
    SfcTransitionBranch: "sfcTransitionBranch",
    SfcJump: "sfcJump",
    SfcPreviewSpacer: "sfcPreviewSpacer",

    // Special nodes
    ColorLegend: "colorDescription",
    ColorDescription: "colorDescription",
    TitleAndDescription: "titleAndDesctiption", // Note the typo in V4: "desctiption"
  }

  return typeMap[v3Type] || v3Type.toLowerCase()
}

/**
 * Convert v3 edge types to v4 edge types
 */
export function convertV3EdgeTypeToV4(
  v3Type: string,
  flowType?: string
): string {
  const edgeTypeMap: Record<string, string> = {
    // Class Diagram
    ClassBidirectional: "ClassBidirectional",
    ClassUnidirectional: "ClassUnidirectional",
    ClassInheritance: "ClassInheritance",
    ClassRealization: "ClassRealization",
    ClassDependency: "ClassDependency",
    ClassAggregation: "ClassAggregation",
    ClassComposition: "ClassComposition",

    // Activity Diagram
    ActivityControlFlow: "ActivityControlFlow",

    // Use Case Diagram
    UseCaseAssociation: "UseCaseAssociation",
    UseCaseInclude: "UseCaseInclude",
    UseCaseExtend: "UseCaseExtend",
    UseCaseGeneralization: "UseCaseGeneralization",

    // Communication Diagram
    CommunicationLink: "CommunicationLink",

    // Component Diagram
    ComponentDependency: "ComponentDependency",
    ComponentInterfaceProvided: "ComponentProvidedInterface",
    ComponentInterfaceRequired: "ComponentRequiredInterface",
    ComponentInterfaceRequiredQuarter: "ComponentRequiredQuarterInterface",
    ComponentInterfaceRequiredThreeQuarter:
      "ComponentRequiredThreeQuarterInterface",

    // Deployment Diagram
    DeploymentDependency: "DeploymentDependency",
    DeploymentAssociation: "DeploymentAssociation",
    DeploymentInterfaceProvided: "DeploymentProvidedInterface",
    DeploymentInterfaceRequired: "DeploymentRequiredInterface",
    DeploymentInterfaceRequiredQuarter: "DeploymentRequiredQuarterInterface",
    DeploymentInterfaceRequiredThreeQuarter:
      "DeploymentRequiredThreeQuarterInterface",

    // Object Diagram
    ObjectLink: "ObjectLink",

    // Petri Net
    PetriNetArc: "PetriNetArc",

    // Reachability Graph
    ReachabilityGraphArc: "ReachabilityGraphArc",

    // Syntax Tree
    SyntaxTreeLink: "SyntaxTreeLink",

    // Flowchart
    FlowchartFlowline: "FlowChartFlowline",
    SfcTransition: "SfcDiagramEdge",
  }
  if (v3Type === "BPMNFlow" && flowType) {
    const flowTypeMap: Record<string, string> = {
      sequence: "BPMNSequenceFlow",
      message: "BPMNMessageFlow",
      association: "BPMNAssociationFlow",
      dataAssociation: "BPMNDataAssociationFlow",
      "data association": "BPMNDataAssociationFlow",
    }
    return flowTypeMap[flowType] || "BPMNSequenceFlow" // Default to sequence flow
  }

  return edgeTypeMap[v3Type] || v3Type
}

/**
 * Calculate relative position within parent bounds
 */
function calculateRelativePosition(
  child: V3UMLElement,
  parent: V3UMLElement
): { x: number; y: number } {
  return {
    x: child.bounds.x - parent.bounds.x,
    y: child.bounds.y - parent.bounds.y,
  }
}

/**
 * Order child elements top-to-bottom by bounds.y. V3 stored class/object
 * attributes and methods as separate child elements and rendered them by
 * vertical position (UMLElement.verticallySortedChildren); object key order is
 * not a reliable proxy, so sort before folding them into a parent node.
 * Mutates in place — callers pass a fresh `Object.values(...)` array.
 */
function sortedByBoundsY(elements: V3UMLElement[]): V3UMLElement[] {
  return elements.sort((a, b) => (a.bounds?.y ?? 0) - (b.bounds?.y ?? 0))
}

/**
 * Convert V3 node data to V4 node data format
 */
function convertV3NodeDataToV4(
  element: V3UMLElement,
  allElements: Record<string, V3UMLElement>
): any {
  const baseData = {
    name: element.name,
    ...(element.fillColor && { fillColor: element.fillColor }),
    ...(element.strokeColor && { strokeColor: element.strokeColor }),
    ...(element.textColor && { textColor: element.textColor }),
    ...(element.highlight && { highlight: element.highlight }),
    ...(element.assessmentNote && { assessmentNote: element.assessmentNote }),
  }

  switch (element.type) {
    case "Class":
    case "AbstractClass":
    case "Interface":
    case "Enumeration": {
      const attributes: Array<{ id: string; name: string }> = []
      const methods: Array<{ id: string; name: string }> = []
      sortedByBoundsY(Object.values(allElements)).forEach((childElement) => {
        if (childElement.owner === element.id) {
          if (childElement.type === "ClassAttribute") {
            attributes.push({
              id: childElement.id,
              name: childElement.name,
              ...(childElement.fillColor && {
                fillColor: childElement.fillColor,
              }),
              ...(childElement.textColor && {
                textColor: childElement.textColor,
              }),
            })
          } else if (childElement.type === "ClassMethod") {
            methods.push({
              id: childElement.id,
              name: childElement.name,
              ...(childElement.fillColor && {
                fillColor: childElement.fillColor,
              }),
              ...(childElement.textColor && {
                textColor: childElement.textColor,
              }),
            })
          }
        }
      })

      // Determine metaclass keyword (interface/enumeration) and the abstract
      // modifier separately: UML abstractness is a property (italic name), not a
      // keyword, so `AbstractClass` maps to `isAbstract`, never to a stereotype.
      let stereotype: ClassStereotype | undefined
      let isAbstract = false
      if (element.type === "AbstractClass") {
        isAbstract = true
      } else if (element.type === "Interface") {
        stereotype = ClassStereotype.Interface
      } else if (element.type === "Enumeration") {
        stereotype = ClassStereotype.Enumeration
      }

      const classData: ClassNodeProps = {
        ...baseData,
        methods,
        attributes,
        ...(stereotype && { stereotype }),
        ...(isAbstract && { isAbstract: true }),
      }
      return classData
    }

    case "ObjectName": {
      const attributes: Array<{ id: string; name: string }> = []
      const methods: Array<{ id: string; name: string }> = []

      sortedByBoundsY(Object.values(allElements)).forEach((childElement) => {
        if (childElement.owner === element.id) {
          if (childElement.type === "ObjectAttribute") {
            attributes.push({
              id: childElement.id,
              name: childElement.name,
              ...(childElement.fillColor && {
                fillColor: childElement.fillColor,
              }),
              ...(childElement.textColor && {
                textColor: childElement.textColor,
              }),
            })
          } else if (childElement.type === "ObjectMethod") {
            methods.push({
              id: childElement.id,
              name: childElement.name,
              ...(childElement.fillColor && {
                fillColor: childElement.fillColor,
              }),
              ...(childElement.textColor && {
                textColor: childElement.textColor,
              }),
            })
          }
        }
      })

      const objectData: ObjectNodeProps = {
        ...baseData,
        methods,
        attributes,
      }
      return objectData
    }

    case "CommunicationObject": {
      const attributes: Array<{ id: string; name: string }> = []
      const methods: Array<{ id: string; name: string }> = []
      sortedByBoundsY(Object.values(allElements)).forEach((childElement) => {
        if (childElement.owner === element.id) {
          if (childElement.type === "ObjectAttribute") {
            attributes.push({
              id: childElement.id,
              name: childElement.name,
              ...(childElement.fillColor && {
                fillColor: childElement.fillColor,
              }),
              ...(childElement.textColor && {
                textColor: childElement.textColor,
              }),
            })
          } else if (childElement.type === "ObjectMethod") {
            methods.push({
              id: childElement.id,
              name: childElement.name,
              ...(childElement.fillColor && {
                fillColor: childElement.fillColor,
              }),
              ...(childElement.textColor && {
                textColor: childElement.textColor,
              }),
            })
          }
        }
      })
      const communicationData: CommunicationObjectNodeProps = {
        ...baseData,
        methods,
        attributes,
      }
      return communicationData
    }

    case "Component": {
      const componentData: ComponentNodeProps = {
        ...baseData,
        isComponentHeaderShown: element.displayStereotype !== false,
      }
      return componentData
    }

    case "Subsystem":
    case "ComponentSubsystem": {
      const subsystemData: ComponentSubsystemNodeProps = {
        ...baseData,
        isComponentSubsystemHeaderShown: element.displayStereotype !== false,
      }
      return subsystemData
    }

    case "DeploymentNode": {
      const deploymentData: DeploymentNodeProps = {
        ...baseData,
        isComponentHeaderShown: element.displayStereotype !== false,
        stereotype: element.stereotype || "",
      }
      return deploymentData
    }

    case "DeploymentComponent": {
      const deploymentComponentData: DeploymentComponentProps = {
        ...baseData,
        isComponentHeaderShown: element.displayStereotype !== false,
      }
      return deploymentComponentData
    }

    case "SfcActionTable":
      return { ...baseData, actionRows: [] }

    case "PetriNetPlace": {
      let capacity: number | "Infinity" = "Infinity"
      if (element.capacity !== undefined) {
        if (typeof element.capacity === "number") {
          capacity = element.capacity
        } else if (typeof element.capacity === "string") {
          if (element.capacity === "Infinity" || element.capacity === "∞") {
            capacity = "Infinity"
          } else {
            const parsed = parseFloat(element.capacity)
            capacity = isNaN(parsed) ? "Infinity" : parsed
          }
        }
      }

      const petriNetData: PetriNetPlaceProps = {
        ...baseData,
        tokens: element.amountOfTokens || 0,
        capacity,
      }
      return petriNetData
    }

    case "BPMNTask": {
      const bpmnTaskData: BPMNTaskProps = {
        ...baseData,
        taskType: (element.taskType as any) || "default",
        marker: (element.marker as any) || "none",
      }
      return bpmnTaskData
    }

    case "BPMNGateway": {
      const bpmnGatewayData: BPMNGatewayProps = {
        ...baseData,
        gatewayType: (element.gatewayType as any) || "exclusive",
      }
      return bpmnGatewayData
    }

    case "BPMNStartEvent": {
      const bpmnStartEventData: BPMNEventProps = {
        ...baseData,
        eventType: (element.eventType as any) || "default",
      }
      return bpmnStartEventData
    }

    case "BPMNIntermediateEvent": {
      const bpmnIntermediateEventData: BPMNEventProps = {
        ...baseData,
        eventType: (element.eventType as any) || "default",
      }
      return bpmnIntermediateEventData
    }

    case "BPMNEndEvent": {
      const bpmnEndEventData: BPMNEventProps = {
        ...baseData,
        eventType: (element.eventType as any) || "default",
      }
      return bpmnEndEventData
    }

    case "ReachabilityGraphMarking": {
      const reachabilityData: ReachabilityGraphMarkingProps = {
        ...baseData,
        isInitialMarking: element.isInitialMarking || false,
      }
      return reachabilityData
    }

    // For other BPMN elements that just need base data
    case "BPMNSubprocess":
    case "BPMNTransaction":
    case "BPMNCallActivity":
    case "BPMNAnnotation":
    case "BPMNDataObject":
    case "BPMNDataStore":
    case "BPMNPool":
    case "BPMNSwimlane":
    case "BPMNGroup":
      return baseData

    default:
      // For all other node types, return base data
      return baseData
  }
}

function isCurrentMessage(value: unknown): value is MessageData {
  return (
    !!value &&
    typeof value === "object" &&
    "id" in value &&
    typeof value.id === "string" &&
    value.id !== "" &&
    "text" in value &&
    typeof value.text === "string" &&
    "direction" in value &&
    (value.direction === "source" || value.direction === "target")
  )
}

// Both formats can be arrays. Legacy arrows name the sender, v4 arrows
// name the recipient. Keep valid siblings when a saved message is damaged.
export function convertV3MessagesToV4(
  messages: unknown,
  relationshipId = "link"
): MessageData[] {
  if (!messages || typeof messages !== "object") return []
  if (Array.isArray(messages) && messages.every(isCurrentMessage))
    return messages

  const values: unknown[] = Array.isArray(messages)
    ? messages
    : Object.values(messages)
  // Reserve explicit IDs first, including entries later in a mixed array.
  const ids = new Set<string>()
  for (const m of values) {
    if (m && typeof m === "object" && "id" in m && typeof m.id === "string")
      ids.add(m.id)
  }
  const result: MessageData[] = []
  for (const [index, m] of values.entries()) {
    if (!m || typeof m !== "object") continue
    // v3 pointed a message without a direction at "target", v4's "source".
    const given = "direction" in m ? m.direction : undefined
    const isLegacy = !("text" in m && typeof m.text === "string")
    const direction = given || (isLegacy ? "target" : "source")
    if (direction !== "source" && direction !== "target") continue
    let id = "id" in m && typeof m.id === "string" ? m.id : ""
    if (!id) {
      const prefix = `${relationshipId}-message-${index}`
      id = prefix
      for (let suffix = 1; ids.has(id); suffix++) id = `${prefix}-${suffix}`
      ids.add(id)
    }
    if ("text" in m && typeof m.text === "string") {
      result.push({ id, text: m.text, direction })
    } else if ("name" in m && typeof m.name === "string") {
      result.push({
        id,
        text: m.name,
        direction: direction === "source" ? "target" : "source",
      })
    }
  }
  return result
}

function convertV3ElementToV4Node(
  element: V3UMLElement,
  allElements: Record<string, V3UMLElement>
): ApollonNode {
  const nodeType = convertV3NodeTypeToV4(element.type)
  let position = { x: element.bounds.x, y: element.bounds.y }
  if (element.owner) {
    const parent = allElements[element.owner]
    if (parent) {
      position = calculateRelativePosition(element, parent)
    }
  }

  const data = convertV3NodeDataToV4(element, allElements)
  const normalizedGeometry = normalizeImportedInterfaceGeometry(
    nodeType,
    position,
    element.bounds.width,
    element.bounds.height
  )

  const baseNode: ApollonNode = {
    id: element.id,
    type: nodeType as any,
    position: normalizedGeometry.position,
    width: normalizedGeometry.width,
    height: normalizedGeometry.height,
    measured: {
      width: normalizedGeometry.width,
      height: normalizedGeometry.height,
    },
    data,
    ...(element.owner && { parentId: element.owner }),
  }

  return baseNode
}

/**
 * Convert v3 relationship to v4 edge
 */
function convertV3RelationshipToV4Edge(
  relationship: V3UMLRelationship
): ApollonEdge {
  const edgeType = convertV3EdgeTypeToV4(
    relationship.type,
    relationship.flowType
  )
  let points: IPoint[] = []
  if (relationship.path && relationship.path.length > 0) {
    points = relationship.path.map((point) => ({
      x: point.x + relationship.bounds.x,
      y: point.y + relationship.bounds.y,
    }))
  }
  // Straight-hook edges (use-case, syntax-tree, petri-net) render as diagonal lines
  // through INTERIOR waypoints only. The legacy v3 `path` is the full rendered
  // polyline including endpoints and was inert for these types, so importing it as
  // waypoints would sprout spurious (double-endpoint) bends. Clear it.
  if (STRAIGHT_HOOK_EDGE_TYPES.has(edgeType as string)) {
    points = []
  }

  const edge: ApollonEdge = {
    id: relationship.id,
    source: relationship.source.element,
    target: relationship.target.element,
    type: edgeType as any,
    sourceHandle: convertV3HandleToV4(relationship.source.direction || ""),
    targetHandle: convertV3HandleToV4(relationship.target.direction || ""),
    data: {
      label:
        relationship.type === "SfcTransition"
          ? importTransitionLabel(relationship.name || "")
          : relationship.name || "",
      sourceMultiplicity: relationship.source.multiplicity || "",
      targetMultiplicity: relationship.target.multiplicity || "",
      sourceRole: relationship.source.role || "",
      targetRole: relationship.target.role || "",
      isManuallyLayouted: relationship.isManuallyLayouted || false,
      messages: convertV3MessagesToV4(relationship.messages, relationship.id),
      // Preserve flowType for BPMN edges
      ...(relationship.flowType && { flowType: relationship.flowType }),
      // Visual properties
      ...(relationship.fillColor && { fillColor: relationship.fillColor }),
      ...(relationship.strokeColor && {
        strokeColor: relationship.strokeColor,
      }),
      ...(relationship.textColor && { textColor: relationship.textColor }),
      ...(relationship.highlight && { highlight: relationship.highlight }),
      ...(relationship.assessmentNote && {
        assessmentNote: relationship.assessmentNote,
      }),
      points: points,
    },
  }

  return edge
}

/**
 * Convert V3 assessment to V4 assessment
 */
function convertV3AssessmentToV4(v3Assessment: V3Assessment): Assessment {
  return {
    modelElementId: v3Assessment.modelElementId,
    elementType: v3Assessment.elementType as any, // This needs proper typing
    score: v3Assessment.score,
    ...(v3Assessment.feedback && { feedback: v3Assessment.feedback }),
    ...(v3Assessment.dropInfo && { dropInfo: v3Assessment.dropInfo }),
    ...(v3Assessment.label && { label: v3Assessment.label }),
    ...(v3Assessment.labelColor && { labelColor: v3Assessment.labelColor }),
    ...(v3Assessment.correctionStatus && {
      correctionStatus: v3Assessment.correctionStatus,
    }),
  }
}

/**
 * Main conversion function from v3 to v4 format
 */
export function convertV3ToV4(v3Data: V3DiagramFormat | V3UMLModel): UMLModel {
  // Support both wrapped and flat V3 shapes
  const model: V3UMLModel =
    (v3Data as V3DiagramFormat).model || (v3Data as V3UMLModel)
  const id = (v3Data as V3DiagramFormat).id || "converted-diagram-" + Date.now()
  const title = (v3Data as V3DiagramFormat).title || ""

  const nodes: ApollonNode[] = Object.values(model.elements)
    .filter(
      (element) =>
        ![
          "ClassAttribute",
          "ClassMethod",
          "ObjectAttribute",
          "ObjectMethod",
        ].includes(element.type)
    )
    .map((element) => convertV3ElementToV4Node(element, model.elements))

  const edges: ApollonEdge[] = Object.values(model.relationships).map(
    (relationship) => convertV3RelationshipToV4Edge(relationship)
  )

  const assessments: Record<string, Assessment> = {}
  if (model.assessments) {
    Object.entries(model.assessments).forEach(([id, v3Assessment]) => {
      try {
        assessments[id] = convertV3AssessmentToV4(v3Assessment)
      } catch (error) {
        log.warn(`Failed to convert assessment for element ${id}:`, error)
      }
    })
  }

  return normalizeLegacyDrawing({
    version: CURRENT_MODEL_VERSION,
    id,
    title,
    type: model.type as UMLDiagramType,
    nodes,
    edges,
    assessments,
    interactive:
      model.interactive &&
      (Object.values(model.interactive.elements ?? {}).some(Boolean) ||
        Object.values(model.interactive.relationships ?? {}).some(Boolean))
        ? {
            elements: Object.fromEntries(
              Object.entries(model.interactive.elements ?? {}).filter(
                ([, included]) => included
              )
            ),
            relationships: Object.fromEntries(
              Object.entries(model.interactive.relationships ?? {}).filter(
                ([, included]) => included
              )
            ),
          }
        : undefined,
  })
}

/**
 * Check if data is in v3 format
 */
export function isV3Format(data: any): data is V3DiagramFormat {
  // Accept both wrapped ({ id, title, model: V3UMLModel }) and flat V3 model
  const wrapped =
    data &&
    data.model &&
    data.model.version &&
    typeof data.model.version === "string" &&
    data.model.version.startsWith("3.") &&
    data.model.elements &&
    data.model.relationships &&
    typeof data.model.elements === "object" &&
    typeof data.model.relationships === "object"

  const flat =
    data &&
    data.version &&
    typeof data.version === "string" &&
    data.version.startsWith("3.") &&
    data.elements &&
    data.relationships &&
    typeof data.elements === "object" &&
    typeof data.relationships === "object"

  return !!(wrapped || flat)
}

/**
 * Check if data is in v4 format
 */
export function isV4Format(data: any): data is UMLModel {
  return (
    data &&
    typeof data.version === "string" &&
    data.version.startsWith("4.") &&
    Array.isArray(data.nodes) &&
    Array.isArray(data.edges) &&
    data.edges.every(
      (edge: unknown) =>
        edge != null &&
        typeof edge === "object" &&
        ((edge as { data?: unknown }).data == null ||
          typeof (edge as { data: unknown }).data === "object")
    )
  )
}

/**
 * Bring class nodes from earlier 4.x models onto the current stereotype shape,
 * in place and idempotently:
 *   - `stereotype: "Abstract"` → `isAbstract: true` (abstractness is a modifier,
 *     an italic name — not a keyword), shedding the now-absent keyword line's
 *     10px of header height so the box isn't left with a dead band.
 *   - `stereotype: "Interface" | "Enumeration"` → the lowercase keyword spelling
 *     (`"interface"` / `"enumeration"`) required by UML 2.5.1 Table C.1.
 * Already-current models pass through untouched, so this is safe to run on every
 * load (see `normalizeModel`), covering v4 pass-through, v3/v2 conversions, and
 * direct editor hydration in one place.
 */
export function normalizeClassStereotypes(model: UMLModel): UMLModel {
  const V4_STEREOTYPE: Record<string, ClassStereotype> = {
    Interface: ClassStereotype.Interface,
    Enumeration: ClassStereotype.Enumeration,
  }
  for (const node of model.nodes) {
    if (node.type !== "class") continue
    const data = node.data as ClassNodeProps
    const raw = data.stereotype as unknown as string | undefined
    if (raw === "Abstract") {
      data.isAbstract = true
      delete (data as { stereotype?: unknown }).stereotype
      if (typeof node.height === "number") node.height -= 10
      if (node.measured && typeof node.measured.height === "number") {
        node.measured.height -= 10
      }
    } else if (raw && raw in V4_STEREOTYPE) {
      data.stereotype = V4_STEREOTYPE[raw]
    }
    // A keyword and the abstract modifier are mutually exclusive: an «interface»
    // is inherently abstract, an «enumeration» can't be. Drop a stray modifier if
    // both are set. No height change — abstractness never adds a header line.
    if (data.stereotype && data.isAbstract) {
      data.isAbstract = false
    }
  }
  return model
}

/**
 * Canonicalize host-defined tags on every taggable element. Mutates in place
 * (the other normalization passes do too) and is idempotent.
 */
export function normalizeElementTags(model: UMLModel): UMLModel {
  for (const { data } of taggableElements(model.nodes)) {
    if ("tags" in data) applyTags(data, data.tags)
  }
  return model
}

/**
 * Clear pre-feature straight-edge route caches before they can become authored
 * waypoints. Versions 4.0 and 4.1 used `data.points` as full rendered geometry for
 * these edge types; 4.2 changes the same field to interior-only user intent.
 *
 * This mutates in place like the other import normalizers and is idempotent.
 */
export function normalizeStraightEdgeWaypoints(model: UMLModel): UMLModel {
  const match = /^4\.(\d+)\.(\d+)$/.exec(model.version)
  if (!match) return model
  const minor = Number(match[1])
  if (minor < STRAIGHT_WAYPOINT_MODEL_MINOR) {
    for (const edge of model.edges) {
      if (!STRAIGHT_HOOK_EDGE_TYPES.has(edge.type ?? "")) continue
      const data = edge.data as
        | (Record<string, unknown> & { points?: unknown })
        | null
        | undefined
      if (data && Array.isArray(data.points)) data.points = []
    }
    model.version = CURRENT_MODEL_VERSION
  }
  return model
}

/**
 * Remove React Flow interaction state that older exports and captured fixtures
 * could persist. Imported models should contain only durable diagram data, not
 * the selection or drag state of the editor that produced the file.
 */
function stripRuntimeInteractionState(model: UMLModel): UMLModel {
  let changed = false

  const nodes = model.nodes.map((node) => {
    if (
      !("selected" in node) &&
      !("dragging" in node) &&
      !("resizing" in node)
    ) {
      return node
    }

    changed = true
    const persistentNode = { ...node } as ApollonNode & {
      selected?: unknown
      dragging?: unknown
      resizing?: unknown
    }
    delete persistentNode.selected
    delete persistentNode.dragging
    delete persistentNode.resizing
    return persistentNode
  })

  const edges = model.edges.map((edge) => {
    if (!("selected" in edge)) return edge

    changed = true
    const persistentEdge = { ...edge } as ApollonEdge & {
      selected?: unknown
    }
    delete persistentEdge.selected
    return persistentEdge
  })

  return changed ? { ...model, nodes, edges } : model
}

// Some older imports were saved as v4 with unconverted message arrays
// or a sequence flow where BPMN only permits a data association.
function repairImportedEdges(model: UMLModel) {
  if (model.type === UMLDiagramType.CommunicationDiagram) {
    for (const { type, id, data } of model.edges) {
      if (type !== "CommunicationLink" || data?.messages == null) continue
      const messages = convertV3MessagesToV4(data.messages, id)
      if (messages !== data.messages) data.messages = messages
    }
  } else if (model.type === UMLDiagramType.BPMN) {
    const dataNodes = new Set(
      model.nodes
        .filter(
          (n) => n.type === "bpmnDataObject" || n.type === "bpmnDataStore"
        )
        .map((n) => n.id)
    )
    for (const edge of model.edges) {
      if (
        edge.data?.flowType !== "data association" ||
        typeof edge.data.isManuallyLayouted !== "boolean"
      )
        continue
      if (
        edge.type === "BPMNSequenceFlow" &&
        (dataNodes.has(edge.source) || dataNodes.has(edge.target))
      ) {
        edge.type = "BPMNDataAssociationFlow"
      }
      // Retire the obsolete spelling so future user edits always win.
      edge.data.flowType = "dataAssociation"
    }
  }
}

/**
 * The single normalization pass every incoming model must pass through, whatever
 * its origin. Keep it idempotent and version-agnostic so already-saved `4.0.0`
 * files are repaired on load rather than gated behind a version check.
 */
export function normalizeModel(model: UMLModel): UMLModel {
  normalizeLegacyDrawing(model)
  repairImportedEdges(model)
  return stripRuntimeInteractionState(
    normalizeElementTags(
      normalizeClassStereotypes(normalizeStraightEdgeWaypoints(model))
    )
  )
}

/**
 * Universal import function that handles v2, v3 and v4 formats
 */
export function importDiagram(data: any | V3UMLModel): UMLModel {
  let model: UMLModel

  if (isV4Format(data)) {
    model = data
  } else if (isV3Format(data)) {
    model = convertV3ToV4(data)
  } else if (isV2Format(data)) {
    model = convertV2ToV4(data)
  } else if (data.model) {
    //playground
    return importDiagram(data.model)
  } else {
    throw new Error(
      "Unsupported diagram format. Only 2.x.x, 3.x.x and 4.x.x formats are supported."
    )
  }

  // Strip stale runtime-only edge geometry (computedSegments) from imports.
  return transformEdges(normalizeModel(model))
}
