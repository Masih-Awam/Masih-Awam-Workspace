export interface TypeRef {
  dataType: string;
  refStructureId?: string;
  item?: TypeRef;
}

export interface Param extends TypeRef {
  id: string;
  name: string;
}

export interface WidgetNode {
  id: string;
  type: string;
  name: string;
  shadcn?: string;
  classes?: string;
  props: Record<string, string>;
  children: WidgetNode[];
}

export interface FlowNode {
  id: string;
  type: string;
  name: string;
  props: Record<string, string>;
  assignments: { variableId: string; field?: string; value: string }[];
}

export interface FlowEdge {
  from: string;
  port: string;
  to: string;
}

export interface ActionDef {
  id: string;
  name: string;
  ownerId?: string;
  inputs: Param[];
  outputs: Param[];
  locals: Param[];
  nodes: FlowNode[];
  edges: FlowEdge[];
}

export interface BlockEventDef {
  id: string;
  name: string;
  mandatory?: boolean;
  params?: Param[];
}

export interface BlockDef {
  id: string;
  name: string;
  inputs: Param[];
  locals: Param[];
  events: BlockEventDef[];
  handlers: Record<string, string>;
  widgets: WidgetNode[];
}

export interface ScreenDef {
  id: string;
  name: string;
  route: string;
  colorMode?: "light" | "dark";
  inputs: Param[];
  locals: Param[];
  handlers: Record<string, string>;
  widgets: WidgetNode[];
}

export interface StructureDef {
  id: string;
  name: string;
  attributes: Param[];
}

export interface VariableDef extends Param {
  kind?: "client" | "session";
  value: string;
}

export interface ServiceDef {
  id: string;
  projectId: string;
  name: string;
  basePath?: string;
}

export interface AssetDef {
  id: string;
  name: string;
  kind: string;
  url: string;
}

export interface Model {
  projectId: string;
  motionScript?: string;
  iconLibrary?: string;
  iconWeight?: string;
  assets?: AssetDef[];
  structures: StructureDef[];
  variables: VariableDef[];
  services?: ServiceDef[];
  actions: ActionDef[];
  blocks: BlockDef[];
  screens: ScreenDef[];
}
