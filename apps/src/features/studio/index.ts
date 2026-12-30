import { lazy } from "react";

export const StudioPage = lazy(() =>
  import("./StudioPage").then((module) => ({ default: module.StudioPage })),
);
export const StandalonePreviewPage = lazy(() =>
  import("./editors/ui/StandalonePreviewPage").then((module) => ({
    default: module.StandalonePreviewPage,
  })),
);
