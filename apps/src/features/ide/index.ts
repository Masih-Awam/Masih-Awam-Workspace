import { lazy } from "react";

export const ProjectIdePage = lazy(() =>
  import("./ProjectIdePage").then((module) => ({ default: module.ProjectIdePage })),
);
export const IdeDiffView = lazy(() =>
  import("./IdeDiffView").then((module) => ({ default: module.IdeDiffView })),
);
export {
  applySourceChangesetApi,
  getIdeWorkspaceApi,
  issueIdeGrantApi,
  listIdeGrantsApi,
  revokeIdeGrantApi,
} from "./api/ide-api";
export type { IdeExecutionGrant, IdeGrantAuditEvent, IdeMCPCredential } from "./domain/ide";
