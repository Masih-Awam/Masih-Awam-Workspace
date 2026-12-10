/** Evidence from the execution service that the next dependency group may be generated, bound to the group acknowledged so far. */
export interface AssistantContinuation {
  authorized: true;
  completedRouteIds: string[];
  /** The addresses of the routes generated so far; all of them must exist in what the Workspace saved. */
  completedRoutes: string[];
  nextRoutes: string[];
  checkpoint: { planId: string; completedRouteIds: string[]; revision: string | null };
}
