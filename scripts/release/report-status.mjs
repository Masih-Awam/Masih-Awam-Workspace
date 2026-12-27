#!/usr/bin/env node
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

export const REQUIRED_CONTEXTS = ["Frontend Fast Check", "Backend Fast Check"];
export const VALIDATION_JOBS = [
  "resolve-version",
  "test-frontend",
  "test-backend",
  "release-gates",
  "connector-sqlite",
  "connector-postgres",
  "connector-mysql",
  "connector-mariadb",
  "e2e-connectivity",
  "build-release",
];
export const MAX_DESCRIPTION_LENGTH = 140;

export function parseArgs(argv) {
  const args = {};
  for (let i = 0; i < argv.length; i += 1) {
    const key = argv[i];
    if (!key.startsWith("--")) throw new Error(`unexpected argument: ${key}`);
    const value = argv[i + 1];
    if (value === undefined || value.startsWith("--")) throw new Error(`missing value for ${key}`);
    args[key.slice(2)] = value;
    i += 1;
  }
  return args;
}

export function validateTargetSha(sha) {
  if (typeof sha !== "string" || !/^[0-9a-f]{40}$/i.test(sha.trim())) {
    throw new Error(`invalid target SHA: ${JSON.stringify(sha)}`);
  }
  return sha.trim().toLowerCase();
}

export function validateRepository(repository) {
  if (typeof repository !== "string" || !/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/.test(repository)) {
    throw new Error(`invalid repository: ${JSON.stringify(repository)}`);
  }
  return repository;
}

export function truncateDescription(text) {
  const normalized = String(text ?? "").replace(/\s+/g, " ").trim();
  if (normalized.length <= MAX_DESCRIPTION_LENGTH) return normalized;
  return `${normalized.slice(0, MAX_DESCRIPTION_LENGTH - 3)}...`;
}

export function aggregateValidation(needs) {
  if (!needs || typeof needs !== "object" || Array.isArray(needs)) {
    throw new Error("NEEDS_JSON must be a JSON object");
  }
  const notGreen = [];
  for (const job of VALIDATION_JOBS) {
    const result = needs[job]?.result;
    if (result !== "success") notGreen.push(`${job}=${result ?? "missing"}`);
  }
  if (notGreen.length === 0) {
    return {
      state: "success",
      failedJobs: [],
      description: `All ${VALIDATION_JOBS.length} validation jobs passed (fail-closed aggregate)`,
    };
  }
  return {
    state: "failure",
    failedJobs: notGreen,
    description: truncateDescription(`Validation not green: ${notGreen.join(", ")}`),
  };
}

export function buildStatusTargetUrl({ repository, runId, runAttempt }) {
  if (!runId) return `https://github.com/${repository}/actions`;
  const attemptPath = runAttempt ? `/attempts/${runAttempt}` : "";
  return `https://github.com/${repository}/actions/runs/${runId}${attemptPath}`;
}

export function buildStatusPayloads({ repository, evaluation, runId, runAttempt, ref }) {
  const runSuffix = runId
    ? ` (run ${runId}${runAttempt ? ` attempt ${runAttempt}` : ""}${ref ? `, ${ref}` : ""})`
    : "";
  const description = truncateDescription(`${evaluation.description}${runSuffix}`);
  const target_url = buildStatusTargetUrl({ repository, runId, runAttempt });
  return REQUIRED_CONTEXTS.map((context) => ({
    state: evaluation.state,
    context,
    description,
    target_url,
  }));
}

export async function postCommitStatuses({
  token,
  repository,
  sha,
  evaluation,
  runId = "",
  runAttempt = "",
  ref = "",
  fetchFn = globalThis.fetch,
  apiBase = "https://api.github.com",
}) {
  if (!token) throw new Error("GITHUB_TOKEN is required to report required commit statuses");
  const validatedSha = validateTargetSha(sha);
  const validatedRepository = validateRepository(repository);
  const payloads = buildStatusPayloads({ repository: validatedRepository, evaluation, runId, runAttempt, ref });
  const headers = {
    Accept: "application/vnd.github+json",
    Authorization: `Bearer ${token}`,
    "Content-Type": "application/json",
    "X-GitHub-Api-Version": "2022-11-28",
    "User-Agent": "masih-awam-workspace-ci-status",
  };
  const posted = [];
  for (const payload of payloads) {
    const url = `${apiBase}/repos/${validatedRepository}/statuses/${validatedSha}`;
    const res = await fetchFn(url, { method: "POST", headers, body: JSON.stringify(payload) });
    if (!res.ok) {
      const text = await res.text().catch(() => "");
      throw new Error(`GitHub commit status API failed for ${payload.context} with HTTP ${res.status}: ${text.slice(0, 300)}`);
    }
    const body = await res.json().catch(() => null);
    posted.push({ context: payload.context, state: payload.state, id: body?.id ?? null, url: body?.url ?? null });
  }
  return posted;
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const sha = validateTargetSha(args.sha ?? process.env.GITHUB_SHA ?? "");
  const repository = validateRepository(args.repository ?? process.env.GITHUB_REPOSITORY ?? "");
  const runId = args["run-id"] ?? process.env.GITHUB_RUN_ID ?? "";
  const runAttempt = args["run-attempt"] ?? process.env.GITHUB_RUN_ATTEMPT ?? "";
  const ref = args.ref ?? process.env.GITHUB_REF ?? "";

  let evaluation;
  let aggregateError = null;
  try {
    evaluation = aggregateValidation(JSON.parse(process.env.NEEDS_JSON ?? ""));
  } catch (error) {
    aggregateError = error;
    evaluation = {
      state: "failure",
      failedJobs: ["aggregate-error"],
      description: truncateDescription(`Validation aggregate error: ${error instanceof Error ? error.message : String(error)}`),
    };
  }

  const posted = await postCommitStatuses({
    token: process.env.GITHUB_TOKEN,
    repository,
    sha,
    evaluation,
    runId,
    runAttempt,
    ref,
  });
  process.stdout.write(`${JSON.stringify({ sha, state: evaluation.state, statuses: posted })}\n`);
  if (aggregateError) throw aggregateError;
  if (evaluation.state !== "success") {
    throw new Error(`validation aggregate is ${evaluation.state}: ${evaluation.failedJobs.join(", ")}`);
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(`report-status: ${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
  });
}
