import { describe, expect, it } from "vitest";
import type { NotificationEntry } from "@cadenza/app-transport/api";
import { parseTests, recentLines, type TestDone } from "./recentNotifications";

const T = 1_800_000_000_000;
const entry = (o: Partial<NotificationEntry>): NotificationEntry => ({
  id: Math.random().toString(36),
  device: "phone",
  provider: "relay",
  kind: "question",
  title: "Claude Code asks a question",
  body: "On “laptop”.",
  status: "sent",
  created_at: T,
  ...o,
});
const lines = (items: NotificationEntry[], tests: TestDone[] = []) =>
  recentLines([{ id: "home", name: "homelab", items, deviceId: "phone" }], tests).map((l) => {
    const what = l.what.is === "sent" ? l.what.title : l.what.is === "quiet" ? `${l.what.count} quiet` : "test";
    return [what, l.name, l.failed].filter(Boolean).join(" · ");
  });

describe("Recent", () => {
  it("says one notification once, and of several devices what happened on this phone", () => {
    expect(lines([entry({ device: "laptop", status: "failed", error: "x" }), entry({ created_at: T + 200 })])).toEqual([
      "Claude Code asks a question · homelab",
    ]);
    expect(lines([entry({ device: "laptop" }), entry({ status: "failed", error: "device no longer registered; disabled" })])).toEqual([
      "Claude Code asks a question · homelab · disconnected",
    ]);
    // Asked twice is two lines.
    expect(lines([entry({}), entry({ created_at: T + 100 })])).toHaveLength(2);
  });

  it("counts what quiet hours held back, waiting or in a summary", () => {
    const summary = (body: string) => entry({ kind: "summary", title: "While quiet hours were on", body });
    expect(lines([summary("Claude Code asks a question, and 3 more."), entry({ status: "summarized", device: "" })])).toEqual([
      "4 quiet · homelab",
    ]);
    expect(lines([summary("2 notifications are waiting in Cadenza.")])).toEqual(["2 quiet · homelab"]);
    expect(lines([entry({ status: "held", device: "" }), entry({ status: "held", device: "", title: "b" })])).toEqual([
      "2 quiet · homelab",
    ]);
  });

  it("believes the phone about its own test, whatever the server says, also once that server is left", () => {
    const test = { source: "home", name: "homelab", at: T, is: "late" as const };
    expect(lines([entry({ kind: "test", created_at: T + 900 }), entry({ kind: "test", created_at: T - 3_600_000 })], [test])).toEqual([
      "test · homelab · late",
      "test · homelab",
    ]);
    expect(recentLines([], [test])).toMatchObject([{ name: "homelab", failed: "late" }]);
  });

  it("reads only tests it can show", () => {
    expect(parseTests(null)).toEqual([]);
    expect(parseTests("{")).toEqual([]);
    expect(parseTests('[null,{"source":"a","name":"A","at":1,"is":"arrived"},{"source":"a"}]')).toHaveLength(1);
  });
});
