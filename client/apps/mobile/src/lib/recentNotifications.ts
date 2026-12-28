/** Settings → Notifications → Recent: what each server sent, and what became of this phone's own tests, as one list. */
import type { NotificationEntry } from "@cadenza/app-transport/api";

/** A test this phone asked for. It names its server itself: the line stays right when that server is left. */
export interface TestDone {
  source: string;
  name: string;
  at: number;
  is: "arrived" | "late" | "cant";
}

/** How many tests the phone keeps. */
export const TESTS_KEPT = 10;

export function parseTests(text: string | null): TestDone[] {
  try {
    const list: unknown = JSON.parse(text ?? "[]");
    if (!Array.isArray(list)) return [];
    return list.filter(
      (t: Partial<TestDone> | null): t is TestDone =>
        typeof t?.source === "string" &&
        typeof t.name === "string" &&
        typeof t.at === "number" &&
        (t.is === "arrived" || t.is === "late" || t.is === "cant"),
    );
  } catch {
    return [];
  }
}

export interface RecentLine {
  key: string;
  /** test: this phone's or another device's. quiet: count came during quiet hours. */
  what: { is: "test" } | { is: "quiet"; count: number } | { is: "sent"; title: string };
  source: string;
  name: string;
  at: number;
  failed?: "disconnected" | "late" | "cant";
}

interface SourceLog {
  id: string;
  name: string;
  items: readonly NotificationEntry[];
  /** This phone's id there. */
  deviceId: string | null;
}

const LINES = 10;
/** The same notification to several devices is logged within this time. */
const TOGETHER_MS = 30_000;
/** A server's clock may be off by this much from the phone's. */
const CLOCKS_MS = 120_000;
/** Kept back by quiet hours; "summarized" once their summary went out. */
const HELD = ["held", "summarizing", "delivered", "summarized"];

/** The newest lines of all sources. */
export function recentLines(logs: readonly SourceLog[], tests: readonly TestDone[]): RecentLine[] {
  const own = tests.map((t): RecentLine => ({
    key: `test/${t.source}/${t.at}`,
    what: { is: "test" },
    source: t.source,
    name: t.name,
    at: t.at,
    ...(t.is !== "arrived" && { failed: t.is }),
  }));
  const said = logs.flatMap((log) => sourceLines(log, tests));
  return [...own, ...said].sort((a, b) => b.at - a.at).slice(0, LINES);
}

function sourceLines(log: SourceLog, tests: readonly TestDone[]): RecentLine[] {
  const mine = tests.filter((t) => t.source === log.id);
  const sent = log.items.filter((n) => !HELD.includes(n.status));
  const out: RecentLine[] = [];
  for (const group of together(sent)) {
    // This phone knows better than the server what became of its own test.
    if (group[0].kind === "test" && mine.some((t) => Math.abs(t.at - group[0].created_at) < CLOCKS_MS)) continue;
    out.push(line(log, group));
  }
  const waiting = log.items.filter((n) => HELD.includes(n.status) && n.status !== "summarized");
  if (waiting[0]) out.push(quiet(log, waiting[0], waiting.length));
  return out;
}

/** One line for a notification that went to several devices. */
function together(items: readonly NotificationEntry[]): [NotificationEntry, ...NotificationEntry[]][] {
  const groups: [NotificationEntry, ...NotificationEntry[]][] = [];
  for (const n of items) {
    const same = groups.find(
      ([g, ...rest]) =>
        g.kind === n.kind &&
        g.title === n.title &&
        g.body === n.body &&
        Math.abs(g.created_at - n.created_at) < TOGETHER_MS &&
        ![g, ...rest].some((x) => x.device === n.device),
    );
    if (same) same.push(n);
    else groups.push([n]);
  }
  return groups;
}

const quiet = (log: SourceLog, n: NotificationEntry, count: number): RecentLine => ({
  key: `${log.id}/${n.id}`,
  what: { is: "quiet", count },
  source: log.id,
  name: log.name,
  at: n.created_at,
});

function line(log: SourceLog, group: [NotificationEntry, ...NotificationEntry[]]): RecentLine {
  // What happened on this phone counts; without it, whether any device got it.
  const n = group.find((x) => x.device === log.deviceId) ?? group.find((x) => x.status !== "failed") ?? group[0];
  const count = n.kind === "summary" ? summaryCount(n.body) : 0;
  const what: RecentLine["what"] = count ? { is: "quiet", count } : n.kind === "test" ? { is: "test" } : { is: "sent", title: n.title };
  return {
    ...quiet(log, n, count),
    what,
    ...(n.status === "failed" && { failed: n.error?.includes("no longer registered") ? "disconnected" : "cant" }),
  };
}

/** How many a summary stands for: "Claude Code asks a question, and 3 more.", "4 notifications are waiting in Cadenza." */
function summaryCount(body: string): number {
  const more = /, and (\d+) more\.$/.exec(body)?.[1];
  if (more) return Number(more) + 1;
  return Number(/^(\d+) notifications? /.exec(body)?.[1] ?? 1);
}
