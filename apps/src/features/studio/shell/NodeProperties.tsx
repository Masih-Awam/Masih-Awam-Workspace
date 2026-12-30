import { ArrowLeftRight, Plus, Settings2, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { InfoTip } from "@/components/info-tip";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import {  needsLocation, forbidsBody, readValidationErrors, supportsValidationErrors } from "@/domain/http-status";
import {
  compileAggregateSql } from "@/domain/query";
import { SAME_SITE, newCookie, readCookies, type ResponseCookie, type SameSite } from "@/domain/cookies";
import { scopeFor } from "@/domain/expression-catalog";
import {   laterSetting } from "@/domain/later";
import {    waitModeOf } from "@/domain/workflows";
import {  readLogAttributes, type LogAttributeExpression } from "@/domain/flow-telemetry";
import {
  canFlip,
  flipNode,
  isServiceNode,
  NODE_DEFS,
  patchNode,
  type NodePatch } from "@/domain/flow";
import {   type FlowNode, type FlowElement } from "@/domain/model";
import { entitiesFor } from "@/domain/sharing";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { ExpressionField } from "../expression/ExpressionField";

interface Props {
  project: Project;
  action: FlowElement;
  node: FlowNode;
}

import { NodeFieldControl } from "./NodeFieldControl";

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
          <NodeFieldControl
            field={field}
            project={project}
            projects={projects}
            action={action}
            node={node}
            scope={scope}
            patch={patch}
            ofKind={ofKind}
            setConfiguring={setConfiguring}
          />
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
