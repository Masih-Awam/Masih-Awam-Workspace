import { Suspense } from "react";
import { CodeEditorSkeleton } from "@/components/PageSkeletons";
import type { IdeRevisionMeta } from "@/domain/ide";
import { HighCodeDependenciesTab } from "./ide-lazy";

interface Props {
  projectId: string;
  revision: number;
  dirty: boolean;
  history: IdeRevisionMeta[];
  historyLoading: boolean;
  onOpenFile: (path: string, line?: number) => void;
  onOpenRevisionDiff: (from: number, to: number) => void;
  onLoadHistory: () => void;
  onSaveDirty: () => void;
}

export function IdeDependencyTabMount(props: Props) {
  return (
    <Suspense fallback={<CodeEditorSkeleton label="Loading dependencies..." />}>
      <HighCodeDependenciesTab
        projectId={props.projectId}
        revision={props.revision}
        dirty={props.dirty}
        history={props.history}
        historyLoading={props.historyLoading}
        onOpenFile={props.onOpenFile}
        onOpenRevisionDiff={props.onOpenRevisionDiff}
        onLoadHistory={props.onLoadHistory}
        onSaveDirty={props.onSaveDirty}
      />
    </Suspense>
  );
}
