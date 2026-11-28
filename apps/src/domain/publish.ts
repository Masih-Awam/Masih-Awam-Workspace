import type { Issue } from "./validate";

export interface PublishResult {
  ok: boolean;
  steps: string[];
}

/** Preview-mode publish: reports what a real publish would do. Nothing is deployed. */
export function simulatePublish(stackLabel: string, issues: readonly Issue[]): PublishResult {
  const errors = issues.filter((issue) => issue.severity === "error").length;
  if (errors > 0) {
    return {
      ok: false,
      steps: [
        `Validating the model... ${errors} error${errors === 1 ? "" : "s"} found.`,
        "Publish stopped. Fix the errors listed in TrueChange.",
      ],
    };
  }
  return {
    ok: true,
    steps: [
      "Validating the model... no errors.",
      `Generating ${stackLabel} code... done.`,
      "Preview mode: nothing was deployed. Publishing arrives with the backend.",
    ],
  };
}
