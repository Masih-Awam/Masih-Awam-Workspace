import { LogIn, LogOut, Variable } from "lucide-react";
import type { ParameterGroup } from "@/domain/model";

/**
 * The three kinds, each with its own icon so they can be told apart without a heading: an arrow in for what an
 * action takes, an arrow out for what it hands back, a variable mark for what it keeps to itself.
 */
export const PARAMETER_KINDS: readonly { group: ParameterGroup; label: string; icon: typeof Variable; tone: string }[] = [
  { group: "inputs", label: "Input Parameter", icon: LogIn, tone: "text-sky-500" },
  { group: "outputs", label: "Output Parameter", icon: LogOut, tone: "text-emerald-500" },
  { group: "locals", label: "Local Variable", icon: Variable, tone: "text-muted-foreground" },
];

/** The kinds an owner has: a screen or block gives nothing back, so it has no outputs. */
export const parameterKindsFor = (owner: { kind: string }) =>
  owner.kind === "screen" || owner.kind === "block" ? PARAMETER_KINDS.filter(({ group }) => group !== "outputs") : PARAMETER_KINDS;
