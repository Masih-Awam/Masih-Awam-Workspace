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

export interface BlockDef {
  id: string;
  name: string;
  inputs: Param[];
  locals: Param[];
  events: { id: string; name: string }[];
  handlers: Record<string, string>;
  widgets: WidgetNode[];
}

export interface ScreenDef {
  id: string;
  name: string;
  route: string;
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
  value: string;
}

export interface AssetDef {
  id: string;
  name: string;
  kind: string;
  url: string;
}

export interface Model {
  projectId: string;
  /** The project's images, fonts and files; a widget names one by its id. */
  assets?: AssetDef[];
  structures: StructureDef[];
  variables: VariableDef[];
  actions: ActionDef[];
  blocks: BlockDef[];
  screens: ScreenDef[];
}
