import { Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import type { HttpMethod, RestConsumedElement, RestExposedElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { HTTP_METHODS, addMethod, patchMethod, removeMethod } from "@/domain/rest";
import { useProjectsStore } from "@/store/projects-store";
import { EditableTitle } from "./EditableTitle";

type Element = RestExposedElement | RestConsumedElement;

export function RestEditor({ project, element }: { project: Project; element: Element }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const update = (change: (current: Element) => Element) =>
    updateElement<Element>(project.id, element.id, change);
  const exposed = element.kind === "restExposed";
  const actions = project.elements.filter((entry) => entry.kind === "serverAction");

  return (
    <div className="h-full overflow-y-auto p-4">
      <div className="mb-4 flex items-center gap-2">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-base" />
        <span className="text-xs text-muted-foreground">{exposed ? "Exposed REST API" : "Consumed REST API"}</span>
      </div>

      <div className="mb-4 grid max-w-md gap-2">
        <Label htmlFor="rest-base">{exposed ? "Base path" : "Base URL"}</Label>
        <Input
          id="rest-base"
          className="font-mono"
          value={element.kind === "restExposed" ? element.basePath : element.baseUrl}
          onChange={(e) =>
            update((current) =>
              current.kind === "restExposed"
                ? { ...current, basePath: e.target.value }
                : { ...current, baseUrl: e.target.value },
            )
          }
        />
      </div>

      <div className="mb-2 flex items-center">
        <h3 className="text-sm font-semibold">Methods</h3>
        <Button variant="outline" size="sm" className="ml-auto" onClick={() => update(addMethod)}>
          <Plus className="size-4" /> Add method
        </Button>
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
            <TableHead className="w-28">HTTP</TableHead>
            <TableHead>URL path</TableHead>
            {exposed && <TableHead>Server Action</TableHead>}
            <TableHead className="w-10" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {element.methods.map((method) => (
            <TableRow key={method.id}>
              <TableCell>
                <Input
                  aria-label="Method name"
                  className="h-7"
                  value={method.name}
                  onChange={(e) => update((c) => patchMethod(c, method.id, { name: e.target.value }))}
                />
              </TableCell>
              <TableCell>
                <Select
                  value={method.httpMethod}
                  onValueChange={(value) =>
                    update((c) => patchMethod(c, method.id, { httpMethod: value as HttpMethod }))
                  }
                >
                  <SelectTrigger size="sm" className="w-24" aria-label={`${method.name} HTTP method`}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {HTTP_METHODS.map((verb) => (
                      <SelectItem key={verb} value={verb}>
                        {verb}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </TableCell>
              <TableCell>
                <Input
                  aria-label={`${method.name} URL path`}
                  className="h-7 font-mono"
                  value={method.path}
                  onChange={(e) => update((c) => patchMethod(c, method.id, { path: e.target.value }))}
                />
              </TableCell>
              {exposed && (
                <TableCell>
                  <Select
                    value={method.actionId}
                    onValueChange={(actionId) => update((c) => patchMethod(c, method.id, { actionId }))}
                  >
                    <SelectTrigger size="sm" className="w-40" aria-label={`${method.name} Server Action`}>
                      <SelectValue placeholder="Select action" />
                    </SelectTrigger>
                    <SelectContent>
                      {actions.map((action) => (
                        <SelectItem key={action.id} value={action.id}>
                          {action.name}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </TableCell>
              )}
              <TableCell>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`Delete ${method.name}`}
                  onClick={() => update((c) => removeMethod(c, method.id))}
                >
                  <Trash2 className="size-4" />
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}
