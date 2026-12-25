import { useCallback, useEffect, useState } from "react";
import {
  issueIdeGrantApi,
  listIdeGrantsApi,
  revokeIdeGrantApi,
} from "@/adapters/ide-api";
import type { IdeExecutionGrant, IdeGrantAuditEvent } from "@/domain/ide";

export function useIdeGrants(projectId: string | undefined, enabled: boolean) {
  const [grants, setGrants] = useState<IdeExecutionGrant[]>([]);
  const [audit, setAudit] = useState<IdeGrantAuditEvent[]>([]);
  const [grantBusy, setGrantBusy] = useState(false);

  const refreshGrants = useCallback(
    (signal?: AbortSignal) => {
      if (!projectId || !enabled) return;
      void listIdeGrantsApi(projectId, signal).then((res) => {
        if (res.ok) {
          setGrants(res.data.grants);
          setAudit(res.data.audit);
        }
      });
    },
    [projectId, enabled],
  );

  useEffect(() => {
    if (!projectId || !enabled) return;
    const ac = new AbortController();
    refreshGrants(ac.signal);
    return () => ac.abort();
  }, [projectId, enabled, refreshGrants]);

  const startDevSession = useCallback(
    (tasks: string[]) => {
      if (!projectId) return;
      setGrantBusy(true);
      void issueIdeGrantApi(projectId, {
        kind: "dev_session",
        capability: "sandbox.dev",
        tasks: tasks.length > 0 ? tasks : ["go_test", "go_vet", "node_test", "lsp"],
        ttlSeconds: 900,
      }).then((res) => {
        setGrantBusy(false);
        if (res.ok) refreshGrants();
      });
    },
    [projectId, refreshGrants],
  );

  const revokeGrant = useCallback(
    (grantId: string) => {
      if (!projectId) return;
      setGrantBusy(true);
      void revokeIdeGrantApi(projectId, grantId, "revoked in IDE").then(() => {
        setGrantBusy(false);
        refreshGrants();
      });
    },
    [projectId, refreshGrants],
  );

  return { grants, audit, grantBusy, startDevSession, revokeGrant };
}
