import { useCallback, useEffect, useRef, useState } from "react";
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

export function useIdeTelemetry(activeProjectId: string, mode: AuthoringMode, showBottomPanel: boolean) {
  const [capabilities, setCapabilities] = useState<IdeCapabilityReport | null>(null);
  const [lspServers, setLspServers] = useState<IdeLSPServerStatus[]>([]);
  const [workload, setWorkload] = useState<IdeWorkloadDescriptor | null>(null);
  const [jobs, setJobs] = useState<IdeJobRecord[]>([]);
  const [activeJob, setActiveJob] = useState<IdeJobDetail | null>(null);
  const [telemetryLoading, setTelemetryLoading] = useState(false);

  useEffect(() => {
    if (!activeProjectId || mode !== "highcode") return;
    const ac = new AbortController();
    setTelemetryLoading(true);
    void Promise.all([
      getIdeCapabilitiesApi(activeProjectId, ac.signal).then((res) => {
        if (res.ok && !ac.signal.aborted) setCapabilities(res.data.capabilities);
      }),
      getIdeLspStatusApi(activeProjectId, ac.signal).then((res) => {
        if (res.ok && !ac.signal.aborted) setLspServers(res.data);
      }),
      getIdeWorkloadApi(activeProjectId, ac.signal).then((res) => {
        if (res.ok && !ac.signal.aborted) setWorkload(res.data);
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
      if (res.ok) setJobs(res.data);
    });
    return () => ac.abort();
  }, [activeProjectId, mode, showBottomPanel]);

  const activeJobId = activeJob && !activeJob.done ? activeJob.job.id : "";
  const activeJobOffsetRef = useRef(0);
  activeJobOffsetRef.current = activeJob?.nextOffset ?? 0;

  const pollActiveJob = useCallback(async (signal: AbortSignal) => {
    if (!activeProjectId || !activeJobId) return;
    const offset = activeJobOffsetRef.current;
    const res = await getIdeJobApi(activeProjectId, activeJobId, offset, signal);
    if (!res.ok || signal.aborted) return;
    setActiveJob((prev) => {
      if (!prev || prev.job.id !== res.data.job.id) return res.data;
      return {
        ...res.data,
        output: offset > 0 ? prev.output + res.data.output : res.data.output,
      };
    });
    setJobs((prev) => prev.map((j) => (j.id === res.data.job.id ? res.data.job : j)));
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
