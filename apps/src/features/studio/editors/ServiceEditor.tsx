import { Globe, Lock, Play, Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { SearchableSelect } from "@/components/searchable-select";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { isServerLogicElement, type ExposedServiceElement, type ExternalServiceElement, type HttpMethod, type ServiceProtocol } from "@/domain/model";
import type { Project } from "@/domain/project";
import {
  HTTP_METHODS,
  addOperation,
  changeProtocol,
  patchOperation,
  protocolOf,
  protocolsFor,
  removeOperation,
} from "@/domain/services";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { startRun } from "../debug";
import { EditableTitle } from "./EditableTitle";
import { ExternalOperations } from "./ExternalOperations";
import { ServiceAuthSection } from "./ServiceAuthSection";
import { ServiceHeadersSection } from "./ServiceHeadersSection";
import { ServiceSecuritySection } from "./ServiceSecuritySection";

type Service = ExposedServiceElement | ExternalServiceElement;

const METHOD_TEXT: Record<HttpMethod, string> = {
  GET: "text-emerald-600 dark:text-emerald-400",
  POST: "text-amber-600 dark:text-amber-400",
  PUT: "text-blue-600 dark:text-blue-400",
  PATCH: "text-violet-600 dark:text-violet-400",
  DELETE: "text-destructive",
};

/**
 * One editor for both kinds of service. An External Service is drawn as a flow, and this form is what its
 * protocol node opens (`embedded`): the name and the protocol are already on the canvas, so they are left out.
 *
 *  An exposed service is something we offer: each operation runs a
 * Server Action, and that action's inputs and outputs are the request and the response, so the structure is
 * set there. An external service is something we call from a Repository Action.
 */
export function ServiceEditor({ project, element, embedded = false }: { project: Project; element: Service; embedded?: boolean }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const running = useStudioStore((state) => state.debugRunning);
  const update = (change: (current: Service) => Service) => updateElement<Service>(project.id, element.id, change);
  const exposed = element.kind === "exposedService";
  const def = protocolOf(element.protocol);
  const side = exposed ? "exposed" : "external";
  const showAccess = exposed && element.auth.type !== "none";
  const actions = project.elements.filter(isServerLogicElement);
  const route = def.routeLabel?.[side];
  const gridCols = def.usesHttpMethod && route
    ? showAccess
      ? "@3xl:grid-cols-[minmax(130px,1fr)_96px_minmax(150px,1.2fr)_minmax(160px,1.1fr)_96px_68px]"
      : "@3xl:grid-cols-[minmax(140px,1fr)_104px_minmax(170px,1.3fr)_minmax(180px,1.2fr)_68px]"
    : route
      ? showAccess
        ? "@3xl:grid-cols-[minmax(140px,1fr)_minmax(160px,1.3fr)_minmax(160px,1.1fr)_96px_68px]"
        : "@3xl:grid-cols-[minmax(150px,1fr)_minmax(180px,1.4fr)_minmax(180px,1.2fr)_68px]"
      : showAccess
        ? "@3xl:grid-cols-[minmax(150px,1fr)_minmax(170px,1.2fr)_96px_68px]"
        : "@3xl:grid-cols-[minmax(160px,1fr)_minmax(180px,1.2fr)_68px]";

  return (
    <div className={embedded ? "@container p-1" : "@container h-full overflow-y-auto p-4"}>
      {!embedded && (
        <div className="mb-4 flex flex-wrap items-center gap-2">
          <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-base" />
          <span className="text-xs text-muted-foreground">{exposed ? "Exposed Service" : "External Service"}</span>
        </div>
      )}

      <div className={embedded ? "mb-4 grid gap-4" : "mb-4 grid max-w-xl gap-4 sm:grid-cols-[10rem_minmax(0,1fr)]"}>
        {!embedded && (
        <div className="grid gap-2">
          <Label>Protocol</Label>
          <Select value={element.protocol} onValueChange={(value) => update((current) => changeProtocol(current, value as ServiceProtocol))}>
            <SelectTrigger size="sm" className="w-full" aria-label="Protocol">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {/* A service saved with a protocol it cannot use still shows it, so the error has something to point at. */}
              {[...protocolsFor(exposed), ...(protocolsFor(exposed).some((entry) => entry.id === element.protocol) ? [] : [def])].map((protocol) => (
                <SelectItem key={protocol.id} value={protocol.id}>
                  {protocol.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        )}
        <div className="grid gap-2">
          <Label htmlFor="service-address">{def.addressLabel[side]}</Label>
          <Input
            id="service-address"
            value={element.address}
            placeholder={def.addressPlaceholder[side]}
            onChange={(event) => update((current) => ({ ...current, address: event.target.value }))}
          />
        </div>
      </div>

      {element.kind === "externalService" && (
        <ServiceSecuritySection service={element} embedded={embedded} update={(change) => update((current) => change(current as ExternalServiceElement))} />
      )}
      <ServiceAuthSection project={project} service={element} update={update} />
      {element.kind === "externalService" && (
        <>
          <ServiceHeadersSection project={project} service={element} update={(change) => update((current) => change(current as ExternalServiceElement))} />
          <ExternalOperations project={project} service={element} update={(change) => update((current) => change(current as ExternalServiceElement))} />
        </>
      )}
      {exposed && (
        <section aria-label="Operations">
          <div className="mb-2 flex items-center gap-2">
            <h3 className="text-sm font-semibold">Operations</h3>
            {element.operations.length > 0 && (
              <span className="text-xs text-muted-foreground">{element.operations.length}</span>
            )}
            <Button variant="outline" size="sm" className="ml-auto" onClick={() => update(addOperation)}>
              <Plus className="size-4" /> Add operation
            </Button>
          </div>
          {element.operations.length > 0 ? (
            <div className="overflow-hidden rounded-lg border divide-y">
              <div
                className={`hidden bg-muted/30 px-3 py-2 text-xs font-medium text-muted-foreground @3xl:grid @3xl:items-center @3xl:gap-2 ${gridCols}`}
              >
                <span>Name</span>
                {def.usesHttpMethod && <span>HTTP</span>}
                {route && <span>{route}</span>}
                <span>Server Action</span>
                {showAccess && <span>Access</span>}
                <span className="sr-only">Actions</span>
              </div>
              <ul className="divide-y">
                {element.operations.map((operation) => (
                  <li
                    key={operation.id}
                    className={`flex flex-col gap-2 px-3 py-2.5 transition-colors hover:bg-muted/20 @3xl:grid @3xl:items-center @3xl:gap-2 ${gridCols}`}
                  >
                    <div className="flex items-center gap-2 @3xl:contents">
                      {def.usesHttpMethod && (
                        <div className="w-[104px] shrink-0 @3xl:order-2">
                          <Select
                            value={operation.httpMethod}
                            onValueChange={(value) => update((current) => patchOperation(current, operation.id, { httpMethod: value as HttpMethod }))}
                          >
                            <SelectTrigger
                              size="sm"
                              className={`h-7 w-full font-mono text-xs font-semibold ${METHOD_TEXT[operation.httpMethod]}`}
                              aria-label={`${operation.name} HTTP method`}
                            >
                              <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                              {HTTP_METHODS.map((method) => (
                                <SelectItem
                                  key={method}
                                  value={method}
                                  className={`font-mono text-xs font-semibold ${METHOD_TEXT[method]}`}
                                >
                                  {method}
                                </SelectItem>
                              ))}
                            </SelectContent>
                          </Select>
                        </div>
                      )}
                      {route && (
                        <div className="min-w-0 flex-1 @3xl:order-3">
                          <Input
                            aria-label={`${operation.name} ${route.toLowerCase()}`}
                            className="h-7 font-mono text-xs"
                            value={operation.route}
                            placeholder={def.routePlaceholder}
                            onChange={(event) => update((current) => patchOperation(current, operation.id, { route: event.target.value }))}
                          />
                        </div>
                      )}
                      <div className="ml-auto flex shrink-0 items-center justify-end gap-0.5 @3xl:order-6 @3xl:ml-0">
                        {/* A handler is where a call comes in, so running it runs its Server Action and everything that action runs. */}
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label={`Run ${operation.name}`}
                          title={operation.actionId ? `Run ${operation.name}` : "Pick a Server Action first"}
                          disabled={running || !actions.some((action) => action.id === operation.actionId)}
                          onClick={() => {
                            const action = actions.find((entry) => entry.id === operation.actionId);
                            if (action) void startRun(project, action, undefined, { service: element, operation });
                          }}
                        >
                          <Play className="size-4" />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label={`Remove ${operation.name}`}
                          onClick={() => update((current) => removeOperation(current, operation.id))}
                        >
                          <Trash2 className="size-4" />
                        </Button>
                      </div>
                    </div>

                    <div className="grid grid-cols-1 gap-2 @sm:grid-cols-2 @3xl:contents">
                      <div className="min-w-0 space-y-1 @3xl:order-1 @3xl:space-y-0">
                        <span className="block text-[11px] font-medium text-muted-foreground @3xl:hidden">Name</span>
                        <Input
                          aria-label="Operation name"
                          className="h-7 w-full"
                          value={operation.name}
                          onChange={(event) => update((current) => patchOperation(current, operation.id, { name: event.target.value }))}
                        />
                      </div>
                      <div className="min-w-0 space-y-1 @3xl:order-4 @3xl:space-y-0">
                        <span className="block text-[11px] font-medium text-muted-foreground @3xl:hidden">Server Action</span>
                        <SearchableSelect
                          label={`${operation.name} Server Action`}
                          value={operation.actionId || undefined}
                          placeholder="Select action"
                          className="w-full"
                          options={actions.map((action) => ({
                            value: action.id,
                            label: action.kind === "workflow" ? `${action.name} (Workflow)` : action.name,
                          }))}
                          onChange={(value) => update((current) => patchOperation(current, operation.id, { actionId: value }))}
                        />
                      </div>
                      {showAccess && (
                        <div className="space-y-1 @3xl:order-5 @3xl:space-y-0">
                          <span className="block text-[11px] font-medium text-muted-foreground @3xl:hidden">Access</span>
                          <button
                            type="button"
                            aria-label={`${operation.name} access: ${operation.allowAnonymous ? "Public" : "Protected"}`}
                            title={operation.allowAnonymous ? "Public route (skips service authentication). Click to make Protected." : "Protected route (inherits service authentication). Click to make Public."}
                            onClick={() => update((current) => patchOperation(current, operation.id, { allowAnonymous: !operation.allowAnonymous }))}
                            className={`inline-flex h-7 items-center gap-1.5 rounded-md border px-2 text-xs font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${
                              operation.allowAnonymous
                                ? "border-amber-500/30 bg-amber-500/10 text-amber-700 hover:bg-amber-500/20 dark:text-amber-300"
                                : "border-emerald-500/30 bg-emerald-500/10 text-emerald-700 hover:bg-emerald-500/20 dark:text-emerald-300"
                            }`}
                          >
                            {operation.allowAnonymous ? <Globe className="size-3.5" /> : <Lock className="size-3.5" />}
                            <span>{operation.allowAnonymous ? "Public" : "Protected"}</span>
                          </button>
                        </div>
                      )}
                    </div>
                  </li>
                ))}
              </ul>
            </div>
          ) : (
            <p className="mt-3 text-sm text-muted-foreground">No operations yet.</p>
          )}
        </section>
      )}
    </div>
  );
}
