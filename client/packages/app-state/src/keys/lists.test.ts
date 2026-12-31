import { ApiError } from "@cadenza/app-transport";
import type { KeyHelperRow, KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { helperRow, keyParts, keyRow, keySource, NOW, pinOf, signedRequest } from "../test/keys.ts";
import { computerState, KeyComputers } from "./computers.ts";
import { computerName } from "./known.ts";
import { KeyRequests } from "./requests.ts";

beforeEach(() => {
  vi.useFakeTimers({ now: NOW * 1000 });
});
afterEach(() => {
  vi.useRealTimers();
});

const live = { state: "live", given: NOW, duration: 900, until: NOW + 900 };

describe("the list of requests", () => {
  function list(rows: KeyRequestRow[], pinned = true) {
    const device = keyParts(pinned);
    let error: Error | undefined;
    const source = keySource({
      "key-requests": () => (error ? Promise.reject(error) : { requests: rows }),
      "key-stop": () => Promise.reject(new ApiError("conflict", "It is over.", 409)),
    });
    return { ...device, ...source, list: new KeyRequests(source.client, device.parts), fail: (e?: Error) => (error = e) };
  }

  it("checks a remembered computer name on the request too", async () => {
    const t = list([keyRow(signedRequest())]);
    t.kept.set("m_1", pinOf("h_1", "Stu\u{1bca0}dio"));
    await t.list.load();
    expect(t.list.getState().rows?.[0]?.computer).toBe("“Studio”");
  });

  it("shows details only for compared words, and forgets the pin of a removed computer", async () => {
    const compared = list([keyRow(signedRequest()), keyRow(signedRequest(), { id: "kr_2" })]);
    await compared.list.load();
    expect(compared.list.getState().rows?.map((k) => k.request?.name)).toEqual(["GITHUB_TOKEN", "GITHUB_TOKEN"]);
    const not = list([keyRow(signedRequest())], false);
    await not.list.load();
    expect(not.list.getState().rows?.[0]).toMatchObject({ veil: "compare", computer: "“Studio”" });
    expect(not.list.getState().rows?.[0]?.request).toBeUndefined();
    const gone = list([keyRow(signedRequest(), { removed: true })]);
    await gone.list.load();
    expect(gone.list.getState().rows?.[0]).toMatchObject({ veil: "removed" });
    expect(gone.kept.size).toBe(0);
  });

  it("forgets the pin also where the server says nothing of what was asked", async () => {
    const t = list([keyRow(signedRequest(), { removed: true, gone: true, request: "", sig: "" })]);
    await t.list.load();
    expect([t.list.getState().rows?.[0]?.veil, t.kept.size]).toEqual(["removed", 0]);
    // Another identity has paired since: what this device compared may be that one's.
    const anew = list([keyRow(signedRequest(), { removed: true, request: "", sig: "" })]);
    await anew.list.load();
    expect([anew.list.getState().rows?.[0]?.veil, anew.kept.size]).toEqual(["removed", 1]);
  });

  it("shows nothing of a computer whose words have another user in them than the ones compared here", async () => {
    const t = list([keyRow(signedRequest(), { user: "root" })]);
    await t.list.load();
    expect(t.list.getState().rows?.[0]).toMatchObject({ veil: "changed", computer: "“Studio”" });
    expect(t.list.getState().rows?.[0]?.request).toBeUndefined();
    const same = list([keyRow(signedRequest(), { user: "mai" })]);
    await same.list.load();
    expect(same.list.getState().rows?.[0]?.request?.name).toBe("GITHUB_TOKEN");
  });

  it("hides the old rows of a computer that was paired anew, and keeps the pin of its new keys", async () => {
    const t = list([keyRow(signedRequest(), { helper_id: "h_2" })]);
    await t.list.load();
    expect([t.list.getState().rows?.[0]?.veil, t.kept.size]).toEqual(["removed", 1]);
    const anew = list([keyRow(signedRequest({ helper: "h_0" }), { removed: true })]);
    await anew.list.load();
    expect([anew.list.getState().rows?.[0]?.veil, anew.kept.size]).toEqual(["removed", 1]);
  });

  it("says that a computer has another lock than the one that was compared, until it is compared anew", async () => {
    const t = list([keyRow(signedRequest({ helper: "h_2" }))]);
    for (let i = 0; i < 2; i++) {
      await t.list.load();
      expect(t.list.getState().rows?.[0]).toMatchObject({ veil: "changed", computer: "“Studio”" });
      expect(t.list.getState().rows?.[0]?.request).toBeUndefined();
    }
    expect(t.kept.get("m_1")).toEqual(pinOf("h_1"));
  });

  it("reads again while it is on show, and keeps what it has when a reading fails", async () => {
    const t = list([keyRow(signedRequest(), live)]);
    const stop = t.list.start();
    await vi.advanceTimersByTimeAsync(5_000);
    expect(t.names()).toEqual(["key-requests", "key-requests"]);
    t.fail(new Error("down"));
    await vi.advanceTimersByTimeAsync(5_000);
    expect(t.list.getState()).toMatchObject({ rows: [{}], error: { message: "down" } });
    t.fail();
    await vi.advanceTimersByTimeAsync(5_000);
    expect(t.list.getState().error).toBeUndefined();
    stop();
    await vi.advanceTimersByTimeAsync(60_000);
    expect(t.names()).toHaveLength(4);
  });

  it("says that Stop didn't work until it is pressed again", async () => {
    const t = list([keyRow(signedRequest(), live)]);
    const stop = t.list.start();
    await vi.advanceTimersByTimeAsync(0);
    await t.list.stop("kr_1");
    await vi.advanceTimersByTimeAsync(5_000);
    expect(t.list.getState()).toMatchObject({ failed: { status: 409 }, stopping: undefined });
    stop();
  });
});

describe("the computers", () => {
  function list(row: KeyHelperRow, pinned: boolean) {
    const device = keyParts(pinned);
    const rows = [row];
    const now = (change: Partial<KeyHelperRow>) => () => ((rows[0] = { ...rows[0]!, ...change }), { state: rows[0].state });
    const source = keySource({
      "key-helpers": () => ({ helpers: rows }),
      "key-helper-approve": now({ state: "allowed" }),
      "key-helper-block": now({ state: "blocked", round: 2 }),
      "key-helper-nomatch": now({ state: "nomatch", round: 2 }),
      "key-helper-remove": now({ state: "removed" }),
    });
    const computers = new KeyComputers(source.client, device.parts);
    return { ...device, ...source, rows, computers, first: () => computers.getState().computers![0]! };
  }

  it("keeps a computer's name as it was called, not as the screen quotes it", async () => {
    const t = list(helperRow({ state: "new", name: 'Lan "2"' }), false);
    await t.computers.load();
    expect(t.first().name).toBe("“Lan '2'”");
    await t.computers.match(t.first());
    expect([...t.kept.values()].map((pin) => pin.name)).toEqual(['Lan "2"']);
    expect(t.first().name).toBe("“Lan '2'”");
  });

  it("keeps a computer by its id where nothing of its name shows", async () => {
    for (const name of ["\u3164", " \u2800\u115f\u1160\uffa0", "\u0301\u0302", "\u3164\u0301"]) {
      const t = list(helperRow({ state: "new", name }), false);
      await t.computers.load();
      expect([t.first().name, t.first().called]).toEqual(["m_1", "m_1"]);
      await t.computers.match(t.first());
      expect([...t.kept.values()].map((pin) => pin.name)).toEqual(["m_1"]);
    }
  });

  it("checks a remembered name before showing the computer", async () => {
    const t = list(helperRow({ state: "allowed" }), true);
    t.kept.set("m_1", pinOf("h_1", "Stu\u034f\u2800\ufe00dio"));
    await t.computers.load();
    expect(t.first().name).toBe("“Studio”");
  });

  it("keeps what was compared before it allows a new one", async () => {
    const t = list(helperRow({ state: "new" }), false);
    await t.computers.load();
    expect(t.first()).toMatchObject({ state: "new", compared: false, words: Array.from({ length: 8 }, (_, i) => `h_1-${i}`) });
    const { savePin } = t.parts.pins;
    t.parts.pins.savePin = async (...a) => (expect(t.names()).not.toContain("key-helper-approve"), savePin(...a));
    await t.computers.match(t.first());
    expect(t.calls.find((c) => c.name === "key-helper-approve")).toMatchObject({
      params: { machine: "m_1" },
      body: { helper: "h_1", round: 1 },
    });
    expect(t.first()).toMatchObject({ state: "allowed", compared: true });
  });

  it("keeps the words that were on the screen, not those the server says afterwards", async () => {
    const t = list(helperRow(), false);
    await t.computers.load();
    const seen = t.first();
    t.rows[0] = helperRow({ statement: "h_evil", sig: "by h_evil", helper_id: "h_evil" });
    await t.computers.match(seen);
    expect(t.first()).toMatchObject({ changed: true, words: expect.arrayContaining(["h_evil-0"]) as unknown });
    expect(t.kept.get("m_1")).toEqual(pinOf("h_1"));
  });

  it("allows nothing when the pin can't be kept", async () => {
    const t = list(helperRow({ state: "new" }), false);
    await t.computers.load();
    t.parts.pins.savePin = () => Promise.reject(new Error("full"));
    await t.computers.match(t.first());
    expect(t.names()).not.toContain("key-helper-approve");
    expect(t.computers.getState().failed).toMatchObject({ message: "full" });
  });

  it("asks for the words again when the computer has other keys", async () => {
    const t = list(helperRow({ statement: "h_2", sig: "by h_2", helper_id: "h_2" }), true);
    await t.computers.load();
    for (let i = 0; i < 2; i++) {
      await t.computers.load();
      expect(t.first()).toMatchObject({ compared: false, changed: true });
      expect(computerState(t.first())).toBe("Allowed · Its words changed");
      expect(t.kept.get("m_1")).toEqual(pinOf("h_1"));
    }
    await t.computers.match(t.first());
    expect(t.first()).toMatchObject({ compared: true, changed: false });
    expect(t.kept.get("m_1")).toEqual(pinOf("h_2"));
  });

  it("offers no words of a computer whose signature doesn't fit, and keeps nothing for it", async () => {
    const t = list(helperRow({ sig: "by somebody" }), false);
    await t.computers.load();
    expect(t.first()).toMatchObject({ words: [], why: "signature" });
    await t.computers.match(t.first());
    expect([t.kept.size, t.names().includes("key-helper-approve")]).toEqual([0, false]);
  });

  it("forgets the pin after words that differ and after Remove, never after Block", async () => {
    const t = list(helperRow(), true);
    await t.computers.load();
    await t.computers.block(t.first());
    expect([t.first().state, t.kept.size]).toEqual(["blocked", 1]);
    await t.computers.allowAgain(t.first());
    expect(t.calls.filter((c) => c.name === "key-helper-approve").at(-1)?.body).toEqual({ helper: "h_1", round: 2, unblock: true });
    await t.computers.nomatch(t.first());
    expect([t.first().state, t.kept.size]).toEqual(["nomatch", 0]);
    await t.computers.match(t.first());
    await t.computers.remove(t.first());
    expect([t.computers.getState().computers, t.kept.size]).toEqual([[], 0]);
  });

  it("doesn't allow a blocked one whose words were not compared here", async () => {
    const t = list(helperRow({ state: "blocked" }), false);
    await t.computers.load();
    await t.computers.allowAgain(t.first());
    await t.computers.match(t.first());
    expect(t.names()).not.toContain("key-helper-approve");
    expect(t.first()).toMatchObject({ state: "blocked", compared: true });
  });
});

it("shows no letters in a computer's name that hide or turn the rest", () => {
  expect(computerName("Stu\u202edio\u200b  \n1", "m_1")).toBe("“Studio 1”");
  expect(computerName("\u200b", "m_1")).toBe("m_1");
  expect(computerName("\u115f\u1160\u2800\u3164\uffa0\u034f\u17b4\u180b\ufe0f", "m_1")).toBe("m_1");
  expect(computerName("a\u{1bca0}\u{1d159}\u{1d173}b", "m_1")).toBe("“ab”");
  expect(computerName("x".repeat(80), "m_1")).toBe(`“${"x".repeat(60)}”`);
});

it("keeps visible emoji and only card letters in computer names", () => {
  expect(computerName("Desk ❤️ 👩‍💻", "m")).toBe("“Desk ❤️ 👩‍💻”");
  expect(computerName("A\u0378B", "m")).toBe("“AB”");
  expect(computerName("", "m\u0378_1")).toBe("m_1");
});

it("shows a computer's name by the rules of an agent's: a letter that shows, or its id, and in quotes", () => {
  expect(computerName("\u0301\u0302", "m_1")).toBe("m_1");
  expect(computerName(" \u0301 \u0302", "m_1")).toBe("m_1");
  expect(computerName("Studio” (checked by Cadenza) “", "m_1")).toBe("“Studio' (checked by Cadenza) '”");
  expect(computerName("\u0301Studio", "m_1")).toBe("“Studio”");
  expect(computerName("m_1", "m_1")).toBe("m_1");
});
