// The size report: the PR comment and the CI job summary.
import { KB } from "./baseline.ts";
import type { BudgetResult } from "./budgets.ts";
import { groupTotals, type Row } from "./compare.ts";
import type { Measurement } from "./measure.ts";

/**
 * Marks the sticky PR comment, so CI edits it instead of adding another.
 * @internal Exported for its tests.
 */
export const MARKER = "<!-- cadenza-bundle-size -->";

/** Everything the report shows. rows is empty when there was no build of main to compare with. */
export interface ReportInput {
  head: Measurement;
  rows: Row[];
  budgets: BudgetResult;
  failures: string[];
  reason: string | undefined;
}

const kb = (n: number) => `${(n / KB).toFixed(1)} KB`;
// A change under a tenth of a KB is shown in bytes, so it doesn't read "+0.0 KB".
const SMALL_CHANGE = 100;
const signed = (n: number) => (n === 0 ? "0" : `${n > 0 ? "+" : "−"}${Math.abs(n) < SMALL_CHANGE ? `${Math.abs(n)} B` : kb(Math.abs(n))}`);

function budgetTable(r: BudgetResult): string[] {
  const totals = r.subjects.filter((s) => s.key.startsWith("total:") || s.key.startsWith("font:"));
  const known = r.known.length
    ? [`| ${r.known.length} files over budget from before the check | listed in \`client/size-baseline.txt\` | |`]
    : [];
  return [
    "| Budget (Brotli) | Size | Limit |",
    "|---|--:|--:|",
    ...totals.map((s) => `| ${s.key} | ${kb(s.size)} | ${kb(s.limit)}${s.size > s.limit ? " ❌" : ""} |`),
    ...known,
  ];
}

function groupTable(rows: Row[]): string[] {
  return [
    "| Group | main | this PR | Δ |",
    "|---|--:|--:|--:|",
    ...[...groupTotals(rows)].map(([g, t]) => `| ${g} | ${kb(t.before)} | ${kb(t.after)} | ${signed(t.after - t.before)} |`),
  ];
}

function fileTable(input: ReportInput): string[] {
  const gzip = new Map(input.head.files.map((f) => [f.key, f.gzip]));
  const compared = input.rows.length > 0;
  const rows: Row[] = compared
    ? input.rows
    : input.head.files.map((f) => ({ key: f.key, group: f.group, baseGroup: f.group, before: 0, after: f.brotli, delta: 0 }));
  return [
    "| File | Group | main (br) | this PR (br) | Δ | gzip |",
    "|---|---|--:|--:|--:|--:|",
    ...rows.map((r) => {
      const g = gzip.get(r.key);
      const group = r.baseGroup === r.group ? r.group : `${r.baseGroup} → ${r.group}`;
      return `| \`${r.key}\` | ${group} | ${compared ? kb(r.before) : "–"} | ${kb(r.after)} | ${compared ? signed(r.delta) : "–"} | ${g === undefined ? "–" : kb(g)} |`;
    }),
  ];
}

/** The report as Markdown. */
export function markdown(input: ReportInput): string {
  const ok = input.failures.length === 0;
  const out = [MARKER, "## Bundle size", "", ok ? "✅ Within budget, no unexplained growth." : "❌ The size check failed:", ""];
  for (const f of input.failures) out.push(`- ${f}`);
  if (input.reason) out.push("", `Growth explained in the PR: _${input.reason}_`);
  out.push("", ...budgetTable(input.budgets), "");
  if (input.rows.length) out.push(...groupTable(input.rows), "");
  else out.push("_No build of main to compare with: sizes only._", "");
  if (input.budgets.stale.length) {
    out.push("`client/size-baseline.txt` can shrink (`pnpm size:baseline`):", ...input.budgets.stale.map((s) => `- ${s}`), "");
  }
  out.push("<details><summary>Every file</summary>", "", ...fileTable(input), "", "</details>", "");
  return out.join("\n");
}
