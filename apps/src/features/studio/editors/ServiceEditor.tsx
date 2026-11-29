import { Play, Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { SearchableSelect } from "@/components/searchable-select";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { ExposedServiceElement, ExternalServiceElement, HttpMethod, ServiceProtocol } from "@/domain/model";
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
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { startRun } from "../debug";
import { EditableTitle } from "./EditableTitle";
import { ExternalOperations } from "./ExternalOperations";
import { ServiceAuthSection } from "./ServiceAuthSection";
import { ServiceHeadersSection } from "./ServiceHeadersSection";
import { ServiceSecuritySection } from "./ServiceSecuritySection";

type Service = ExposedServiceElement | ExternalServiceElement;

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
  const actions = project.elements.filter((entry) => entry.kind === "serverAction");
  const route = def.routeLabel?.[side];

  return (
    <div className={embedded ? "p-1" : "h-full overflow-y-auto p-4"}>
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
        <>
      <div className="mb-2 flex items-center">
        <h3 className="text-sm font-semibold">Operations</h3>
        <Button variant="outline" size="sm" className="ml-auto" onClick={() => update(addOperation)}>
          <Plus className="size-4" /> Add operation
        </Button>
      </div>
      <Table data-stack>
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
            {def.usesHttpMethod && <TableHead className="w-28">HTTP</TableHead>}
            {route && <TableHead>{route}</TableHead>}
            {exposed && <TableHead>Server Action</TableHead>}
            {exposed && <TableHead className="w-10" />}
            <TableHead className="w-10" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {element.operations.map((operation) => (
            <TableRow key={operation.id}>
              <TableCell data-label="Name">
                <Input
                  aria-label="Operation name"
                  className="h-7"
                  value={operation.name}
                  onChange={(event) => update((current) => patchOperation(current, operation.id, { name: event.target.value }))}
                />
              </TableCell>
              {def.usesHttpMethod && (
                <TableCell data-label="HTTP">
                  <Select
                    value={operation.httpMethod}
                    onValueChange={(value) => update((current) => patchOperation(current, operation.id, { httpMethod: value as HttpMethod }))}
                  >
                    <SelectTrigger size="sm" className="w-24" aria-label={`${operation.name} HTTP method`}>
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
                </TableCell>
              )}
              {route && (
                <TableCell data-label={route}>
                  <Input
                    aria-label={`${operation.name} ${route.toLowerCase()}`}
                    className="h-7 min-w-44"
                    value={operation.route}
                    placeholder={def.routePlaceholder}
                    onChange={(event) => update((current) => patchOperation(current, operation.id, { route: event.target.value }))}
                  />
                </TableCell>
              )}
              {exposed && (
                <TableCell data-label="Server Action">
                  <SearchableSelect
                    label={`${operation.name} Server Action`}
                    value={operation.actionId || undefined}
                    placeholder="Select action"
                    className="w-full min-w-40"
                    options={actions.map((action) => ({ value: action.id, label: action.name }))}
                    onChange={(value) => update((current) => patchOperation(current, operation.id, { actionId: value }))}
                  />
                </TableCell>
              )}
              {exposed && (
                <TableCell>
                  {/* A handler is where a call comes in, so running it runs its Server Action and everything that action runs. */}
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`Run ${operation.name}`}
                    title={operation.actionId ? `Run ${operation.name}` : "Pick a Server Action first"}
                    disabled={running || !actions.some((action) => action.id === operation.actionId)}
                    onClick={() => {
                      const action = actions.find((entry) => entry.id === operation.actionId);
                      if (action) void startRun(project, action);
                    }}
                  >
                    <Play className="size-4" />
                  </Button>
                </TableCell>
              )}
              <TableCell>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`Remove ${operation.name}`}
                  onClick={() => update((current) => removeOperation(current, operation.id))}
                >
                  <Trash2 className="size-4" />
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {element.operations.length === 0 && <p className="mt-3 text-sm text-muted-foreground">No operations yet.</p>}
        </>
      )}
    </div>
  );
}
