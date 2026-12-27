import assert from "node:assert/strict";
import test from "node:test";
import {
  MAX_DESCRIPTION_LENGTH,
  REQUIRED_CONTEXTS,
  VALIDATION_JOBS,
  aggregateValidation,
  buildStatusPayloads,
  postCommitStatuses,
  truncateDescription,
  validateTargetSha,
} from "../../scripts/release/report-status.mjs";

const SHA = "c3424ad22c07c4be76284cfedc29015b65c4e5cc";

function allGreenNeeds() {
  return Object.fromEntries(VALIDATION_JOBS.map((job) => [job, { result: "success", outputs: {} }]));
}

test("aggregateValidation is a fail-closed aggregate over every validation job", () => {
  const green = aggregateValidation(allGreenNeeds());
  assert.equal(green.state, "success");
  assert.deepEqual(green.failedJobs, []);

  for (const result of ["failure", "cancelled", "skipped", undefined]) {
    const needs = allGreenNeeds();
    if (result === undefined) delete needs["connector-mariadb"];
    else needs["connector-mariadb"] = { result };
    const aggregate = aggregateValidation(needs);
    assert.equal(aggregate.state, "failure");
    assert.ok(aggregate.failedJobs.some((entry) => entry.startsWith("connector-mariadb=")));
  }

  assert.throws(() => aggregateValidation(null), /JSON object/);
  assert.throws(() => aggregateValidation([]), /JSON object/);
});

test("commit status payloads target both required contexts on the exact candidate SHA", async () => {
  const requests = [];
  const posted = await postCommitStatuses({
    token: "test-token",
    repository: "Masih-Awam/Masih-Awam-Workspace",
    sha: SHA.toUpperCase(),
    evaluation: aggregateValidation(allGreenNeeds()),
    runId: "9001",
    runAttempt: "2",
    ref: "refs/heads/dev",
    fetchFn: async (url, init) => {
      requests.push({ url, init, body: JSON.parse(init.body) });
      return {
        ok: true,
        json: async () => ({ id: requests.length, url: `https://api.github.test/statuses/${requests.length}` }),
      };
    },
  });

  assert.equal(requests.length, REQUIRED_CONTEXTS.length);
  assert.deepEqual(requests.map((request) => request.body.context), REQUIRED_CONTEXTS);
  for (const request of requests) {
    assert.equal(request.url, `https://api.github.com/repos/Masih-Awam/Masih-Awam-Workspace/statuses/${SHA}`);
    assert.equal(request.init.method, "POST");
    assert.equal(request.init.headers.Authorization, "Bearer test-token");
    assert.equal(request.body.state, "success");
    assert.ok(request.body.description.length <= MAX_DESCRIPTION_LENGTH);
    assert.equal(request.body.target_url, "https://github.com/Masih-Awam/Masih-Awam-Workspace/actions/runs/9001/attempts/2");
  }
  assert.equal(posted.length, 2);
  assert.equal(posted[0].url, "https://api.github.test/statuses/1");
});

test("failed or truncated aggregates post failure statuses and surface API errors", async () => {
  const needs = allGreenNeeds();
  needs["e2e-connectivity"] = { result: "failure" };
  needs["release-gates"] = { result: "skipped" };
  const evaluation = aggregateValidation(needs);
  assert.equal(evaluation.state, "failure");

  const payloads = buildStatusPayloads({
    repository: "Masih-Awam/Masih-Awam-Workspace",
    evaluation,
    runId: "42",
    runAttempt: "1",
    ref: "refs/heads/dev",
  });
  assert.equal(payloads.length, 2);
  assert.ok(payloads.every((payload) => payload.state === "failure"));
  assert.ok(payloads.every((payload) => payload.description.length <= MAX_DESCRIPTION_LENGTH));
  assert.ok(payloads[0].description.startsWith("Validation not green:"));

  assert.equal(truncateDescription(`${"x".repeat(200)}`).length, MAX_DESCRIPTION_LENGTH);

  await assert.rejects(
    () =>
      postCommitStatuses({
        token: "test-token",
        repository: "Masih-Awam/Masih-Awam-Workspace",
        sha: SHA,
        evaluation,
        fetchFn: async () => ({ ok: false, status: 403, text: async () => "missing statuses:write" }),
      }),
    /HTTP 403/,
  );

  assert.throws(() => validateTargetSha("not-a-sha"), /invalid target SHA/);
  await assert.rejects(
    () =>
      postCommitStatuses({
        token: "",
        repository: "Masih-Awam/Masih-Awam-Workspace",
        sha: SHA,
        evaluation,
        fetchFn: async () => assert.fail("fetch must not run without a token"),
      }),
    /GITHUB_TOKEN is required/,
  );
});
