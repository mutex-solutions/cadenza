import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import { archivedLine, sawArchived } from "./archived.ts";

function server(answers: (() => Promise<unknown>)[] = []) {
  const call = vi.fn((_name: string, _opts: unknown) => answers.shift()?.() ?? Promise.resolve({}));
  return {
    client: { call } as unknown as Pick<Client, "call">,
    rows: () => call.mock.calls.map(([, o]) => (o as { body: { rows: object[] } }).body.rows),
  };
}
const row = (id: string, at = 1) => ({ id, archived_by: { agent: "codex", at } });

describe("archivedLine", () => {
  it("says who and when", () => {
    expect(archivedLine({ agent: "claude-code", at: 0 }, 2 * 3_600_000)).toBe("Archived by Claude Code · 2h");
  });
});

describe("sawArchived", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  it("tells the server once about all rows seen together, and only about agents' archiving", async () => {
    const { client, rows } = server();
    sawArchived(client, [row("a"), { id: "mine" }]);
    sawArchived(client, [row("b"), row("a")]);
    await vi.runAllTimersAsync();
    expect(rows()).toEqual([
      [
        { id: "a", at: 1 },
        { id: "b", at: 1 },
      ],
    ]);
    sawArchived(client, [row("a")]);
    await vi.runAllTimersAsync();
    expect(rows()).toHaveLength(1);
    // Archived again later: that has to be seen again.
    sawArchived(client, [row("a", 2)]);
    await vi.runAllTimersAsync();
    expect(rows()[1]).toEqual([{ id: "a", at: 2 }]);
  });

  it("tries again the next time the row shows when the call failed", async () => {
    const { client, rows } = server([() => Promise.reject(new Error("offline"))]);
    sawArchived(client, [row("a")]);
    await vi.runAllTimersAsync();
    sawArchived(client, [row("a")]);
    await vi.runAllTimersAsync();
    expect(rows()).toEqual([[{ id: "a", at: 1 }], [{ id: "a", at: 1 }]]);
  });

  it("sends at most 200 ids in a call", async () => {
    const { client, rows } = server();
    sawArchived(
      client,
      Array.from({ length: 201 }, (_, i) => row(`t${i}`)),
    );
    await vi.runAllTimersAsync();
    expect(rows().map((x) => x.length)).toEqual([200, 1]);
  });
});
