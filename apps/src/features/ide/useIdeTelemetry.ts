import { useCallback, useEffect, useRef, useState } from "react";
import {
  cancelIdeJobApi,
  getIdeCapabilitiesApi,
  getIdeJobApi,
  getIdeLspStatusApi,
  getIdeWorkspaceApi,
  listIdeJobsApi,
  startIdeJobApi,
} from "@/features/ide/api/ide-api";
import { getIdeWorkloadApi } from "@/features/ide/api/ide-workloads-api";
import type {
  IdeCapabilityReport,
  IdeJobDetail,
  IdeJobRecord,
  IdeLSPServerStatus,
  IdeWorkloadDescriptor,
  IdeWorkspaceSnapshot,
} from "@/features/ide/domain/ide";
import type { AuthoringMode } from "@/domain/project";
import { useVisibilityPoll } from "@/lib/use-visibility-poll";

const EMPTY_LSP: IdeLSPServerStatus[] = [];
const EMPTY_JOBS: IdeJobRecord[] = [];

export function useIdeTelemetry(activeProjectId: string, mode: AuthoringMode, showBottomPanel: boolean) {
  const [capabilitiesByProject, setCapabilitiesByProject] = useState<Record<string, IdeCapabilityReport>>({});
  const [lspServersByProject, setLspServersByProject] = useState<Record<string, IdeLSPServerStatus[]>>({});
  const [workloadByProject, setWorkloadByProject] = useState<Record<string, IdeWorkloadDescriptor>>({});
  const [workspaceByProject, setWorkspaceByProject] = useState<Record<string, IdeWorkspaceSnapshot>>({});
  const [workspaceErrorByProject, setWorkspaceErrorByProject] = useState<Record<string, string>>({});
  const [selectedComponentByProject, setSelectedComponentByProject] = useState<Record<string, string>>({});
  const [jobsByProject, setJobsByProject] = useState<Record<string, IdeJobRecord[]>>({});
  const [activeJobByProject, setActiveJobByProject] = useState<Record<string, IdeJobDetail | null>>({});
  const [startingJobByProject, setStartingJobByProject] = useState<Record<string, boolean>>({});
  const [taskErrorByProject, setTaskErrorByProject] = useState<Record<string, string>>({});
  const [telemetryLoading, setTelemetryLoading] = useState(false);

  const jobOpSeqByProjectRef = useRef<Record<string, number>>({});
  const selectJobAbortByProjectRef = useRef<Record<string, AbortController>>({});

  useEffect(() => {
    if (!activeProjectId || mode !== "highcode") {
      return;
    }
    const ac = new AbortController();
    void Promise.resolve().then(() => {
      if (!ac.signal.aborted) setTelemetryLoading(true);
    });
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
      getIdeWorkspaceApi(activeProjectId, undefined, ac.signal).then((res) => {
        if (ac.signal.aborted) return;
        if (res.ok) {
          setWorkspaceByProject((prev) => ({ ...prev, [activeProjectId]: res.data }));
          setWorkspaceErrorByProject((prev) => ({ ...prev, [activeProjectId]: "" }));
        } else {
          setWorkspaceErrorByProject((prev) => ({ ...prev, [activeProjectId]: res.message }));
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
  const workspace = activeProjectId ? (workspaceByProject[activeProjectId] ?? null) : null;
  const workspaceError = activeProjectId ? (workspaceErrorByProject[activeProjectId] ?? "") : "";
  const selectedComponent = activeProjectId ? (selectedComponentByProject[activeProjectId] ?? "") : "";
  const setSelectedComponent = useCallback((componentId: string) => {
    if (!activeProjectId) return;
    setSelectedComponentByProject((prev) => ({ ...prev, [activeProjectId]: componentId }));
  }, [activeProjectId]);
  const jobs = activeProjectId ? (jobsByProject[activeProjectId] ?? EMPTY_JOBS) : EMPTY_JOBS;
  const activeJob = activeProjectId ? (activeJobByProject[activeProjectId] ?? null) : null;
  const startingJob = activeProjectId ? (startingJobByProject[activeProjectId] ?? false) : false;
  const taskError = activeProjectId ? (taskErrorByProject[activeProjectId] ?? "") : "";

  const clearTaskError = useCallback(() => {
    if (!activeProjectId) return;
    setTaskErrorByProject((prev) => ({ ...prev, [activeProjectId]: "" }));
  }, [activeProjectId]);

  const startTask = useCallback(async (taskId: string) => {
    const targetProjectId = activeProjectId;
    if (!targetProjectId) return;
    const seq = (jobOpSeqByProjectRef.current[targetProjectId] ?? 0) + 1;
    jobOpSeqByProjectRef.current[targetProjectId] = seq;
    selectJobAbortByProjectRef.current[targetProjectId]?.abort();
    setTaskErrorByProject((prev) => ({ ...prev, [targetProjectId]: "" }));
    setStartingJobByProject((prev) => ({ ...prev, [targetProjectId]: true }));
    try {
      const res = await startIdeJobApi(targetProjectId, taskId, selectedComponent);
      if (!res.ok) {
        setTaskErrorByProject((prev) => ({ ...prev, [targetProjectId]: res.message || "Failed to start task." }));
        return;
      }
      setJobsByProject((prev) => {
        const list = prev[targetProjectId] ?? EMPTY_JOBS;
        return { ...prev, [targetProjectId]: [res.data, ...list.filter((j) => j.id !== res.data.id)] };
      });
      if (jobOpSeqByProjectRef.current[targetProjectId] !== seq) return;
      setActiveJobByProject((prev) => ({
        ...prev,
        [targetProjectId]: { job: res.data, output: "", nextOffset: 0, done: false },
      }));
    } finally {
      setStartingJobByProject((prev) => ({ ...prev, [targetProjectId]: false }));
    }
  }, [activeProjectId, selectedComponent]);

  const selectJob = useCallback(async (jobId: string) => {
    const targetProjectId = activeProjectId;
    if (!targetProjectId) return;
    const seq = (jobOpSeqByProjectRef.current[targetProjectId] ?? 0) + 1;
    jobOpSeqByProjectRef.current[targetProjectId] = seq;
    selectJobAbortByProjectRef.current[targetProjectId]?.abort();
    const ac = new AbortController();
    selectJobAbortByProjectRef.current[targetProjectId] = ac;
    setTaskErrorByProject((prev) => ({ ...prev, [targetProjectId]: "" }));
    const res = await getIdeJobApi(targetProjectId, jobId, 0, ac.signal);
    if (!res.ok || ac.signal.aborted || jobOpSeqByProjectRef.current[targetProjectId] !== seq) return;
    setActiveJobByProject((prev) => ({ ...prev, [targetProjectId]: res.data }));
  }, [activeProjectId]);

  const cancelJob = useCallback(async (jobId: string) => {
    const targetProjectId = activeProjectId;
    if (!targetProjectId) return;
    const seq = jobOpSeqByProjectRef.current[targetProjectId] ?? 0;
    const res = await cancelIdeJobApi(targetProjectId, jobId);
    if (!res.ok) return;
    const det = await getIdeJobApi(targetProjectId, jobId, 0);
    if (!det.ok) return;
    setJobsByProject((prev) => ({
      ...prev,
      [targetProjectId]: (prev[targetProjectId] ?? EMPTY_JOBS).map((j) =>
        j.id === det.data.job.id ? det.data.job : j,
      ),
    }));
    if (jobOpSeqByProjectRef.current[targetProjectId] !== seq) return;
    setActiveJobByProject((prev) => {
      const current = prev[targetProjectId];
      if (current && current.job.id !== jobId) return prev;
      return { ...prev, [targetProjectId]: det.data };
    });
  }, [activeProjectId]);

  const activeJobId = activeJob && !activeJob.done ? activeJob.job.id : "";
  const activeJobOffsetRef = useRef(0);

  useEffect(() => {
    activeJobOffsetRef.current = activeJob?.nextOffset ?? 0;
  });

  const pollActiveJob = useCallback(async (signal: AbortSignal) => {
    if (!activeProjectId || !activeJobId) return;
    const targetProjectId = activeProjectId;
    const targetJobId = activeJobId;
    const targetSeq = jobOpSeqByProjectRef.current[targetProjectId] ?? 0;
    const offset = activeJobOffsetRef.current;
    const res = await getIdeJobApi(targetProjectId, targetJobId, offset, signal);
    if (!res.ok || signal.aborted || jobOpSeqByProjectRef.current[targetProjectId] !== targetSeq) return;
    setActiveJobByProject((prev) => {
      const current = prev[targetProjectId];
      if (!current || current.job.id !== targetJobId || res.data.job.id !== targetJobId) {
        return prev;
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
    workspace,
    workspaceError,
    selectedComponent,
    setSelectedComponent,
    jobs,
    activeJob,
    startingJob,
    taskError,
    clearTaskError,
    startTask,
    selectJob,
    cancelJob,
    telemetryLoading,
  };
}
