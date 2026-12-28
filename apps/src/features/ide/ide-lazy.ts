import { lazy } from "react";

export const GitHubConflictResolver = lazy(() =>
  import("@/components/GitHubConflictResolver").then((m) => ({ default: m.GitHubConflictResolver })),
);
export const GitHubSourceControlPanel = lazy(() =>
  import("@/components/GitHubSourceControlPanel").then((m) => ({ default: m.GitHubSourceControlPanel })),
);
export const IdeDiffView = lazy(() =>
  import("./IdeDiffView").then((m) => ({ default: m.IdeDiffView })),
);
export const IdeJobsPanel = lazy(() =>
  import("./IdeJobsPanel").then((m) => ({ default: m.IdeJobsPanel })),
);
export const IdeMarkdownPreview = lazy(() =>
  import("./IdeMarkdownPreview").then((m) => ({ default: m.IdeMarkdownPreview })),
);
export const IdePreviewPanel = lazy(() =>
  import("./IdePreviewPanel").then((m) => ({ default: m.IdePreviewPanel })),
);
export const IdeApiTab = lazy(() =>
  import("./IdeWorkloadTabs").then((m) => ({ default: m.IdeApiTab })),
);
export const IdeSqlTab = lazy(() =>
  import("./IdeWorkloadTabs").then((m) => ({ default: m.IdeSqlTab })),
);
export const IdeMediaTab = lazy(() =>
  import("./artifacts/IdeArtifactsTab").then((m) => ({ default: m.IdeArtifactsTab })),
);
export const HighCodeDependenciesSidebar = lazy(() =>
  import("./dependencies/HighCodeDependenciesSidebar").then((m) => ({ default: m.HighCodeDependenciesSidebar })),
);
export const HighCodeDependenciesTab = lazy(() =>
  import("./dependencies/HighCodeDependenciesTab").then((m) => ({ default: m.HighCodeDependenciesTab })),
);
