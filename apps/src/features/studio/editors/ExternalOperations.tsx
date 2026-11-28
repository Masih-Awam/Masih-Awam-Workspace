import { Plus, Trash2 } from "lucide-react";
import { SearchableSelect } from "@/components/searchable-select";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { dataTypeLabel } from "@/domain/data-types";
import type { ExternalServiceElement, HttpMethod, OperationParam, ParamLocation, ServiceOperation } from "@/domain/model";
import type { Project } from "@/domain/project";
import {
  HTTP_METHODS,
  PARAM_LOCATIONS,
  PARAM_TYPES,
  addOperation,
  addParam,
  patchOperation,
  patchParam,
  protocolOf,
  removeOperation,
  removeParam,
  sendsBody,
  serializedBodies,
  valuePaths,
} from "@/domain/services";
import { structuresIn } from "@/domain/types";

type Update = (change: (current: ExternalServiceElement) => ExternalServiceElement) => void;

const NONE = "__none";

/**
 * The operations of a service we call. The service's flow already builds the JSON, so an operation only maps:
 * each parameter takes its value from a field of an input, and the body is the JSON one of its Serialize nodes built.
 */
export function ExternalOperations({ project, service, update }: { project: Project; service: ExternalServiceElement; update: Update }) {
  const def = protocolOf(service.protocol);
  const route = def.routeLabel?.external;
  const paths = valuePaths(service.inputs, structuresIn(project.elements, "repository"));
  const bodies = serializedBodies(service);

  return (
    <section aria-label="Operations">
      <div className="mb-2 flex items-center">
        <h3 className="text-sm font-semibold">Operations</h3>
        <Button variant="outline" size="sm" className="ml-auto" onClick={() => update(addOperation)}>
          <Plus className="size-4" /> Add operation
        </Button>
      </div>
      {service.operations.length === 0 && <p className="text-sm text-muted-foreground">No operations yet.</p>}
      <ul className="grid gap-3">
        {service.operations.map((operation) => (
          <li key={operation.id} className="grid gap-3 rounded-md border p-3">
            <div className="flex flex-wrap items-center gap-2">
              <Input
                aria-label="Operation name"
                className="h-8 w-44"
                value={operation.name}
                onChange={(event) => update((current) => patchOperation(current, operation.id, { name: event.target.value }))}
              />
              {def.usesHttpMethod && (
                <Select value={operation.httpMethod} onValueChange={(value) => update((current) => patchOperation(current, operation.id, { httpMethod: value as HttpMethod }))}>
                  <SelectTrigger size="sm" className="w-28" aria-label={`${operation.name} HTTP method`}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {HTTP_METHODS.map((method) => (
                      <SelectItem key={method} value={method}>
                        {method}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
              {route && (
                <Input
                  aria-label={`${operation.name} ${route.toLowerCase()}`}
                  className="h-8 min-w-44 flex-1"
                  value={operation.route}
                  placeholder={def.routePlaceholder}
                  onChange={(event) => update((current) => patchOperation(current, operation.id, { route: event.target.value }))}
                />
              )}
              <Button variant="ghost" size="icon-sm" className="ml-auto" aria-label={`Remove ${operation.name}`} onClick={() => update((current) => removeOperation(current, operation.id))}>
                <Trash2 className="size-4" />
              </Button>
            </div>

            {def.usesParams && <Params operation={operation} paths={paths} update={update} />}

            {/* A GET sends no body, so there is nothing to choose and the row is left out. */}
            {def.requestLabel && sendsBody(service.protocol, operation) && (
              <div className="flex items-center gap-2">
                <Label className="w-24 shrink-0">{def.requestLabel}</Label>
                <SearchableSelect
                  label={`${operation.name} ${def.requestLabel.toLowerCase()}`}
                  value={operation.body || NONE}
                  options={[{ value: NONE, label: "None" }, ...withCurrent(bodies, operation.body)]}
                  className="min-w-0 flex-1"
                  placeholder="None"
                  onChange={(value) => update((current) => patchOperation(current, operation.id, { body: value === NONE ? undefined : value }))}
                />
              </div>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}

/** The choices, plus the value already set when it is not one of them (written by hand, or from a node since removed). */
function withCurrent(options: { value: string; label: string }[], current: string | undefined) {
  return current && !options.some((option) => option.value === current) ? [...options, { value: current, label: current }] : options;
}

function Params({ operation, paths, update }: { operation: ServiceOperation; paths: string[]; update: Update }) {
  const params = operation.params ?? [];
  const patch = (param: OperationParam, change: Partial<Omit<OperationParam, "id">>) => update((current) => patchParam(current, operation.id, param.id, change));
  const choices = (param: OperationParam) => withCurrent(paths.map((path) => ({ value: path, label: path })), param.value);
  return (
    <div className="grid gap-2">
      <div className="flex items-center">
        <Label>Parameters</Label>
        <Button variant="ghost" size="sm" className="ml-auto" onClick={() => update((current) => addParam(current, operation.id))}>
          <Plus className="size-4" /> Add parameter
        </Button>
      </div>
      {params.length > 0 && (
        <ul className="grid gap-1.5">
          {params.map((param) => (
            <li key={param.id} className="flex flex-wrap items-center gap-2">
              <Input aria-label="Parameter name" className="h-8 w-28" value={param.name} onChange={(event) => patch(param, { name: event.target.value })} />
              <Select value={param.in} onValueChange={(value) => patch(param, { in: value as ParamLocation })}>
                <SelectTrigger size="sm" className="w-24" aria-label={`${param.name} location`}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {PARAM_LOCATIONS.map((place) => (
                    <SelectItem key={place.id} value={place.id}>
                      {place.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Select value={param.dataType} onValueChange={(value) => patch(param, { dataType: value as OperationParam["dataType"] })}>
                <SelectTrigger size="sm" className="w-28" aria-label={`${param.name} type`}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {PARAM_TYPES.map((type) => (
                    <SelectItem key={type} value={type}>
                      {dataTypeLabel(type, undefined, [])}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <span className="text-muted-foreground" aria-hidden="true">
                =
              </span>
              <SearchableSelect
                label={`${param.name} value`}
                value={param.value || undefined}
                options={choices(param)}
                className="min-w-40 flex-1"
                placeholder={paths.length === 0 ? "Add an input first" : "Take from…"}
                onChange={(value) => patch(param, { value })}
              />
              <label className="flex items-center gap-1.5 text-xs">
                <Checkbox checked={param.required || param.in === "path"} disabled={param.in === "path"} onCheckedChange={(checked) => patch(param, { required: checked === true })} />
                Required
              </label>
              <Button variant="ghost" size="icon-sm" aria-label={`Remove ${param.name}`} onClick={() => update((current) => removeParam(current, operation.id, param.id))}>
                <Trash2 className="size-4" />
              </Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
