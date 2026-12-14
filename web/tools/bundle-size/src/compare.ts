// Compares a pull request's build with main's: per file, and per group, where
// growth past the limit needs a reason in the PR description.
import { KB } from "./baseline.ts";
import type { Group, Measurement } from "./measure.ts";

/** One file before and after, in Brotli bytes; absent on one side is 0. */
export interface Row {
  key: string;
  group: Group;
  before: number;
  after: number;
  delta: number;
}

/** Rows for every file in either build, largest change first. */
export function compareFiles(base: Measurement, head: Measurement): Row[] {
  const rows = new Map<string, Row>();
  for (const f of base.files) rows.set(f.key, { key: f.key, group: f.group, before: f.brotli, after: 0, delta: -f.brotli });
  for (const f of head.files) {
    const before = rows.get(f.key)?.before ?? 0;
    rows.set(f.key, { key: f.key, group: f.group, before, after: f.brotli, delta: f.brotli - before });
  }
  return [...rows.values()].sort((a, b) => Math.abs(b.delta) - Math.abs(a.delta) || a.key.localeCompare(b.key));
}

/** The total change of each group. A chunk renamed or split moves bytes within its group. */
export function groupDeltas(rows: Row[]): Map<Group, number> {
  const out = new Map<Group, number>();
  for (const r of rows) out.set(r.group, (out.get(r.group) ?? 0) + r.delta);
  return out;
}

const GROWTH_LINE = /^[ \t>*-]*size-growth:[ \t]*(\S.*)$/im;

/** The reason given in a PR description on a `size-growth:` line, if any. */
export function growthReason(body: string): string | undefined {
  return GROWTH_LINE.exec(body)?.[1]?.trim();
}

/** Groups that grew more than limitKB; none when the PR explains its growth. */
export function growthFailures(rows: Row[], limitKB: number, prBody: string): string[] {
  if (growthReason(prBody)) return [];
  const out: string[] = [];
  for (const [group, delta] of groupDeltas(rows)) {
    if (delta > limitKB * KB) {
      out.push(
        `${group} files grew by ${(delta / KB).toFixed(1)} KB (more than ${limitKB} KB). If it is worth it, ` +
          "add a line to the PR description: `size-growth: <why>`.",
      );
    }
  }
  return out;
}
