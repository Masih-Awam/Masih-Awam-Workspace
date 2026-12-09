import { describe, expect, it } from "vitest";
import { computeProjectCoverage } from "../../src/domain/coverage";
import { createProject } from "../../src/domain/factories";
import { compileFrontendModel } from "../../src/domain/frontend-model";
import type { TestSuiteElement } from "../../src/domain/model";
import { runTestSuite } from "../../src/domain/test-runner";

describe("Stock Opname staged compiler recovery & 100% low-code coverage", () => {
  it("reproduces undeclared Skus compiler rejection and passes compile, SaveSku mutation, RecomputeSessionCounters, and 100% coverage when repaired", async () => {
    const project = createProject({
      name: "Stock Opname Minyak Goreng",
      description: "",
      kind: "frontend",
      stackId: "react",
      colorId: "blue",
    });

    const broken = compileFrontendModel(
      {
        variables: [{ name: "SkuDraft", type: "text", value: "" }],
        actions: [
          {
            name: "SaveSku",
            steps: [{ assign: [{ to: "Skus", value: "ListAppend(Skus, SkuDraft)" }] }],
          },
        ],
        screens: [{ name: "MasterDataScreen", route: "/master-data", widgets: [] }],
      },
      project,
    );
    expect(broken.problems[0]).toContain('action SaveSku step 1: assign target "Skus" is not a variable, local, output, or input');

    const repaired = compileFrontendModel(
      {
        structures: [
          { name: "Sku", fields: [{ name: "kode", type: "text" }, { name: "nama", type: "text" }] },
          { name: "CountLine", fields: [{ name: "sistem", type: "integer" }, { name: "fisik", type: "integer" }, { name: "status", type: "text" }] },
        ],
        variables: [
          { name: "Skus", type: "list:Sku", value: [] },
          { name: "SkuDraft", type: "Sku", value: { kode: "SKU-001", nama: "Minyak Goreng 1L" } },
          {
            name: "CountLines",
            type: "list:CountLine",
            value: [
              { sistem: 10, fisik: 10, status: "Sesuai" },
              { sistem: 20, fisik: 18, status: "Selisih" },
            ],
          },
          { name: "TotalLines", type: "integer", value: 0 },
          { name: "VarianceLines", type: "integer", value: 0 },
        ],
        actions: [
          {
            name: "SaveSku",
            inputs: [{ name: "RejectEmpty", type: "boolean" }],
            outputs: [{ name: "SavedCount", type: "integer" }],
            steps: [
              {
                if: "RejectEmpty",
                then: [{ assign: [{ to: "SavedCount", value: "Length(Skus)" }] }, { feedback: "\"Kode wajib diisi\"", kind: "error" }],
                else: [
                  { assign: [{ to: "Skus", value: "ListAppend(Skus, SkuDraft)" }, { to: "SavedCount", value: "Length(Skus)" }] },
                  { feedback: "\"SKU tersimpan\"", kind: "success" },
                ],
              },
            ],
          },
          {
            name: "RecomputeSessionCounters",
            inputs: [{ name: "Lines", type: "list:CountLine" }],
            outputs: [
              { name: "TotalOut", type: "integer" },
              { name: "VarianceOut", type: "integer" },
            ],
            steps: [
              { assign: [{ to: "TotalLines", value: "0" }, { to: "VarianceLines", value: "0" }] },
              {
                forEach: "Lines",
                steps: [
                  { assign: [{ to: "TotalLines", value: "TotalLines + 1" }] },
                  {
                    if: "ForEach1.Current.fisik <> ForEach1.Current.sistem",
                    then: [{ assign: [{ to: "VarianceLines", value: "VarianceLines + 1" }] }],
                    else: [{ log: "\"Match\"" }],
                  },
                ],
              },
              { assign: [{ to: "TotalOut", value: "TotalLines" }, { to: "VarianceOut", value: "VarianceLines" }] },
            ],
          },
        ],
        screens: [
          {
            name: "Home",
            route: "/",
            widgets: [
              { type: "text", name: "Title", props: { text: "Master Data SKU" } },
            ],
          },
        ],
        testSuites: [
          {
            name: "SaveSkuSuite",
            layer: "logic",
            target: "SaveSku",
            cases: [
              {
                name: "rejects empty kode branch",
                inputs: { RejectEmpty: true },
                assertions: [
                  { kind: "succeeded", operator: "eq", expected: "true" },
                  { kind: "outputField", target: "SavedCount", operator: "eq", expected: "0" },
                ],
              },
              {
                name: "appends valid SKU to Skus",
                inputs: { RejectEmpty: false },
                assertions: [
                  { kind: "succeeded", operator: "eq", expected: "true" },
                  { kind: "outputField", target: "SavedCount", operator: "eq", expected: "1" },
                ],
              },
            ],
          },
          {
            name: "RecomputeSessionCountersSuite",
            layer: "logic",
            target: "RecomputeSessionCounters",
            cases: [
              {
                name: "counts total and variance across matching and differing rows",
                inputs: {
                  Lines: [
                    { sistem: 10, fisik: 10, status: "Sesuai" },
                    { sistem: 20, fisik: 18, status: "Selisih" },
                  ],
                },
                assertions: [
                  { kind: "succeeded", operator: "eq", expected: "true" },
                  { kind: "outputField", target: "TotalOut", operator: "eq", expected: "2" },
                  { kind: "outputField", target: "VarianceOut", operator: "eq", expected: "1" },
                ],
              },
            ],
          },
          {
            name: "HomeSuite",
            layer: "interface",
            target: "Home",
            cases: [{ name: "renders heading" }],
          },
        ],
      },
      project,
    );

    expect(repaired.problems).toEqual([]);
    const p2 = { ...project, elements: repaired.elements, folders: repaired.folders };
    const suites = p2.elements.filter((e): e is TestSuiteElement => e.kind === "testSuite");
    expect(suites).toHaveLength(3);

    const results: Record<string, Awaited<ReturnType<typeof runTestSuite>>> = {};
    for (const s of suites) {
      const r = await runTestSuite(p2, [p2], s);
      results[s.id] = r;
      expect(r.cases.length).toBeGreaterThan(0);
      expect(r.cases.filter((c) => !c.passed)).toEqual([]);
    }

    const cov = computeProjectCoverage(p2, results);
    expect({ exactPass: cov.exactPass, targets: cov.targets, nodes: cov.nodes, branches: cov.branches }).toEqual({
      exactPass: true,
      targets: expect.objectContaining({ pct: 100 }),
      nodes: expect.objectContaining({ pct: 100 }),
      branches: expect.objectContaining({ pct: 100 }),
    });
  });
});
