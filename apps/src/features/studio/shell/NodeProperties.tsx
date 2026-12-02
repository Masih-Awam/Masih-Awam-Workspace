import { ArrowLeftRight, Plus, Settings2, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { InfoTip } from "@/components/info-tip";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { statusesIn, needsLocation, forbidsBody, readValidationErrors, supportsValidationErrors } from "@/domain/http-status";
import { ENTITY_ACTIONS, entityActions } from "@/domain/attributes";
import { CRYPTO_OPERATIONS, PASSWORD_ALGORITHMS } from "@/domain/crypto";
import {
  FILTER_OPS,
  JOIN_TYPES,
  METRIC_FNS,
  compileAggregateSql,
  readAggregateFilters,
  readAggregateJoins,
  readAggregateMetrics,
  readAggregateSorts,
  readSqlParams,
  type AggregateFilterOp,
  type AggregateMetricFn,
  type JoinType,
  type SortDirection,
} from "@/domain/query";
import { SAME_SITE, newCookie, readCookies, type ResponseCookie, type SameSite } from "@/domain/cookies";
import { scopeFor } from "@/domain/expression-catalog";
import { BACKOFFS, describeLater, laterSetting, type LaterKey } from "@/domain/later";
import { INTERVAL_UNITS } from "@/domain/durations";
import { APPROVAL_DEFAULTS, WAIT_DEFAULTS, WORKFLOW_WAIT_UNITS, waitModeOf } from "@/domain/workflows";
import { createId } from "@/domain/ids";
import { operationTarget, servicesFor } from "@/domain/service-imports";
import { LOG_SEVERITIES, readLogAttributes, type LogAttributeExpression } from "@/domain/flow-telemetry";
import {
  addAssignment,
  assignableTargets,
  callsReach,
  canFlip,
  flipNode,
  owningBlock,
  readCases,
  setCases,
  type SwitchCase,
  isServiceNode,
  actionCalls,
  NODE_DEFS,
  patchNode,
  type FieldDef,
  type NodePatch,
} from "@/domain/flow";
import { isFlowElement, type ClientActionElement, type FlowNode, type FlowElement } from "@/domain/model";
import { entitiesFor, entityChoices } from "@/domain/sharing";
import type { Project } from "@/domain/project";
import { SearchableSelect } from "@/components/searchable-select";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { DataSelect } from "../expression/DataSelect";
import { ExpressionField } from "../expression/ExpressionField";

interface Props {
  project: Project;
  action: FlowElement;
  node: FlowNode;
}

const MESSAGE_TYPES = [
  { id: "info", name: "Information" },
  { id: "success", name: "Success" },
  { id: "warning", name: "Warning" },
  { id: "error", name: "Error" },
] as const;

function PickOne({
  label,
  value,
  options,
  placeholder,
  onChange,
}: {
  label: string;
  value: string;
  options: readonly { id: string; name: string }[];
  placeholder: string;
  onChange: (id: string) => void;
}) {
  return (
    <SearchableSelect
      label={label}
      value={value || undefined}
      placeholder={placeholder}
      options={options.map((option) => ({ value: option.id, label: option.name }))}
      onChange={onChange}
    />
  );
}

/** The actions a Table Action node may use: those of the table it points at. */
function tableActions(project: Project, projects: readonly Project[], tableId: string | undefined): readonly string[] {
  const table = entitiesFor(project, projects).find((entity) => entity.id === tableId);
  return table ? entityActions(table) : ENTITY_ACTIONS;
}

export function NodeProperties({ project, action, node }: Props) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const setConfiguring = useStudioStore((state) => state.setConfiguringService);
  const patch = (change: NodePatch) =>
    updateElement<FlowElement>(project.id, action.id, (current) =>
      patchNode(current, node.id, change),
    );
  // Only what the nodes before this one made, since the flow runs from top to bottom.
  const scope = scopeFor(project, action, node.id, projects);
  const ofKind = (kind: string) =>
    project.elements.filter((element) => element.kind === kind);

  const renderField = (field: FieldDef) => {
    const value = node.props[field.key] ?? "";
    const set = (next: string) => patch({ props: { [field.key]: next } });
    switch (field.kind) {
      case "httpStatus": {
        const options = node.type === "raiseException" ? statusesIn(400, 499)
          : node.type === "httpInformational" ? statusesIn(100, 199) : statusesIn(200, 399);
        const selected = node.type === "raiseException" ? value || "400" : value;
        return <PickOne label={field.label} value={selected} options={options} placeholder="Select status" onChange={set} />;
      }
      case "logSeverity":
        return <PickOne label={field.label} value={value || "INFO"} options={LOG_SEVERITIES.map((severity) => ({ id: severity, name: severity }))} placeholder="INFO" onChange={set} />;
      case "expression":
        return <ExpressionField label={field.label} value={value} scope={scope} onChange={set} />;
      case "toggle":
        return (
          <label className="flex items-center gap-2 pt-1 text-xs">
            <Checkbox
              checked={value === "true"}
              onCheckedChange={(checked) => {
                if (field.key === "useTimeout" && checked !== true && node.props.testOutcome === "timeout") {
                  patch({ props: { useTimeout: "false", testOutcome: "approved" } });
                } else {
                  set(checked === true ? "true" : "false");
                }
              }}
            />
            {field.key === "useTimeout" ? "Timeout if no response" : "Keep going, and check Status"}
          </label>
        );
      case "dataText":
        return <DataSelect label={field.label} value={value} scope={scope} groups={["Node Results"]} type="text" placeholder="Select the JSON" onChange={set} />;
      case "dataList":
        return <DataSelect label={field.label} value={value} scope={scope} type="list" placeholder="Select a list" onChange={set} />;
      case "text":
        return (
          <Textarea
            aria-label={field.label}
            className="min-h-16 text-xs"
            value={value}
            onChange={(e) => set(e.target.value)}
          />
        );
      case "checkbox": {
        const checked = field.key === "readOnly" ? value !== "false" : value === "true";
        return (
          <label className="flex items-center gap-2 pt-1 text-xs">
            <Checkbox checked={checked} onCheckedChange={(next) => set(next === true ? "true" : "false")} />
            {field.label}
          </label>
        );
      }
      case "sqlCode":
        return (
          <div className="grid gap-1">
            <Textarea
              aria-label={field.label}
              className="min-h-28 font-mono text-xs"
              placeholder={'SELECT u."Id", u."Email"\nFROM "auth"."User" AS u\nWHERE u."Email" ILIKE @email'}
              value={value}
              onChange={(e) => set(e.target.value)}
            />
            <span className="text-[11px] text-muted-foreground">Use @paramName placeholders bound in Parameters below.</span>
          </div>
        );
      case "sqlParams": {
        const paramsList = readSqlParams(node.props);
        const saveParams = (next: typeof paramsList) => set(JSON.stringify(next));
        return (
          <div className="grid gap-2">
            {paramsList.map((entry, idx) => (
              <div key={entry.id} className="space-y-1.5 rounded border p-2">
                <div className="flex items-center gap-1">
                  <Input
                    aria-label={`Parameter name ${idx + 1}`}
                    className="h-7 font-mono text-xs"
                    placeholder="email"
                    value={entry.name}
                    onChange={(e) => saveParams(paramsList.map((p, i) => (i === idx ? { ...p, name: e.target.value } : p)))}
                  />
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`Remove parameter ${idx + 1}`}
                    onClick={() => saveParams(paramsList.filter((_, i) => i !== idx))}
                  >
                    <Trash2 className="size-3.5" />
                  </Button>
                </div>
                <ExpressionField
                  label={`Parameter @${entry.name || idx + 1} value`}
                  value={entry.valueExpr}
                  scope={scope}
                  onChange={(valueExpr) => saveParams(paramsList.map((p, i) => (i === idx ? { ...p, valueExpr } : p)))}
                />
              </div>
            ))}
            <Button
              variant="outline"
              size="sm"
              onClick={() => saveParams([...paramsList, { id: createId(), name: "", valueExpr: "" }])}
            >
              <Plus className="size-3.5" /> Add parameter
            </Button>
          </div>
        );
      }
      case "aggregateJoins": {
        const joins = readAggregateJoins(node.props);
        const saveJoins = (next: typeof joins) => set(JSON.stringify(next));
        const tables = entityChoices(project, projects);
        return (
          <div className="grid gap-2">
            {joins.map((j, idx) => (
              <div key={j.id} className="space-y-1.5 rounded border p-2">
                <div className="flex items-center gap-1">
                  <Select
                    value={j.joinType}
                    onValueChange={(v) => saveJoins(joins.map((item, i) => (i === idx ? { ...item, joinType: v as JoinType } : item)))}
                  >
                    <SelectTrigger size="sm" className="h-7 w-24 text-xs" aria-label={`Join ${idx + 1} type`}>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {JOIN_TYPES.map((t) => <SelectItem key={t} value={t}>{t}</SelectItem>)}
                    </SelectContent>
                  </Select>
                  <Input
                    aria-label={`Join ${idx + 1} alias`}
                    className="h-7 flex-1 font-mono text-xs"
                    placeholder="Alias (e.g. r)"
                    value={j.alias}
                    onChange={(e) => saveJoins(joins.map((item, i) => (i === idx ? { ...item, alias: e.target.value } : item)))}
                  />
                  <Button variant="ghost" size="icon-sm" aria-label={`Remove join ${idx + 1}`} onClick={() => saveJoins(joins.filter((_, i) => i !== idx))}>
                    <Trash2 className="size-3.5" />
                  </Button>
                </div>
                <SearchableSelect
                  label={`Join ${idx + 1} table`}
                  value={j.entityId || undefined}
                  placeholder="Select joined table"
                  options={tables.map((t) => ({ value: t.id, label: t.name }))}
                  onChange={(entityId) => saveJoins(joins.map((item, i) => (i === idx ? { ...item, entityId } : item)))}
                />
                <div className="grid grid-cols-2 gap-1.5">
                  <Input
                    aria-label={`Join ${idx + 1} left column`}
                    className="h-7 font-mono text-xs"
                    placeholder="Left col (e.g. RoleId)"
                    value={j.onLeft}
                    onChange={(e) => saveJoins(joins.map((item, i) => (i === idx ? { ...item, onLeft: e.target.value } : item)))}
                  />
                  <Input
                    aria-label={`Join ${idx + 1} right column`}
                    className="h-7 font-mono text-xs"
                    placeholder="Right col (e.g. Id)"
                    value={j.onRight}
                    onChange={(e) => saveJoins(joins.map((item, i) => (i === idx ? { ...item, onRight: e.target.value } : item)))}
                  />
                </div>
              </div>
            ))}
            <Button
              variant="outline"
              size="sm"
              onClick={() => saveJoins([...joins, { id: createId(), entityId: "", alias: "", joinType: "INNER", onLeft: "", onRight: "Id" }])}
            >
              <Plus className="size-3.5" /> Add join
            </Button>
          </div>
        );
      }
      case "aggregateFilters": {
        const filters = readAggregateFilters(node.props);
        const saveFilters = (next: typeof filters) => set(JSON.stringify(next));
        return (
          <div className="grid gap-2">
            {filters.map((f, idx) => (
              <div key={f.id} className="space-y-1.5 rounded border p-2">
                <div className="flex items-center gap-1">
                  <Input
                    aria-label={`Filter ${idx + 1} column`}
                    className="h-7 flex-1 font-mono text-xs"
                    placeholder="Column or Alias.Col"
                    value={f.column}
                    onChange={(e) => saveFilters(filters.map((item, i) => (i === idx ? { ...item, column: e.target.value } : item)))}
                  />
                  <Select
                    value={f.op}
                    onValueChange={(v) => saveFilters(filters.map((item, i) => (i === idx ? { ...item, op: v as AggregateFilterOp } : item)))}
                  >
                    <SelectTrigger size="sm" className="h-7 w-24 font-mono text-xs" aria-label={`Filter ${idx + 1} operator`}>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {FILTER_OPS.map((op) => <SelectItem key={op} value={op}>{op}</SelectItem>)}
                    </SelectContent>
                  </Select>
                  <Button variant="ghost" size="icon-sm" aria-label={`Remove filter ${idx + 1}`} onClick={() => saveFilters(filters.filter((_, i) => i !== idx))}>
                    <Trash2 className="size-3.5" />
                  </Button>
                </div>
                {f.op !== "IS NULL" && f.op !== "IS NOT NULL" && (
                  <ExpressionField
                    label={`Filter ${idx + 1} value`}
                    value={f.valueExpr}
                    scope={scope}
                    onChange={(valueExpr) => saveFilters(filters.map((item, i) => (i === idx ? { ...item, valueExpr } : item)))}
                  />
                )}
              </div>
            ))}
            <Button
              variant="outline"
              size="sm"
              onClick={() => saveFilters([...filters, { id: createId(), column: "", op: "=", valueExpr: "" }])}
            >
              <Plus className="size-3.5" /> Add filter
            </Button>
          </div>
        );
      }
      case "aggregateMetrics": {
        const metrics = readAggregateMetrics(node.props);
        const saveMetrics = (next: typeof metrics) => set(JSON.stringify(next));
        return (
          <div className="grid gap-2">
            {metrics.map((m, idx) => (
              <div key={m.id} className="space-y-1.5 rounded border p-2">
                <div className="flex items-center gap-1">
                  <Select
                    value={m.fn}
                    onValueChange={(v) => saveMetrics(metrics.map((item, i) => (i === idx ? { ...item, fn: v as AggregateMetricFn } : item)))}
                  >
                    <SelectTrigger size="sm" className="h-7 w-24 font-mono text-xs" aria-label={`Metric ${idx + 1} function`}>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {METRIC_FNS.map((fn) => <SelectItem key={fn} value={fn}>{fn}</SelectItem>)}
                    </SelectContent>
                  </Select>
                  <Input
                    aria-label={`Metric ${idx + 1} column`}
                    className="h-7 flex-1 font-mono text-xs"
                    placeholder="Column or *"
                    value={m.column}
                    onChange={(e) => saveMetrics(metrics.map((item, i) => (i === idx ? { ...item, column: e.target.value } : item)))}
                  />
                  <Button variant="ghost" size="icon-sm" aria-label={`Remove metric ${idx + 1}`} onClick={() => saveMetrics(metrics.filter((_, i) => i !== idx))}>
                    <Trash2 className="size-3.5" />
                  </Button>
                </div>
                <Input
                  aria-label={`Metric ${idx + 1} alias`}
                  className="h-7 font-mono text-xs"
                  placeholder="Output alias (e.g. TotalCount)"
                  value={m.alias}
                  onChange={(e) => saveMetrics(metrics.map((item, i) => (i === idx ? { ...item, alias: e.target.value } : item)))}
                />
              </div>
            ))}
            <Button
              variant="outline"
              size="sm"
              onClick={() => saveMetrics([...metrics, { id: createId(), fn: "COUNT", column: "*", alias: "TotalCount" }])}
            >
              <Plus className="size-3.5" /> Add aggregation
            </Button>
          </div>
        );
      }
      case "aggregateSorts": {
        const sorts = readAggregateSorts(node.props);
        const saveSorts = (next: typeof sorts) => set(JSON.stringify(next));
        return (
          <div className="grid gap-2">
            {sorts.map((s, idx) => (
              <div key={s.id} className="flex items-center gap-1">
                <Input
                  aria-label={`Sort ${idx + 1} column`}
                  className="h-7 flex-1 font-mono text-xs"
                  placeholder="Column or Alias.Col"
                  value={s.column}
                  onChange={(e) => saveSorts(sorts.map((item, i) => (i === idx ? { ...item, column: e.target.value } : item)))}
                />
                <Select
                  value={s.direction}
                  onValueChange={(v) => saveSorts(sorts.map((item, i) => (i === idx ? { ...item, direction: v as SortDirection } : item)))}
                >
                  <SelectTrigger size="sm" className="h-7 w-20 font-mono text-xs" aria-label={`Sort ${idx + 1} direction`}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="ASC">ASC</SelectItem>
                    <SelectItem value="DESC">DESC</SelectItem>
                  </SelectContent>
                </Select>
                <Button variant="ghost" size="icon-sm" aria-label={`Remove sort ${idx + 1}`} onClick={() => saveSorts(sorts.filter((_, i) => i !== idx))}>
                  <Trash2 className="size-3.5" />
                </Button>
              </div>
            ))}
            <Button
              variant="outline"
              size="sm"
              onClick={() => saveSorts([...sorts, { id: createId(), column: "", direction: "ASC" }])}
            >
              <Plus className="size-3.5" /> Add sort
            </Button>
          </div>
        );
      }
      case "externalService":
        return (
          <PickOne
            label={field.label}
            value={value}
            // A service never calls itself.
            options={ofKind("externalService").filter((service) => service.id !== action.id)}
            placeholder="Select service"
            // Another service has other operations, so the chosen one no longer applies.
            onChange={(id) => patch({ props: { serviceId: id, operationId: "" } })}
          />
        );
      case "externalOperation": {
        const service = project.elements.find((element) => element.id === node.props.serviceId);
        return (
          <PickOne
            label={field.label}
            value={value}
            options={service?.kind === "externalService" ? service.operations : []}
            placeholder={service ? "Select operation" : "Pick a service first"}
            onChange={set}
          />
        );
      }
      case "calleeInputs":
      case "calleeOutputs": {
        // The thing this node runs: the service it calls, or the action/workflow it runs.
        const callee = project.elements.find((element) => element.id === (node.props.serviceId || node.props.actionId || node.props.workflowId));
        // A service operation runs a Server Action of the backend, and that action's inputs and outputs are what it takes and gives.
        const found = node.type === "callServiceOperation"
          ? operationTarget(project, projects, node.props.serviceId, node.props.operationId)?.action
          : isFlowElement(callee) ? callee : undefined;
        const parameters = found ? (field.kind === "calleeInputs" ? found.inputs : found.outputs) : [];
        if (parameters.length === 0) {
          const what = found?.kind === "externalService" ? "service" : found?.kind === "workflow" ? "workflow" : "action";
          const none = field.kind === "calleeInputs" ? `This ${what} takes no inputs.` : `This ${what} gives back no outputs.`;
          const first = node.type === "callExternalService" ? "a service" : node.type === "callServiceOperation" ? "an operation" : node.type === "startWorkflow" ? "a workflow" : "an action";
          return <p className="pt-1 text-xs text-muted-foreground">{found ? none : `Pick ${first} first.`}</p>;
        }
        return (
          <div className="grid gap-2">
            {parameters.map((parameter) => (
              <div key={parameter.id} className="grid gap-1">
                <span className="text-xs text-muted-foreground">{parameter.name}</span>
                {field.kind === "calleeInputs" ? (
                  <DataSelect
                    label={`${parameter.name} input`}
                    value={node.props[`in:${parameter.id}`] ?? ""}
                    scope={scope}
                    groups={action.kind === "clientAction" ? scope.map((group) => group.title).filter((title) => title !== "Node Results") : ["Input Parameters", "Output Parameters", "Local Variables", "Server Variables"]}
                    placeholder="Select data"
                    onChange={(next) => patch({ props: { [`in:${parameter.id}`]: next } })}
                  />
                ) : (
                  <PickOne
                    label={`${parameter.name} output`}
                    value={node.props[`out:${parameter.id}`] ?? ""}
                    // A result is written to an output or a local variable of this action, never to an input.
                    options={[...action.outputs, ...action.locals]}
                    placeholder="Put it in…"
                    onChange={(id) => patch({ props: { [`out:${parameter.id}`]: id } })}
                  />
                )}
              </div>
            ))}
          </div>
        );
      }
      case "clientAction":
        return (
          <PickOne
            label={field.label}
            value={value}
            // An action that already runs this one is left out: choosing it would make a loop. So is another screen's own action.
            options={project.elements.filter((element): element is ClientActionElement => element.kind === "clientAction").filter((a) => a.id !== action.id && !callsReach(actionCalls(project.elements), a.id, action.id) && (!a.ownerId || a.ownerId === (action.kind === "clientAction" ? action.ownerId : undefined)))}
            placeholder="Select action"
            onChange={set}
          />
        );
      case "screen":
        return <PickOne label={field.label} value={value} options={ofKind("screen")} placeholder="Select screen" onChange={set} />;
      case "cryptoOperation":
        return (
          <PickOne
            label={field.label}
            value={value}
            options={CRYPTO_OPERATIONS.map((op) => ({ id: op, name: op }))}
            placeholder="Select operation"
            onChange={set}
          />
        );
      case "cryptoAlgorithm":
        return (
          <PickOne
            label={field.label}
            value={value || "argon2id"}
            options={PASSWORD_ALGORITHMS.map((alg) => ({ id: alg, name: alg === "argon2id" ? "Argon2id (OWASP)" : "Bcrypt (cost 12)" }))}
            placeholder="Argon2id (OWASP)"
            onChange={set}
          />
        );
      case "environment":
        return (
          <PickOne
            label={field.label}
            value={value}
            options={ofKind("siteProperty")}
            placeholder="Select Environment variable"
            onChange={set}
          />
        );
      case "blockEvent": {
        const block = owningBlock(action, project.elements);
        return <PickOne label={field.label} value={value} options={block?.events ?? []} placeholder={block ? "Select event" : "Only in an action of a block"} onChange={set} />;
      }
      case "eventArgs": {
        const event = owningBlock(action, project.elements)?.events.find((entry) => entry.id === node.props.eventId);
        if (!event || event.params.length === 0) return <p className="pt-1 text-xs text-muted-foreground">{event ? "This event carries nothing." : "Pick an event first."}</p>;
        return (
          <div className="grid gap-2">
            {event.params.map((param) => (
              <div key={param.id} className="grid gap-1">
                <span className="text-xs text-muted-foreground">{param.name}</span>
                <ExpressionField label={`${param.name} argument`} value={node.props[`arg:${param.id}`] ?? ""} scope={scope} onChange={(next) => patch({ props: { [`arg:${param.id}`]: next } })} />
              </div>
            ))}
          </div>
        );
      }
      case "messageType":
        return <PickOne label={field.label} value={value || "info"} options={MESSAGE_TYPES} placeholder="Information" onChange={set} />;
      case "cases": {
        const cases = readCases(node.props);
        const change = (next: SwitchCase[]) => updateElement<FlowElement>(project.id, action.id, (current) => setCases(current, node.id, next));
        return (
          <div className="grid gap-2">
            {cases.map((entry, index) => (
              <div key={entry.id} className="flex items-start gap-1">
                <div className="min-w-0 flex-1">
                  <ExpressionField label={`Case ${index + 1} condition`} value={entry.condition} scope={scope} onChange={(condition) => change(cases.map((other) => (other.id === entry.id ? { ...other, condition } : other)))} />
                </div>
                <Button variant="ghost" size="icon-sm" aria-label={`Remove case ${index + 1}`} onClick={() => change(cases.filter((other) => other.id !== entry.id))}>
                  <Trash2 className="size-4" />
                </Button>
              </div>
            ))}
            <p className="text-xs text-muted-foreground">The first case that holds is taken. If none does, Otherwise.</p>
            <Button variant="outline" size="sm" onClick={() => change([...cases, { id: createId(), condition: "" }])}>
              <Plus className="size-4" /> Add case
            </Button>
          </div>
        );
      }
      case "backendService":
        return (
          <PickOne
            label={field.label}
            value={value}
            options={servicesFor(project, projects).map(({ service, source, own }) => ({ id: service.id, name: own ? service.name : `${service.name} (${source.name})` }))}
            placeholder={servicesFor(project, projects).length === 0 ? "Import a service first" : "Select service"}
            // Another service has other operations, so the chosen one no longer applies.
            onChange={(id) => patch({ props: { serviceId: id, operationId: "" } })}
          />
        );
      case "backendOperation": {
        const service = servicesFor(project, projects).find((entry) => entry.service.id === node.props.serviceId)?.service;
        return <PickOne label={field.label} value={value} options={service?.operations ?? []} placeholder={service ? "Select operation" : "Pick a service first"} onChange={set} />;
      }
      case "laterAction":
        // Any Server Action, this one too: a poll schedules itself again.
        return <PickOne label={field.label} value={value} options={ofKind("serverAction")} placeholder="Select action" onChange={set} />;
      case "duration": {
        const key = field.key as LaterKey;
        const unitKey = `${field.key}Unit` as LaterKey;
        return (
          <div className="flex items-center gap-2">
            <Input aria-label={field.label} type="number" min={1} className="h-7 w-20 text-xs" value={laterSetting(node.props, key)} onChange={(event) => set(event.target.value)} />
            <Select value={laterSetting(node.props, unitKey)} onValueChange={(unit) => patch({ props: { [unitKey]: unit } })}>
              <SelectTrigger size="sm" className="w-28" aria-label={`${field.label} unit`}><SelectValue /></SelectTrigger>
              <SelectContent>{INTERVAL_UNITS.map((unit) => <SelectItem key={unit.id} value={unit.id}>{unit.label}</SelectItem>)}</SelectContent>
            </Select>
          </div>
        );
      }
      case "count":
        return <Input aria-label={field.label} type="number" min={1} className="h-7 w-20 text-xs" value={laterSetting(node.props, field.key as LaterKey)} onChange={(event) => set(event.target.value)} />;
      case "backoff":
        return (
          <div className="flex items-center gap-1">
            <div className="min-w-0 flex-1">
              <PickOne label={field.label} value={laterSetting(node.props, "backoff")} options={BACKOFFS.map((id) => ({ id, name: id === "fixed" ? "Fixed" : "Exponential" }))} placeholder="Exponential" onChange={set} />
            </div>
            <InfoTip label="About the waits">
              {describeLater(node.props) || "Fix the settings to see the waits."} In the action it runs, Attempt is which run this is. When the attempts run out, the flow takes Out of attempts.
            </InfoTip>
          </div>
        );
      case "role":
        return <PickOne label={field.label} value={value} options={ofKind("role")} placeholder="Select role" onChange={set} />;
      case "repositoryAction":
        return (
          <PickOne
            label={field.label}
            value={value}
            options={ofKind("repositoryAction")}
            placeholder="Select repository action"
            onChange={set}
          />
        );
      case "serverAction":
        return (
          <PickOne
            label={field.label}
            value={value}
            // An action that already runs this one is left out: choosing it would make a loop.
            options={ofKind("serverAction").filter((a) => a.id !== action.id && !callsReach(actionCalls(project.elements), a.id, action.id))}
            placeholder="Select action"
            onChange={set}
          />
        );
      case "workflow":
        return (
          <PickOne
            label={field.label}
            value={value}
            options={ofKind("workflow").filter((w) => w.id !== action.id && !callsReach(actionCalls(project.elements), w.id, action.id))}
            placeholder="Select workflow"
            onChange={set}
          />
        );
      case "waitMode":
        return (
          <PickOne
            label={field.label}
            value={waitModeOf(node.props)}
            options={[
              { id: "duration", name: "Duration" },
              { id: "event", name: "Event" },
            ]}
            placeholder="Duration"
            onChange={set}
          />
        );
      case "waitDuration": {
        const defaults = node.type === "humanApproval" ? APPROVAL_DEFAULTS : WAIT_DEFAULTS;
        const amount = node.props[field.key] ?? (field.key === "timeout" ? defaults.timeout : WAIT_DEFAULTS.wait);
        const unitKey = `${field.key}Unit`;
        const unit = node.props[unitKey] ?? (field.key === "timeout" ? defaults.timeoutUnit : WAIT_DEFAULTS.waitUnit);
        return (
          <div className="flex items-center gap-2">
            <Input aria-label={field.label} type="number" min={1} className="h-7 w-20 text-xs" value={amount} onChange={(event) => set(event.target.value)} />
            <Select value={unit} onValueChange={(nextUnit) => patch({ props: { [unitKey]: nextUnit } })}>
              <SelectTrigger size="sm" className="w-28" aria-label={`${field.label} unit`}><SelectValue /></SelectTrigger>
              <SelectContent>{WORKFLOW_WAIT_UNITS.map((entry) => <SelectItem key={entry.id} value={entry.id}>{entry.label}</SelectItem>)}</SelectContent>
            </Select>
          </div>
        );
      }
      case "waitEventOutcome":
        return (
          <PickOne
            label={field.label}
            value={node.props.testOutcome === "timeout" ? "timeout" : "received"}
            options={[
              { id: "received", name: "Received" },
              { id: "timeout", name: "Timeout" },
            ]}
            placeholder="Received"
            onChange={set}
          />
        );
      case "approvalOutcome": {
        const options = [
          { id: "approved", name: "Approved" },
          { id: "rejected", name: "Rejected" },
          ...(node.props.useTimeout === "true" ? [{ id: "timeout", name: "Timeout" }] : []),
        ];
        const currentOutcome =
          node.props.useTimeout === "true" && node.props.testOutcome === "timeout"
            ? "timeout"
            : node.props.testOutcome === "rejected"
              ? "rejected"
              : "approved";
        return (
          <PickOne
            label={field.label}
            value={currentOutcome}
            options={options}
            placeholder="Approved"
            onChange={set}
          />
        );
      }
      case "entity":
        return (
          <PickOne
            label={field.label}
            value={value}
            options={entityChoices(project, projects)}
            placeholder="Select table"
            onChange={set}
          />
        );
      case "entityAction":
        return (
          <PickOne
            label={field.label}
            value={value}
            options={tableActions(project, projects, node.props.entityId).map((name) => ({ id: name, name }))}
            placeholder="Select action"
            onChange={set}
          />
        );
      case "readVariable":
      case "writeVariable":
        return (
          <PickOne
            label={field.label}
            value={value}
            // A result is written to an output or a local variable; an input is only read.
            options={[...(field.kind === "readVariable" ? action.inputs : []), ...action.outputs, ...action.locals]}
            placeholder="Select variable"
            onChange={set}
          />
        );
      case "assignments":
        return (
          <div className="grid gap-2">
            {node.assignments.map((assignment) => (
              <div key={assignment.id} className="grid gap-1 rounded border p-2">
                <div className="flex gap-1">
                  <PickOne
                    label="Variable"
                    value={assignment.variableId}
                    options={assignableTargets(action, project.elements)}
                    placeholder="Variable"
                    onChange={(id) =>
                      patch({
                        assignments: node.assignments.map((a) =>
                          a.id === assignment.id ? { ...a, variableId: id } : a,
                        ),
                      })
                    }
                  />
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    className="size-8 shrink-0"
                    aria-label="Remove assignment"
                    onClick={() =>
                      patch({ assignments: node.assignments.filter((a) => a.id !== assignment.id) })
                    }
                  >
                    <Trash2 className="size-4" />
                  </Button>
                </div>
                <Input
                  aria-label="Field"
                  className="h-7 text-xs"
                  placeholder="Field, such as data.year (optional)"
                  value={assignment.field ?? ""}
                  onChange={(e) =>
                    patch({ assignments: node.assignments.map((a) => (a.id === assignment.id ? { ...a, field: e.target.value } : a)) })
                  }
                />
                <ExpressionField
                  label="Value"
                  value={assignment.value}
                  scope={scope}
                  onChange={(next) =>
                    patch({
                      assignments: node.assignments.map((a) =>
                        a.id === assignment.id ? { ...a, value: next } : a,
                      ),
                    })
                  }
                />
              </div>
            ))}
            <Button
              variant="outline"
              size="sm"
              onClick={() => patch({ assignments: addAssignment(node) })}
            >
              <Plus className="size-4" /> Add assignment
            </Button>
          </div>
        );
    }
  };

  const exceptionStatus = Number(node.props.status || 400);
  const validationErrors = readValidationErrors(node.props.validationErrors) ?? [];
  const setValidationErrors = (errors: typeof validationErrors) => patch({ props: { validationErrors: JSON.stringify(errors) } });
  const logAttributes = readLogAttributes(node.props.attributes) ?? [];
  const setLogAttributes = (attributes: LogAttributeExpression[]) => patch({ props: { attributes: JSON.stringify(attributes) } });
  const patchLogAttribute = (index: number, change: Partial<LogAttributeExpression>) =>
    setLogAttributes(logAttributes.map((entry, i) => i === index ? { ...entry, ...change } : entry));
  const cookies = readCookies(node.props.cookies) ?? [];
  const setCookies = (next: ResponseCookie[]) => patch({ props: { cookies: JSON.stringify(next) } });
  const patchCookie = (index: number, change: Partial<ResponseCookie>) => setCookies(cookies.map((entry, i) => (i === index ? { ...entry, ...change } : entry)));
  const def = NODE_DEFS[node.type];
  const fields = def.fields.filter((field) => {
    if (field.layers && !field.layers.includes(action.kind)) return false;
    if (node.type === "raiseException" && field.key === "challenge") return exceptionStatus === 401;
    // A fixed wait has no longest wait: it never grows.
    if (node.type === "runLater" && field.key === "maxWait") return laterSetting(node.props, "backoff") === "exponential";
    if (node.type === "wait") {
      const mode = waitModeOf(node.props);
      if (field.key === "wait") return mode === "duration";
      if (field.key === "eventName" || field.key === "timeout" || field.key === "testOutcome") return mode === "event";
    }
    if (node.type === "humanApproval" && field.key === "timeout") {
      return node.props.useTimeout === "true";
    }
    if (node.type === "httpResponse" && field.key === "location") return needsLocation(Number(node.props.status));
    if (node.type === "httpResponse" && field.key === "body") return !forbidsBody(Number(node.props.status));
    if (node.type === "crypto") {
      const op = node.props.operation ?? "";
      if (field.key === "algorithm") return op === "HashPassword";
      if (field.key === "input") return op !== "" && op !== "GenerateToken";
      if (field.key === "hash") return op === "VerifyPassword";
      if (field.key === "secretEnvId") return op === "SignJWT" || op === "VerifyJWT";
      if (field.key === "expiresIn") return op === "SignJWT";
      return true;
    }
    if (node.type !== "entityAction" || (field.key !== "filter" && field.key !== "values")) return true;
    const selected = node.props.action ?? "";
    if (field.key === "filter") return ["List", "Get", "GetForUpdate", "Update", "Delete", "Restore", "DeletePermanently"].includes(selected);
    return ["Create", "CreateOrUpdate", "Update"].includes(selected);
  });
  return (
    <>
      <div className="grid grid-cols-[6rem_minmax(0,1fr)] items-center gap-2 border-b px-3 py-1.5 text-sm">
        <span className="text-muted-foreground">Name</span>
        <Input
          aria-label="Node name"
          className="h-7"
          value={node.name}
          onChange={(e) => patch({ name: e.target.value })}
        />
      </div>
      <div className="grid grid-cols-[6rem_minmax(0,1fr)] items-center gap-2 border-b px-3 py-1.5 text-sm">
        <span className="text-muted-foreground">Type</span>
        <span>{def.label}</span>
      </div>
      {canFlip(node) && (
        <div className="grid grid-cols-[6rem_minmax(0,1fr)] items-center gap-2 border-b px-3 py-1.5 text-sm">
          <span className="text-muted-foreground">Sides</span>
          <Button
            variant="outline"
            size="sm"
            className="justify-self-start"
            onClick={() => updateElement<FlowElement>(project.id, action.id, (current) => flipNode(current, node.id))}
          >
            <ArrowLeftRight className="size-4" /> Swap sides
          </Button>
        </div>
      )}
      {isServiceNode(node) && (
        <div className="grid grid-cols-[6rem_minmax(0,1fr)] items-center gap-2 border-b px-3 py-1.5 text-sm">
          <span className="text-muted-foreground">Settings</span>
          <Button variant="outline" size="sm" className="justify-self-start" onClick={() => setConfiguring(true)}>
            <Settings2 className="size-4" /> Open settings
          </Button>
        </div>
      )}
      {fields.map((field) => (
        <div
          key={field.key}
          className="grid grid-cols-[6rem_minmax(0,1fr)] items-start gap-2 border-b px-3 py-1.5 text-sm"
        >
          <span className="pt-1 text-muted-foreground">{field.label}</span>
          {renderField(field)}
        </div>
      ))}
      {node.type === "httpResponse" && (
        <div className="space-y-2 border-b px-3 py-3">
          <div className="flex items-center gap-1 text-sm font-medium">
            Cookies
            <InfoTip label="About cookies">Sent to the caller as Set-Cookie. A new cookie is HttpOnly, Secure and SameSite=Lax, which keeps it from scripts, from plain HTTP and from other sites. The reverse proxy ends TLS, so Secure still applies.</InfoTip>
          </div>
          {cookies.map((entry, index) => (
            <div key={index} className="space-y-2 rounded border p-2">
              <div className="flex gap-1">
                <Input aria-label={`Cookie name ${index + 1}`} className="h-7" placeholder="session" value={entry.name} onChange={(event) => patchCookie(index, { name: event.target.value })} />
                <Button variant="ghost" size="icon-sm" aria-label={`Remove cookie ${index + 1}`} onClick={() => setCookies(cookies.filter((_, i) => i !== index))}><Trash2 className="size-4" /></Button>
              </div>
              <ExpressionField label={`Cookie value ${index + 1}`} value={entry.value} scope={scope} onChange={(value) => patchCookie(index, { value })} />
              <div className="grid grid-cols-2 gap-2">
                <div className="grid gap-1">
                  <Label className="text-xs text-muted-foreground">SameSite</Label>
                  <Select value={entry.sameSite} onValueChange={(value) => patchCookie(index, { sameSite: value as SameSite })}>
                    <SelectTrigger size="sm" className="w-full" aria-label={`Cookie ${index + 1} SameSite`}><SelectValue /></SelectTrigger>
                    <SelectContent>{SAME_SITE.map((option) => <SelectItem key={option} value={option}>{option}</SelectItem>)}</SelectContent>
                  </Select>
                </div>
                <div className="grid gap-1">
                  <Label className="text-xs text-muted-foreground">Lasts (seconds)</Label>
                  <Input aria-label={`Cookie ${index + 1} lifetime`} className="h-8" placeholder="Until the browser closes" inputMode="numeric" value={entry.maxAge} onChange={(event) => patchCookie(index, { maxAge: event.target.value })} />
                </div>
                <div className="grid gap-1">
                  <Label className="text-xs text-muted-foreground">Path</Label>
                  <Input aria-label={`Cookie ${index + 1} path`} className="h-8" value={entry.path} onChange={(event) => patchCookie(index, { path: event.target.value })} />
                </div>
                <div className="grid gap-1">
                  <Label className="text-xs text-muted-foreground">Domain</Label>
                  <Input aria-label={`Cookie ${index + 1} domain`} className="h-8" placeholder="This host only" value={entry.domain} onChange={(event) => patchCookie(index, { domain: event.target.value })} />
                </div>
              </div>
              <div className="flex gap-4 text-xs">
                <label className="flex items-center gap-2"><Checkbox checked={entry.httpOnly} onCheckedChange={(checked) => patchCookie(index, { httpOnly: checked === true })} /> HttpOnly</label>
                <label className="flex items-center gap-2"><Checkbox checked={entry.secure} onCheckedChange={(checked) => patchCookie(index, { secure: checked === true })} /> Secure</label>
              </div>
            </div>
          ))}
          <Button variant="outline" size="sm" onClick={() => setCookies([...cookies, newCookie()])}><Plus className="size-4" /> Add cookie</Button>
        </div>
      )}
      {node.type === "log" && (
        <div className="space-y-2 border-b px-3 py-3">
          <div className="text-sm font-medium">Attributes</div>
          {logAttributes.map((entry, index) => (
            <div key={index} className="space-y-2 rounded border p-2">
              <div className="flex gap-1">
                <Input aria-label={`Attribute name ${index + 1}`} placeholder="invoice.id" value={entry.key} onChange={(event) => patchLogAttribute(index, { key: event.target.value })} />
                <Button variant="ghost" size="icon-sm" aria-label={`Remove attribute ${index + 1}`} onClick={() => setLogAttributes(logAttributes.filter((_, i) => i !== index))}><Trash2 className="size-4" /></Button>
              </div>
              <ExpressionField label={`Attribute value ${index + 1}`} value={entry.expression} scope={scope} onChange={(expression) => patchLogAttribute(index, { expression })} />
            </div>
          ))}
          <Button variant="outline" size="sm" onClick={() => setLogAttributes([...logAttributes, { key: "", expression: "" }])}><Plus className="size-4" /> Add attribute</Button>
        </div>
      )}
      {node.type === "aggregate" && (() => {
        const tables = entitiesFor(project, projects);
        const primary = tables.find((e) => e.id === node.props.entityId);
        if (!primary) return null;
        const map = new Map(tables.map((e) => [e.id, { entity: e, schema: e.schema ?? "" }]));
        const preview = compileAggregateSql({
          entity: primary,
          primarySchema: primary.schema ?? "",
          entityMap: map,
          props: node.props,
          engine: project.database?.engine ?? "postgres",
        });
        return (
          <div className="space-y-1.5 border-b px-3 py-3">
            <div className="text-xs font-medium text-muted-foreground">Generated SQL preview</div>
            <pre className="overflow-x-auto rounded border bg-muted/40 p-2 font-mono text-[11px] leading-relaxed whitespace-pre-wrap">
              {preview.error || preview.sql}
            </pre>
          </div>
        );
      })()}
      {node.type === "raiseException" && action.kind === "serverAction" && supportsValidationErrors(exceptionStatus) && (
        <div className="space-y-2 border-b px-3 py-3">
          <div className="flex items-center gap-1 text-sm font-medium">Field errors <InfoTip label="About field errors">Optional validation errors returned to the client. Use a JSON Pointer such as #/email.</InfoTip></div>
          {validationErrors.map((entry, index) => (
            <div key={index} className="space-y-2 rounded border p-2">
              <div className="flex items-center justify-between text-xs font-medium">Field {index + 1}<Button variant="ghost" size="icon-sm" aria-label={`Remove field error ${index + 1}`} onClick={() => setValidationErrors(validationErrors.filter((_, i) => i !== index))}><Trash2 className="size-4" /></Button></div>
              <Input aria-label={`Field pointer ${index + 1}`} placeholder="#/email" value={entry.pointer} onChange={(event) => setValidationErrors(validationErrors.map((item, i) => i === index ? { ...item, pointer: event.target.value } : item))} />
              <Input aria-label={`Field error message ${index + 1}`} placeholder="Enter a validation message" value={entry.detail} onChange={(event) => setValidationErrors(validationErrors.map((item, i) => i === index ? { ...item, detail: event.target.value } : item))} />
            </div>
          ))}
          <Button variant="outline" size="sm" onClick={() => setValidationErrors([...validationErrors, { pointer: "", detail: "" }])}><Plus className="size-4" /> Add field error</Button>
        </div>
      )}
    </>
  );
}
