import { create } from "zustand";
import { persist } from "zustand/middleware";
import { temporal } from "zundo";
import {
  createElement,
  createProject,
  type ElementVariant,
  type NewProjectInput,
} from "@/domain/factories";
import type { ElementKind, ModelElement } from "@/domain/model";
import { redactConnection, type DbConnection } from "@/domain/database";
import type { Project } from "@/domain/project";
import { upgradeProjects } from "@/domain/migrate";
import { seedProjects } from "@/domain/seed";
import { leadingThrottle } from "@/lib/throttle";

interface ProjectsState {
  projects: Project[];
  createProject: (input: NewProjectInput) => Project;
  renameProject: (projectId: string, name: string) => void;
  setDatabase: (projectId: string, database: DbConnection) => void;
  deleteProject: (projectId: string) => void;
  addElement: (projectId: string, kind: ElementKind, variant?: ElementVariant) => ModelElement | null;
  renameElement: (projectId: string, elementId: string, name: string) => void;
  deleteElement: (projectId: string, elementId: string) => void;
  /** The caller must pass a change that matches the element's kind. */
  updateElement: <T extends ModelElement>(
    projectId: string,
    elementId: string,
    change: (element: T) => T,
  ) => void;
}

function updateProject(
  projects: Project[],
  projectId: string,
  change: (project: Project) => Project,
): Project[] {
  return projects.map((project) =>
    project.id === projectId ? { ...change(project), updatedAt: Date.now() } : project,
  );
}

export const useProjectsStore = create<ProjectsState>()(
  temporal(
    persist(
    (set, get) => ({
      projects: seedProjects(),
      createProject: (input) => {
        const project = createProject(input);
        set((state) => ({ projects: [project, ...state.projects] }));
        return project;
      },
      renameProject: (projectId, name) =>
        set((state) => ({
          projects: updateProject(state.projects, projectId, (p) => ({ ...p, name })),
        })),
      setDatabase: (projectId, database) =>
        set((state) => ({
          projects: updateProject(state.projects, projectId, (p) => ({ ...p, database: redactConnection(database) })),
        })),
      deleteProject: (projectId) =>
        set((state) => ({ projects: state.projects.filter((p) => p.id !== projectId) })),
      addElement: (projectId, kind, variant) => {
        const project = get().projects.find((p) => p.id === projectId);
        if (!project) return null;
        const element = createElement(kind, project.elements, variant);
        set((state) => ({
          projects: updateProject(state.projects, projectId, (p) => ({
            ...p,
            elements: [...p.elements, element],
          })),
        }));
        return element;
      },
      renameElement: (projectId, elementId, name) =>
        set((state) => ({
          projects: updateProject(state.projects, projectId, (p) => ({
            ...p,
            elements: p.elements.map((e) => (e.id === elementId ? { ...e, name } : e)),
          })),
        })),
      updateElement: (projectId, elementId, change) =>
        set((state) => ({
          projects: updateProject(state.projects, projectId, (p) => ({
            ...p,
            elements: p.elements.map((e) => (e.id === elementId ? change(e as never) : e)),
          })),
        })),
      deleteElement: (projectId, elementId) =>
        set((state) => ({
          projects: updateProject(state.projects, projectId, (p) => ({
            ...p,
            elements: p.elements.filter((e) => e.id !== elementId),
          })),
        })),
    }),
    {
      name: "mawam.projects",
      version: 12,
      // Older versions stored elements in shapes that no longer match; start over from the seed.
      migrate: (persisted, version) => {
        // Versions 4 and 5 only lacked newer settings, so keep their projects.
        if (version >= 4) {
          const old = persisted as { projects: Project[] };
          return { projects: upgradeProjects(old.projects) };
        }
        return { projects: seedProjects() };
      },
      partialize: (state) => ({ projects: state.projects }),
    },
    ),
    {
      limit: 100,
      partialize: (state) => ({ projects: state.projects }),
      // Group rapid edits (typing, dragging) into one undo step.
      handleSet: (handleSet) => leadingThrottle(handleSet, 500),
    },
  ),
);
