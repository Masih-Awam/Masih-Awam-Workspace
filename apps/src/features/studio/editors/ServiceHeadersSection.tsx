import { Plus, Trash2 } from "lucide-react";
import { InfoTip } from "@/components/info-tip";
import { SearchableSelect } from "@/components/searchable-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { ExternalServiceElement, ServiceValue } from "@/domain/model";
import type { Project } from "@/domain/project";
import { addServiceValue, patchServiceValue, protocolOf, removeServiceValue } from "@/domain/services";

type Update = (change: (current: ExternalServiceElement) => ExternalServiceElement) => void;
type Group = "headers" | "cookies";

/** One list of what is sent with every call: its name, and its value, typed or read from an Environment variable. */
function ValueList({ project, service, group, title, noun, tip, update }: { project: Project; service: ExternalServiceElement; group: Group; title: string; noun: string; tip: string; update: Update }) {
  const environments = project.elements.filter((element) => element.kind === "siteProperty").map(({ id, name }) => ({ value: id, label: name }));
  const patch = (entry: ServiceValue, change: Partial<Omit<ServiceValue, "id">>) => update((current) => patchServiceValue(current, group, entry.id, change));
  return (
    <section aria-label={title} className="grid gap-2">
      <div className="flex items-center gap-1.5">
        <h3 className="text-sm font-semibold">{title}</h3>
        <InfoTip label={`About ${title.toLowerCase()}`}>{tip}</InfoTip>
        <Button variant="ghost" size="sm" className="ml-auto" onClick={() => update((current) => addServiceValue(current, group))}>
          <Plus className="size-4" /> Add {noun}
        </Button>
      </div>
      {service[group].length > 0 && (
        <ul className="grid gap-2">
          {service[group].map((entry) => (
            <li key={entry.id} className="flex flex-wrap items-center gap-2">
              <Input aria-label={`${title} name`} className="h-8 w-40" placeholder="Name" value={entry.name} onChange={(event) => patch(entry, { name: event.target.value })} />
              <Select value={entry.fromEnvironment ? "environment" : "text"} onValueChange={(value) => patch(entry, { fromEnvironment: value === "environment", value: "" })}>
                <SelectTrigger size="sm" className="w-44" aria-label={`${entry.name || noun} value comes from`}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="text">Text</SelectItem>
                  <SelectItem value="environment">Environment variable</SelectItem>
                </SelectContent>
              </Select>
              {entry.fromEnvironment ? (
                <SearchableSelect
                  label={`${entry.name || noun} Environment variable`}
                  value={entry.value || undefined}
                  placeholder={environments.length === 0 ? "No Environment variables yet" : "Select Environment variable"}
                  className="w-56"
                  options={environments}
                  onChange={(value) => patch(entry, { value })}
                />
              ) : (
                <Input aria-label={`${entry.name || noun} value`} className="h-8 min-w-40 flex-1" placeholder="Value" value={entry.value} onChange={(event) => patch(entry, { value: event.target.value })} />
              )}
              <Button variant="ghost" size="icon-sm" aria-label={`Remove ${entry.name || noun}`} onClick={() => update((current) => removeServiceValue(current, group, entry.id))}>
                <Trash2 className="size-4" />
              </Button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/**
 * What is sent with every call to a service we call: headers (metadata for gRPC) and cookies, as far as the
 * protocol has them. A protocol with neither shows nothing. What changes from call to call is a parameter of the
 * operation, and a secret is kept in Authentication or an Environment variable, never typed here.
 */
export function ServiceHeadersSection({ project, service, update }: { project: Project; service: ExternalServiceElement; update: Update }) {
  const def = protocolOf(service.protocol);
  if (!def.headerLabel && !def.cookies) return null;
  const header = def.headerLabel ?? "Header";
  return (
    <div className="mb-6 grid gap-5">
      {def.headerLabel && (
        <ValueList
          project={project}
          service={service}
          group="headers"
          title={`${header}s`}
          noun={header.toLowerCase()}
          tip={`Sent with every call, such as a tenant or a version. For what changes from call to call, add a parameter to the operation. For a secret, use Authentication or an Environment variable.`}
          update={update}
        />
      )}
      {def.cookies && (
        <ValueList
          project={project}
          service={service}
          group="cookies"
          title="Cookies"
          noun="cookie"
          tip="Sent with every call in the Cookie header, such as a consent or a region. For a session or a token, use Authentication with an API key sent in a cookie, or read it from an Environment variable."
          update={update}
        />
      )}
    </div>
  );
}
