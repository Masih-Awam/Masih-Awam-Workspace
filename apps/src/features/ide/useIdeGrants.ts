import { useCallback, useEffect, useState } from "react";
import {
  issueIdeGrantApi,
  listIdeGrantsApi,
  revokeIdeGrantApi,
} from "@/features/ide/api/ide-api";
import type { IdeExecutionGrant, IdeGrantAuditEvent, IdeMCPCredential } from "@/features/ide/domain/ide";

export function useIdeGrants(projectId: string | undefined, enabled: boolean) {
  const [grants, setGrants] = useState<IdeExecutionGrant[]>([]);
  const [audit, setAudit] = useState<IdeGrantAuditEvent[]>([]);
  const [credentials, setCredentials] = useState<IdeMCPCredential[]>([]);
  const [selectedCredentialId, setSelectedCredentialId] = useState("");
  const [grantBusy, setGrantBusy] = useState(false);

  const refreshGrants = useCallback(
    (signal?: AbortSignal) => {
      if (!projectId || !enabled) return;
      void listIdeGrantsApi(projectId, signal).then((res) => {
        if (res.ok) {
          setGrants(res.data.grants);
          setAudit(res.data.audit);
          setCredentials(res.data.credentials);
          setSelectedCredentialId((prev) => {
            if (prev && res.data.credentials.some((c) => c.credentialId === prev)) {
              return prev;
            }
            return res.data.credentials[0]?.credentialId ?? "";
          });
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
    (tasks: string[], credentialId?: string, component?: string) => {
      const targetCred = credentialId || selectedCredentialId;
      if (!projectId || !targetCred) return;
      setGrantBusy(true);
      void issueIdeGrantApi(projectId, {
        kind: "dev_session",
        credentialId: targetCred,
        capability: "sandbox.dev",
        tasks: tasks.length > 0 ? tasks : ["go_test", "go_vet", "node_test", "lsp"],
        ...(component && component.trim() ? { component: component.trim() } : {}),
        ttlSeconds: 900,
      }).then((res) => {
        setGrantBusy(false);
        if (res.ok) refreshGrants();
      });
    },
    [projectId, selectedCredentialId, refreshGrants],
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

  return {
    grants,
    audit,
    credentials,
    selectedCredentialId,
    setSelectedCredentialId,
    grantBusy,
    startDevSession,
    revokeGrant,
  };
}
