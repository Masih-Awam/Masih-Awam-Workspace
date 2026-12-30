import { useMemo } from "react";
import { listRuntimeStatusesApi } from "@/adapters/runtime-api";
import type { Project } from "@/domain/project";
import { syncBackendServiceEnvs } from "@/domain/service-env";
import { importableServices, serviceImportKey, usesOfService } from "@/domain/service-imports";
import { useProjectsStore } from "@/shared/state/projects-store";
import { ImportPicker, type PickerGroup } from "./ImportPicker";

/** Pick the Exposed Services of other projects this project's Client Actions call. They stay in that project. */
export function ImportServicesDialog({ project, onClose }: { project: Project; onClose: () => void }) {
  const projects = useProjectsStore((state) => state.projects);
  const addServiceImport = useProjectsStore((state) => state.addServiceImport);
  const removeServiceImport = useProjectsStore((state) => state.removeServiceImport);
  const available = useMemo(() => importableServices(project, projects), [project, projects]);
  const groups = useMemo(() => {
    const bySource = new Map<string, PickerGroup>();
    for (const { ref, service, source } of available) {
      const group = bySource.get(source.id) ?? { id: source.id, name: source.name, items: [] };
      group.items.push({ key: serviceImportKey(ref), name: service.name, note: `${service.operations.length} ${service.operations.length === 1 ? "operation" : "operations"}` });
      bySource.set(source.id, group);
    }
    return [...bySource.values()].sort((a, b) => a.name.localeCompare(b.name));
  }, [available]);

  return (
    <ImportPicker
      title="Import services"
      description="Client Actions reach a backend through the services it exposes. They stay in that project, so changes there show up here."
      groupsLabel="Projects"
      itemsLabel="Services"
      emptyMessage="No other project exposes a service yet. Add an Exposed Service to a Backend or Full-stack project."
      blockedMessage="These services are still called here. Remove their uses first:"
      groups={groups}
      current={(project.serviceImports ?? []).map(serviceImportKey)}
      onSave={({ add, remove }) => {
        const byKey = new Map([...available.map((shared) => shared.ref), ...(project.serviceImports ?? [])].map((ref) => [serviceImportKey(ref), ref]));
        const dropped = remove.flatMap((key) => (byKey.get(key) ? [byKey.get(key)!] : []));
        // A service that is still called here cannot be dropped, so refuse the whole save and say why.
        const uses = dropped.flatMap((ref) => usesOfService(project, ref.serviceId));
        if (uses.length > 0) return uses;
        for (const ref of dropped) removeServiceImport(project.id, ref);
        for (const key of add) if (byKey.get(key)) addServiceImport(project.id, byKey.get(key)!);
        if (project.kind === "frontend") {
          void listRuntimeStatusesApi().then((statuses) => {
            const store = useProjectsStore.getState();
            const currentProj = store.projects.find((p) => p.id === project.id);
            if (!currentProj) return;
            const synced = syncBackendServiceEnvs(currentProj, store.projects, statuses);
            if (synced !== currentProj) {
              store.replaceProject(synced);
            }
          });
        }
        return [];
      }}
      onClose={onClose}
    />
  );
}
