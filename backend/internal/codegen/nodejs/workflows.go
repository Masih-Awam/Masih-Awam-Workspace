package nodejs

import (
	"fmt"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitNodeWorkflows(proj ir.IRProject) []toolchain.File {
	l := layoutFor(proj)
	files := []toolchain.File{
		{Path: l.workflowEnginePath(), Content: emitWorkflowEngine()},
	}
	for _, wf := range proj.Workflows {
		wfPath := l.workflowPath(proj, wf)
		files = append(files, toolchain.File{
			Path:    wfPath,
			Content: emitWorkflowFile(proj, wfPath, wf),
		})
	}
	return files
}

func emitWorkflowEngine() string {
	return ir.GeneratedHeader + `export type WorkflowStatus = "running" | "waiting_approval" | "waiting_event" | "waiting_timer" | "completed" | "cancelled";
export type TaskStatus = "pending" | "approved" | "rejected" | "timeout";

export interface WorkflowRun {
  id: string;
  workflowName: string;
  status: WorkflowStatus;
  currentNode: string;
  context: Record<string, unknown>;
  createdAt: string;
  updatedAt: string;
}

export interface WorkflowTask {
  id: string;
  runId: string;
  nodeId: string;
  roleName: string;
  status: TaskStatus;
  expiresAt?: string;
  decidedBy?: string;
  decidedAt?: string;
}

export interface WorkflowQueuePort {
  scheduleTimeout(taskId: string, delayMs: number): Promise<void>;
  cancelTimeout(taskId: string): Promise<void>;
  close(): Promise<void>;
}

/** In-memory queue adapter for fast unit tests without a running Redis instance. */
export class InMemoryWorkflowQueue implements WorkflowQueuePort {
  public readonly scheduled = new Map<string, number>();

  async scheduleTimeout(taskId: string, delayMs: number): Promise<void> {
    this.scheduled.set(taskId, delayMs);
  }

  async cancelTimeout(taskId: string): Promise<void> {
    this.scheduled.delete(taskId);
  }

  async close(): Promise<void> {
    this.scheduled.clear();
  }
}

/** Production BullMQ (Redis) adapter for durable SLA timers and background retries. */
export async function createBullMQWorkflowQueue(redisUrl: string): Promise<WorkflowQueuePort> {
  const { Queue } = await import("bullmq");
  const { default: IORedis } = await import("ioredis");
  const connection = new IORedis(redisUrl, { maxRetriesPerRequest: null });
  const queue = new Queue("workflow-sla-timers", { connection: connection as unknown as never });

  return {
    async scheduleTimeout(taskId: string, delayMs: number) {
      await queue.add("sla-timeout", { taskId }, { jobId: ` + "`sla:${taskId}`" + `, delay: Math.max(0, delayMs) });
    },
    async cancelTimeout(taskId: string) {
      const job = await queue.getJob(` + "`sla:${taskId}`" + `);
      if (job) {
        await job.remove();
      }
    },
    async close() {
      await queue.close();
      await connection.quit();
    },
  };
}

export class WorkflowEngine {
  private readonly runs = new Map<string, WorkflowRun>();
  private readonly tasks = new Map<string, WorkflowTask>();
  private seq = 1;

  constructor(private readonly queue: WorkflowQueuePort) {}

  async startRun(workflowName: string, input: Record<string, unknown> = {}): Promise<WorkflowRun> {
    const now = new Date().toISOString();
    const run: WorkflowRun = {
      id: ` + "`wfr-${this.seq++}`" + `,
      workflowName,
      status: "running",
      currentNode: "Start",
      context: { ...input },
      createdAt: now,
      updatedAt: now,
    };
    this.runs.set(run.id, run);
    return run;
  }

  async createApprovalTask(runId: string, nodeId: string, roleName: string, slaMs?: number): Promise<WorkflowTask> {
    const run = this.runs.get(runId);
    if (run) {
      run.status = "waiting_approval";
      run.currentNode = nodeId;
      run.updatedAt = new Date().toISOString();
    }
    const task: WorkflowTask = {
      id: ` + "`wft-${this.seq++}`" + `,
      runId,
      nodeId,
      roleName,
      status: "pending",
      expiresAt: slaMs ? new Date(Date.now() + slaMs).toISOString() : undefined,
    };
    this.tasks.set(task.id, task);
    if (slaMs && slaMs > 0) {
      await this.queue.scheduleTimeout(task.id, slaMs);
    }
    return task;
  }

  async listTasks(roleName?: string, status: TaskStatus = "pending"): Promise<WorkflowTask[]> {
    return [...this.tasks.values()].filter(
      (t) => t.status === status && (!roleName || t.roleName === roleName),
    );
  }

  async decideTask(taskId: string, decision: "approved" | "rejected", actor = "system"): Promise<WorkflowTask | null> {
    const task = this.tasks.get(taskId);
    if (!task || task.status !== "pending") {
      return null;
    }
    task.status = decision;
    task.decidedBy = actor;
    task.decidedAt = new Date().toISOString();
    await this.queue.cancelTimeout(task.id);
    const run = this.runs.get(task.runId);
    if (run) {
      run.status = decision === "approved" ? "completed" : "cancelled";
      run.updatedAt = new Date().toISOString();
    }
    return task;
  }

  async timeoutTask(taskId: string): Promise<WorkflowTask | null> {
    const task = this.tasks.get(taskId);
    if (!task || task.status !== "pending") {
      return null;
    }
    task.status = "timeout";
    task.decidedBy = "sla-timer";
    task.decidedAt = new Date().toISOString();
    await this.queue.cancelTimeout(task.id);
    const run = this.runs.get(task.runId);
    if (run) {
      run.status = "cancelled";
      run.updatedAt = new Date().toISOString();
    }
    return task;
  }

  async triggerEvent(eventName: string, payload: Record<string, unknown> = {}): Promise<{ eventName: string; received: boolean; payload: Record<string, unknown> }> {
    return { eventName, received: true, payload };
  }

  getRun(runId: string): WorkflowRun | undefined {
    return this.runs.get(runId);
  }
}
`
}

func emitWorkflowFile(proj ir.IRProject, filePath string, wf ir.IRFlow) string {
	l := layoutFor(proj)
	pascal := ir.ToPascal(wf.Name)
	camel := ir.ToCamel(wf.Name)
	engineImport := ir.RelativeImport(filePath, l.jsPath(l.workflowEnginePath()))
	infraImport := ir.RelativeImport(filePath, "src/infra/index.js")

	usesLogger := false
	var stepLines strings.Builder
	var approvalNodes []string
	var events []string
	for _, n := range wf.Nodes {
		switch n.Type {
		case "humanApproval":
			roleName := proj.RoleNameByID(n.Props["roleId"])
			approvalNodes = append(approvalNodes, fmt.Sprintf("{ nodeId: %q, roleName: %q }", n.Name, roleName))
			stepLines.WriteString(fmt.Sprintf("  await engine.createApprovalTask(run.id, %q, %q, 24 * 60 * 60 * 1000);\n", n.Name, roleName))
		case "waitForEvent":
			evName := strings.TrimSpace(n.Props["eventName"])
			if evName == "" {
				evName = n.Name
			}
			events = append(events, fmt.Sprintf("%q", evName))
			stepLines.WriteString(fmt.Sprintf("  await engine.triggerEvent(%q, { runId: run.id });\n", evName))
		case "log":
			usesLogger = true
			msg := strings.TrimSpace(n.Props["message"])
			if msg == "" {
				msg = n.Name
			}
			stepLines.WriteString(fmt.Sprintf("  logger.info(%q, { workflow: %q, runId: run.id });\n", msg, wf.Name))
		}
	}

	var b strings.Builder
	b.WriteString(ir.GeneratedHeader)
	b.WriteString(fmt.Sprintf("import type { WorkflowEngine, WorkflowRun } from %q;\n", engineImport))
	if usesLogger {
		b.WriteString(fmt.Sprintf("import { logger } from %q;\n", infraImport))
	}
	b.WriteString("\n")
	b.WriteString(`export const ` + camel + `Meta = {
  name: ` + fmt.Sprintf("%q", wf.Name) + `,
  steps: ` + fmt.Sprintf("%d", len(wf.Nodes)) + `,
  approvalNodes: [` + strings.Join(approvalNodes, ", ") + `],
  events: [` + strings.Join(events, ", ") + `],
} as const;

export async function start` + pascal + `(
  engine: WorkflowEngine,
  input: Record<string, unknown> = {},
): Promise<WorkflowRun> {
  const run = await engine.startRun(` + fmt.Sprintf("%q", wf.Name) + `, input);
`)
	b.WriteString(stepLines.String())
	b.WriteString("  return run;\n}\n")
	return b.String()
}
