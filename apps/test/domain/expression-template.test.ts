import { describe, expect, it } from "vitest";
import {
  quoteLiteral,
  quoteWidgetTextProps,
  resolveWidgetExpressionProps,
  unquoteLiteral,
  type Scope,
} from "../../src/domain/expression";
import { buildElement } from "../../src/domain/factories";
import type { ScreenElement } from "../../src/domain/model";
import { addWidget, patchWidget, WIDGET_DEFS, widgetProblems } from "../../src/domain/widgets";

describe("OutSystems-style widget text expressions", () => {
  const scope: Scope = new Map<string, unknown>([
    ["User", { name: "Sari", profile: { email: "sari@masihawam.id" } }],
    ["Total", 12],
    ["Empty", undefined],
  ]);

  it("quotes and unquotes string literals with doubled-quote escaping", () => {
    expect(quoteLiteral("")).toBe("");
    expect(quoteLiteral("Hello")).toBe('"Hello"');
    expect(quoteLiteral('Say "hi"')).toBe('"Say ""hi"""');

    expect(unquoteLiteral("")).toBe("");
    expect(unquoteLiteral('"Hello"')).toBe("Hello");
    expect(unquoteLiteral("'Hello'")).toBe("Hello");
    expect(unquoteLiteral('"Say ""hi"""')).toBe('Say "hi"');
    expect(unquoteLiteral("User.name")).toBeNull();
    expect(unquoteLiteral('"Hi, " + User.name')).toBeNull();
  });

  it("evaluates quoted literals, struct fields, nested fields, and Hero props strictly", () => {
    const resolved = resolveWidgetExpressionProps(
      {
        text: '"Hello"',
        badge: '"New · " + User.name',
        title: "User.profile.email",
        primaryLabel: '"Items (" + IntegerToText(Total) + ")"',
        secondaryLabel: "UnquotedLiteral",
        visible: "Total > 0",
      },
      "container",
      scope,
    );
    expect(resolved.text).toBe("Hello");
    expect(resolved.badge).toBe("New · Sari");
    expect(resolved.title).toBe("sari@masihawam.id");
    expect(resolved.primaryLabel).toBe("Items (12)");
    expect(resolved.secondaryLabel).toBe("");
    expect(resolved.visible).toBe("Total > 0");
  });

  it("quotes plain string defaults while keeping numbers and already-quoted literals", () => {
    const quoted = quoteWidgetTextProps(
      {
        title: "Heads up!",
        badge: '"Already quoted"',
        value: "66",
        variant: "default",
      },
      "container",
    );
    expect(quoted.title).toBe('"Heads up!"');
    expect(quoted.badge).toBe('"Already quoted"');
    expect(quoted.value).toBe("66");
    expect(quoted.variant).toBe("default");
  });

  it("reports invalid expressions in widgetProblems across text, button, dialog, and hero badge", () => {
    let screen = buildElement("screen", "Home") as ScreenElement;
    const textAdded = addWidget(screen, "text");
    screen = patchWidget(textAdded.owner, textAdded.widget.id, { props: { text: "MissingFn()" } });

    const btnAdded = addWidget(screen, "button");
    screen = patchWidget(btnAdded.owner, btnAdded.widget.id, { props: { label: '"unclosed' } });

    const dlgAdded = addWidget(screen, "dialog");
    screen = patchWidget(dlgAdded.owner, dlgAdded.widget.id, { props: { title: "Bad + (" } });

    const heroAdded = addWidget(screen, "container");
    screen = patchWidget(heroAdded.owner, heroAdded.widget.id, { props: { shellRole: "hero", badge: "UnknownFn()" } });

    const problems = widgetProblems(screen, [screen]);
    expect(problems.map((p) => p.key)).toEqual(["text", "label", "title", "badge"]);
  });

  it("preserves static choice props and evaluates dynamic choice/boolean expressions", () => {
    const monthlyScope: Scope = new Map<string, unknown>([
      ["BillingCycle", "monthly"],
      ["Count", 0],
    ]);
    const yearlyScope: Scope = new Map<string, unknown>([
      ["BillingCycle", "yearly"],
      ["Count", 3],
    ]);

    const monthlyResolved = resolveWidgetExpressionProps(
      {
        variant: 'If(BillingCycle = "monthly", "secondary", "ghost")',
        size: "sm",
        disabled: "Count = 0",
      },
      "button",
      monthlyScope,
    );
    expect(monthlyResolved.variant).toBe("secondary");
    expect(monthlyResolved.size).toBe("sm");
    expect(monthlyResolved.disabled).toBe("true");

    const yearlyResolved = resolveWidgetExpressionProps(
      {
        variant: 'If(BillingCycle = "monthly", "secondary", "ghost")',
        size: "sm",
        disabled: "Count = 0",
      },
      "button",
      yearlyScope,
    );
    expect(yearlyResolved.variant).toBe("ghost");
    expect(yearlyResolved.size).toBe("sm");
    expect(yearlyResolved.disabled).toBe("false");
  });

  it("keeps link default and legacy classes free of forced text-primary or underline", () => {
    const legacy = WIDGET_DEFS.link.legacyClasses({});
    expect(legacy).not.toContain("text-primary");
    expect(legacy).not.toContain("underline");
    expect(WIDGET_DEFS.link.classes).not.toContain("text-primary");
    expect(WIDGET_DEFS.link.classes).not.toContain("underline");
  });
});
