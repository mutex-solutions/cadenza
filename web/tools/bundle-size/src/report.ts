// The size report: the PR comment and the CI job summary.
import { KB } from "./baseline.ts";
import type { BudgetResult } from "./budgets.ts";
import { groupDeltas, type Row } from "./compare.ts";
import type { Measurement } from "./measure.ts";

/** Marks the sticky PR comment, so CI edits it instead of adding another. */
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
    ? [`| ${r.known.length} files over budget from before the check | listed in \`web/size-baseline.txt\` | |`]
    : [];
  return [
    "| Budget (Brotli) | Size | Limit |",
    "|---|--:|--:|",
    ...totals.map((s) => `| ${s.key} | ${kb(s.size)} | ${kb(s.limit)}${s.size > s.limit ? " ❌" : ""} |`),
    ...known,
  ];
}

function groupTable(rows: Row[]): string[] {
  const before = new Map<string, number>();
  for (const r of rows) before.set(r.group, (before.get(r.group) ?? 0) + r.before);
  return [
    "| Group | main | this PR | Δ |",
    "|---|--:|--:|--:|",
    ...[...groupDeltas(rows)].map(([g, d]) => {
      const b = before.get(g) ?? 0;
      return `| ${g} | ${kb(b)} | ${kb(b + d)} | ${signed(d)} |`;
    }),
  ];
}

function fileTable(input: ReportInput): string[] {
  const gzip = new Map(input.head.files.map((f) => [f.key, f.gzip]));
  const compared = input.rows.length > 0;
  const rows: Row[] = compared
    ? input.rows
    : input.head.files.map((f) => ({ key: f.key, group: f.group, before: 0, after: f.brotli, delta: 0 }));
  return [
    "| File | Group | main (br) | this PR (br) | Δ | gzip |",
    "|---|---|--:|--:|--:|--:|",
    ...rows.map((r) => {
      const g = gzip.get(r.key);
      return `| \`${r.key}\` | ${r.group} | ${compared ? kb(r.before) : "–"} | ${kb(r.after)} | ${compared ? signed(r.delta) : "–"} | ${g === undefined ? "–" : kb(g)} |`;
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
    out.push("`web/size-baseline.txt` can shrink (`pnpm size:baseline`):", ...input.budgets.stale.map((s) => `- ${s}`), "");
  }
  out.push("<details><summary>Every file</summary>", "", ...fileTable(input), "", "</details>", "");
  return out.join("\n");
}
