// Compares a pull request's build with main's: per file, and per group, where
// growth past the limit needs a reason in the PR description.
import { KB } from "./baseline.ts";
import type { Group, Measurement } from "./measure.ts";

/**
 * One file before and after, in Brotli bytes; absent on one side is 0.
 * group is where the file is in this PR, baseGroup where it was on main
 * (the same unless the file moved, say from a lazy chunk to startup).
 */
export interface Row {
  key: string;
  group: Group;
  baseGroup: Group;
  before: number;
  after: number;
  delta: number;
}

/** Rows for every file in either build, largest change first. */
export function compareFiles(base: Measurement, head: Measurement): Row[] {
  const rows = new Map<string, Row>();
  for (const f of base.files) {
    rows.set(f.key, { key: f.key, group: f.group, baseGroup: f.group, before: f.brotli, after: 0, delta: -f.brotli });
  }
  for (const f of head.files) {
    const old = rows.get(f.key);
    const before = old?.before ?? 0;
    rows.set(f.key, {
      key: f.key,
      group: f.group,
      baseGroup: old?.baseGroup ?? f.group,
      before,
      after: f.brotli,
      delta: f.brotli - before,
    });
  }
  return [...rows.values()].sort((a, b) => Math.abs(b.delta) - Math.abs(a.delta) || a.key.localeCompare(b.key));
}

/**
 * Each group's size on main and in this PR. A file counts in its main group
 * before and its PR group after, so a lazy chunk that moves to startup is
 * startup growth; a chunk renamed or split moves bytes within its group.
 */
export function groupTotals(rows: Row[]): Map<Group, { before: number; after: number }> {
  const out = new Map<Group, { before: number; after: number }>();
  const at = (g: Group) => {
    let t = out.get(g);
    if (!t) out.set(g, (t = { before: 0, after: 0 }));
    return t;
  };
  for (const r of rows) {
    at(r.baseGroup).before += r.before;
    at(r.group).after += r.after;
  }
  return out;
}

/**
 * The total change of each group (see groupTotals).
 * @internal Exported for its tests.
 */
export function groupDeltas(rows: Row[]): Map<Group, number> {
  return new Map([...groupTotals(rows)].map(([g, t]) => [g, t.after - t.before]));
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
