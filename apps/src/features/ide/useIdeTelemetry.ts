import { useCallback, useEffect, useRef, useState, type SetStateAction } from "react";
import {
  getIdeCapabilitiesApi,
  getIdeJobApi,
  getIdeLspStatusApi,
  listIdeJobsApi,
} from "@/adapters/ide-api";
import { getIdeWorkloadApi } from "@/adapters/ide-workloads-api";
import type {
  IdeCapabilityReport,
  IdeJobDetail,
  IdeJobRecord,
  IdeLSPServerStatus,
  IdeWorkloadDescriptor,
} from "@/domain/ide";
import type { AuthoringMode } from "@/domain/project";
import { useVisibilityPoll } from "@/lib/use-visibility-poll";

const EMPTY_LSP: IdeLSPServerStatus[] = [];
const EMPTY_JOBS: IdeJobRecord[] = [];

export function useIdeTelemetry(activeProjectId: string, mode: AuthoringMode, showBottomPanel: boolean) {
  const [capabilitiesByProject, setCapabilitiesByProject] = useState<Record<string, IdeCapabilityReport>>({});
  const [lspServersByProject, setLspServersByProject] = useState<Record<string, IdeLSPServerStatus[]>>({});
  const [workloadByProject, setWorkloadByProject] = useState<Record<string, IdeWorkloadDescriptor>>({});
  const [jobsByProject, setJobsByProject] = useState<Record<string, IdeJobRecord[]>>({});
  const [activeJobByProject, setActiveJobByProject] = useState<Record<string, IdeJobDetail | null>>({});
  const [telemetryLoading, setTelemetryLoading] = useState(false);

  const activeProjectRef = useRef(activeProjectId);
  activeProjectRef.current = activeProjectId;

  useEffect(() => {
    if (!activeProjectId || mode !== "highcode") {
      setTelemetryLoading(false);
      return;
    }
    const ac = new AbortController();
    setTelemetryLoading(true);
    void Promise.all([
      getIdeCapabilitiesApi(activeProjectId, ac.signal).then((res) => {
        if (res.ok && !ac.signal.aborted) {
          setCapabilitiesByProject((prev) => ({ ...prev, [activeProjectId]: res.data.capabilities }));
        }
      }),
      getIdeLspStatusApi(activeProjectId, ac.signal).then((res) => {
        if (res.ok && !ac.signal.aborted) {
          setLspServersByProject((prev) => ({ ...prev, [activeProjectId]: res.data }));
        }
      }),
      getIdeWorkloadApi(activeProjectId, ac.signal).then((res) => {
        if (res.ok && !ac.signal.aborted) {
          setWorkloadByProject((prev) => ({ ...prev, [activeProjectId]: res.data }));
        }
      }),
    ]).finally(() => {
      if (!ac.signal.aborted) setTelemetryLoading(false);
    });
    return () => ac.abort();
  }, [activeProjectId, mode]);

  useEffect(() => {
    if (!activeProjectId || mode !== "highcode" || !showBottomPanel) return;
    const ac = new AbortController();
    void listIdeJobsApi(activeProjectId, ac.signal).then((res) => {
      if (res.ok && !ac.signal.aborted) {
        setJobsByProject((prev) => ({ ...prev, [activeProjectId]: res.data }));
      }
    });
    return () => ac.abort();
  }, [activeProjectId, mode, showBottomPanel]);

  const capabilities = activeProjectId ? (capabilitiesByProject[activeProjectId] ?? null) : null;
  const lspServers = activeProjectId ? (lspServersByProject[activeProjectId] ?? EMPTY_LSP) : EMPTY_LSP;
  const workload = activeProjectId ? (workloadByProject[activeProjectId] ?? null) : null;
  const jobs = activeProjectId ? (jobsByProject[activeProjectId] ?? EMPTY_JOBS) : EMPTY_JOBS;
  const activeJob = activeProjectId ? (activeJobByProject[activeProjectId] ?? null) : null;

  const setJobs = useCallback((action: SetStateAction<IdeJobRecord[]>) => {
    const pid = activeProjectRef.current;
    if (!pid) return;
    setJobsByProject((prev) => {
      const current = prev[pid] ?? EMPTY_JOBS;
      const next = typeof action === "function" ? action(current) : action;
      return { ...prev, [pid]: next };
    });
  }, []);

  const setActiveJob = useCallback((action: SetStateAction<IdeJobDetail | null>) => {
    const pid = activeProjectRef.current;
    if (!pid) return;
    setActiveJobByProject((prev) => {
      const current = prev[pid] ?? null;
      const next = typeof action === "function" ? action(current) : action;
      return { ...prev, [pid]: next };
    });
  }, []);

  const activeJobId = activeJob && !activeJob.done ? activeJob.job.id : "";
  const activeJobOffsetRef = useRef(0);
  activeJobOffsetRef.current = activeJob?.nextOffset ?? 0;

  const pollActiveJob = useCallback(async (signal: AbortSignal) => {
    if (!activeProjectId || !activeJobId) return;
    const targetProjectId = activeProjectId;
    const offset = activeJobOffsetRef.current;
    const res = await getIdeJobApi(targetProjectId, activeJobId, offset, signal);
    if (!res.ok || signal.aborted) return;
    setActiveJobByProject((prev) => {
      const current = prev[targetProjectId];
      if (!current || current.job.id !== res.data.job.id) {
        return { ...prev, [targetProjectId]: res.data };
      }
      return {
        ...prev,
        [targetProjectId]: {
          ...res.data,
          output: offset > 0 ? current.output + res.data.output : res.data.output,
        },
      };
    });
    setJobsByProject((prev) => ({
      ...prev,
      [targetProjectId]: (prev[targetProjectId] ?? EMPTY_JOBS).map((j) =>
        j.id === res.data.job.id ? res.data.job : j,
      ),
    }));
  }, [activeProjectId, activeJobId]);

  useVisibilityPoll(pollActiveJob, 600, Boolean(activeProjectId && activeJobId));

  return {
    capabilities,
    lspServers,
    workload,
    jobs,
    setJobs,
    activeJob,
    setActiveJob,
    telemetryLoading,
  };
}
