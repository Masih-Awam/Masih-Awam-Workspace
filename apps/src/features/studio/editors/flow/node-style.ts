import {
  Archive,
  ArrowLeftRight,
  Antenna,
  Bot,
  CircleStop,
  Clock,
  CloudDownload,
  Code2,
  Braces,
  Diamond,
  MousePointerClick,
  Hourglass,
  CloudUpload,
  GitBranch,
  Compass,
  Layers,
  MessageSquare,
  Megaphone,
  FileJson,
  Globe,
  Play,
  KeyRound,
  Radio,
  Repeat,
  Route,
  ScrollText,
  Rows3,
  ShieldCheck,
  SquareEqual,
  StickyNote,
  Table2,
  TriangleAlert,
  UserCheck,
  Workflow,
  Zap,
  type LucideIcon,
} from "lucide-react";
import type { NodeType } from "@/domain/model";

/** One icon per node, so the toolbox and the canvas show the same picture for the same thing. */
export const NODE_ICONS: Record<NodeType, LucideIcon> = {
  start: Play,
  exceptionHandler: TriangleAlert,
  end: CircleStop,
  if: Diamond,
  forEach: Repeat,
  assign: SquareEqual,
  entityAction: Table2,
  aggregate: Layers,
  sql: Code2,
  runServerAction: Workflow,
  runRepositoryAction: Archive,
  checkRole: ShieldCheck,
  crypto: KeyRound,
  runLater: Hourglass,
  wait: Clock,
  humanApproval: UserCheck,
  startWorkflow: Route,
  runClientAction: MousePointerClick,
  callServiceOperation: CloudUpload,
  switch: GitBranch,
  navigate: Compass,
  feedbackMessage: MessageSquare,
  triggerEvent: Megaphone,
  callExternalService: CloudDownload,
  raiseException: TriangleAlert,
  httpResponse: Globe,
  httpInformational: Globe,
  jsonSerialize: Braces,
  jsonDeserialize: FileJson,
  log: ScrollText,
  comment: StickyNote,
  restService: Globe,
  grpcService: Zap,
  mcpService: Bot,
  httpStreamService: Radio,
  websocketService: ArrowLeftRight,
  mqttService: Antenna,
  amqpService: Rows3,
};

const TINTS = {
  control: "bg-sky-500/15 text-sky-700 dark:text-sky-300",
  data: "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300",
  logic: "bg-violet-500/15 text-violet-700 dark:text-violet-300",
  service: "bg-amber-500/15 text-amber-700 dark:text-amber-300",
  danger: "bg-red-500/15 text-red-700 dark:text-red-300",
  other: "bg-zinc-500/15 text-zinc-700 dark:text-zinc-300",
} as const;

/** The color of a node's icon tile: by group, with the node that raises an error set apart. */
export function nodeTint(type: NodeType, group: "Control" | "Data" | "Logic" | "Service" | "Other"): string {
  if (type === "raiseException") return TINTS.danger;
  return TINTS[group.toLowerCase() as keyof typeof TINTS];
}

/** The standard flowchart symbol each node is drawn as. */
export type NodeShape = "terminator" | "decision" | "process" | "predefined" | "preparation" | "io" | "database" | "annotation";

export const NODE_SHAPES: Record<NodeType, NodeShape> = {
  start: "terminator",
  exceptionHandler: "terminator",
  end: "terminator",
  raiseException: "terminator",
  httpResponse: "terminator",
  httpInformational: "io",
  jsonSerialize: "process",
  jsonDeserialize: "process",
  log: "process",
  if: "decision",
  assign: "process",
  runServerAction: "predefined",
  runRepositoryAction: "predefined",
  checkRole: "decision",
  crypto: "process",
  runLater: "predefined",
  wait: "process",
  humanApproval: "process",
  startWorkflow: "predefined",
  runClientAction: "predefined",
  callServiceOperation: "io",
  switch: "decision",
  navigate: "terminator",
  feedbackMessage: "process",
  triggerEvent: "process",
  entityAction: "database",
  aggregate: "database",
  sql: "database",
  callExternalService: "io",
  forEach: "preparation",
  comment: "annotation",
  restService: "preparation",
  grpcService: "preparation",
  mcpService: "preparation",
  httpStreamService: "preparation",
  websocketService: "preparation",
  mqttService: "preparation",
  amqpService: "preparation",
};

const STROKES = {
  control: "stroke-sky-600 dark:stroke-sky-400",
  data: "stroke-emerald-600 dark:stroke-emerald-400",
  logic: "stroke-violet-600 dark:stroke-violet-400",
  service: "stroke-amber-600 dark:stroke-amber-400",
  other: "stroke-zinc-500",
} as const;

/** The outline color of a node, matching the tile its icon has in the toolbox. */
export function nodeStroke(type: NodeType, group: "Control" | "Data" | "Logic" | "Service" | "Other"): string {
  if (type === "start") return "stroke-success";
  if (type === "end") return "stroke-foreground";
  if (type === "raiseException") return "stroke-red-600 dark:stroke-red-400";
  return STROKES[group.toLowerCase() as keyof typeof STROKES];
}
