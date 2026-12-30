import { lazy } from "react";

export const ProjectsPage = lazy(() =>
  import("./ProjectsPage").then((module) => ({ default: module.ProjectsPage })),
);
