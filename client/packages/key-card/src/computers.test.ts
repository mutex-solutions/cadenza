import { ApiError } from "@cadenza/app-transport";
import type { Admin, KeyHelperRow } from "@cadenza/app-transport/keysApi";
import { describe, expect, it } from "vitest";
import { computerButtons, computerName, Computers, type Computer, type ComputerCalls } from "./computers.ts";
import { keyPins } from "./pin.ts";
import { ownerSteps, playSteps, storyValues, type StoryStep } from "./test/stories.ts";
import { trustingTools } from "./test/trusting.ts";
import type { KeyTools, Pin } from "./types.ts";

const value = (name: string) => storyValues[name] ?? "";
const mine = { account: value("account"), machine: value("machine") };
const params = { machine: mine.machine };
const helper = value("helper");
const row = (over: Partial<KeyHelperRow> = {}): KeyHelperRow => ({
  machine: mine.machine,
  name: "Studio",
  state: "pending",
  round: 1,
  warned: "no",
  statement: value("pair"),
  sig: value("pair_sig"),
  ...over,
});

/** The real pins, and checks that take the example for signed. */
const realPins = (refuse?: Parameters<typeof trustingTools>[0]): KeyTools => ({ ...trustingTools(refuse), pins: keyPins });

type Call = (name: string, options?: { params: { machine: string }; body?: object }) => Promise<unknown>;

/** As the screens make them. */
const callsOf = (call: Call): ComputerCalls => ({
  account: async () => mine.account,
  list: async () => ((await call("key-helpers")) as { helpers: KeyHelperRow[] }).helpers,
  approve: (machine, body) => call("key-helper-approve", { params: { machine }, body }) as ReturnType<ComputerCalls["approve"]>,
  block: (machine, id) => call("key-helper-block", { params: { machine }, body: { helper: id } }),
  remove: (machine) => call("key-helper-remove", { params: { machine } }),
});

const conflict = () => new ApiError("conflict", "It changed meanwhile.", 409);

/** A server with one computer, that refuses what the real one refuses. */
function server(first: KeyHelperRow = row()) {
  const at = { row: first, sent: [] as unknown[], fail: undefined as Error | undefined, hold: undefined as Promise<void> | undefined };
  const call = async (name: string, options?: { params: { machine: string }; body?: Record<string, unknown> }): Promise<unknown> => {
    if (name === "key-helpers") return { helpers: [structuredClone(at.row)] };
    at.sent.push([name, options]);
    await at.hold;
    if (at.fail) throw at.fail;
    const { body } = options ?? {};
    if (name === "key-helper-remove") at.row = { ...at.row, state: "removed", round: at.row.round + 1 };
    if (name === "key-helper-block" && !["approved", "blocked"].includes(at.row.state)) throw conflict();
    if (name === "key-helper-block") at.row = { ...at.row, state: "blocked", round: at.row.round + 1 };
    if (name === "key-helper-approve") {
      const from = body?.unblock ? ["blocked"] : ["pending", "approved"];
      if (body?.round !== at.row.round || !from.includes(at.row.state)) throw conflict();
      at.row = { ...at.row, state: "approved" };
    }
    return { state: at.row.state, warned: at.row.warned };
  };
  const calls = callsOf(call as Call);
  return { at, calls };
}

const pin = (warn: Admin = "no"): Pin => {
  const pair = JSON.parse(value("pair")) as { public: string; server: string; user: string };
  const pub = Uint8Array.from(atob(pair.public.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));
  return { pub, server: pair.server, name: "Desk", user: pair.user, warn };
};

async function open({ first, kept, tools = realPins() }: { first?: KeyHelperRow; kept?: Pin; tools?: KeyTools } = {}) {
  const { at, calls } = server(first);
  if (kept) await tools.pins.savePin(tools.store, mine, kept, "compared");
  const list = new Computers(tools, calls);
  await list.load();
  const only = () => {
    const [c] = list.getState().computers ?? [];
    if (!c) throw new Error("no computer is listed");
    return c;
  };
  return { at, list, tools, only };
}

describe("the buttons of a computer", () => {
  const pair = {} as Computer["pair"];
  it.each([
    ["pending", true, ["allow", "remove"]],
    ["pending", false, ["compare", "remove"]],
    ["approved", true, ["block", "remove"]],
    ["approved", false, ["compare", "block", "remove"]],
    ["blocked", true, ["allowAgain", "remove"]],
    ["blocked", false, ["allowAgain", "remove"]],
    ["removed", true, []],
    ["something new", true, []],
  ])("%s, words compared here: %s", (state, fits, want) => {
    expect(computerButtons({ row: row({ state }), pair, fits })).toEqual(want);
    // With a statement that doesn't check there is nothing to compare, allow or block.
    expect(computerButtons({ row: row({ state }), fits: false })).toEqual(want.length ? ["remove"] : []);
  });
});

it("a computer's name shows no letter that hides or turns others", () => {
  expect(computerName("  Stu\u202edio\u200b \n desk\u{e0041}\ud800 ")).toBe("Studio desk");
  expect(computerName("\u0000\u2066")).toBe("");
  expect(computerName("é".repeat(70))).toBe("é".repeat(60));
  expect(computerName(`a${"🇻🇳".repeat(40)}`)).toBe(`a${"🇻🇳".repeat(29)}`);
  expect(computerName("Máy của Lan 💻")).toBe("Máy của Lan 💻");
});

describe("a new computer", () => {
  it("is allowed only after the words, with the name the person gave it", async () => {
    const { at, list, tools, only } = await open();
    expect([only().fits, only().name]).toEqual([false, "Studio"]);
    await list.toggle(mine.machine);
    await list.press("allow", only()); // not offered
    expect(at.sent).toEqual([]);
    await list.press("compare", only());
    const { comparing } = list.getState();
    expect(comparing?.words).toEqual(["split", "planet", "mind", "wheat", "list", "neither", "solution", "vast"]);
    expect([at.sent, await tools.pins.readPin(tools.store, mine)]).toEqual([[], undefined]);
    await list.same(" Desk ", false);
    expect(at.sent).toEqual([["key-helper-approve", { params, body: { helper, round: 1, warn: "no" } }]]);
    expect(await tools.pins.readPin(tools.store, mine)).toEqual(pin());
    expect(list.getState()).toMatchObject({ busy: false, comparing: undefined, error: undefined });
    expect([only().row.state, only().fits, only().name]).toEqual(["approved", true, "Desk"]);
  });

  it("warns for good when it has only the login the agent has", async () => {
    const { at, list, only } = await open();
    await list.press("compare", only());
    await list.same("Desk", true);
    expect(at.sent).toEqual([["key-helper-approve", { params, body: { helper, round: 1, warn: "unknown" } }]]);
    expect(only().warn).toBe("unknown");
    await list.load();
    expect(only().warn).toBe("unknown"); // the server said no more than "no"
  });

  it("keeps the warning it showed while the words were compared", async () => {
    const { list, tools, only } = await open({ first: row({ warned: "yes" }) });
    await list.press("compare", only());
    await list.same("Desk", false);
    expect((await tools.pins.readPin(tools.store, mine))?.warn).toBe("yes");
  });

  it("needs a name and all eight words", async () => {
    const { at, list, only } = await open();
    await list.press("compare", only());
    await list.same(" \u200b ", false);
    expect(list.getState().error).toMatchObject({ message: "Type a name first." });
    for (const words of [[], Array.from({ length: 7 }, () => "vast"), [...Array.from({ length: 7 }, () => "vast"), ""]]) {
      const tools = realPins();
      const other = await open({ tools: { ...tools, pins: { ...keyPins, words: () => words } } });
      await other.list.press("compare", other.only());
      await other.list.same("Desk", false);
      expect([other.at.sent, await keyPins.readPin(tools.store, mine)]).toEqual([[], undefined]);
    }
    expect(at.sent).toEqual([]);
  });

  it("is not allowed when the pin could not be kept", async () => {
    const tools = realPins();
    const { at, list, only } = await open({ tools: { ...tools, store: { ...tools.store, set: () => Promise.reject(new Error("full")) } } });
    await list.press("compare", only());
    await list.same("Desk", false);
    expect(at.sent).toEqual([]);
    expect(list.getState()).toMatchObject({ busy: false, error: { message: "full" }, comparing: { computer: { name: "Studio" } } });
  });
});

describe("a device that compared the words before", () => {
  it("allows a waiting computer only on a press", async () => {
    const { at, list, only } = await open({ kept: pin("unknown") });
    expect(only()).toMatchObject({ fits: true, name: "Desk", warn: "unknown" });
    await list.toggle(mine.machine);
    expect(at.sent).toEqual([]);
    await list.press("allow", only());
    expect(at.sent).toEqual([["key-helper-approve", { params, body: { helper, round: 1, warn: "unknown" } }]]);
  });

  it("takes no press of a button it doesn't have", async () => {
    for (const [state, button] of [
      ["pending", "block"],
      ["pending", "allowAgain"],
      ["approved", "allow"],
      ["blocked", "block"],
      ["blocked", "compare"],
    ] as const) {
      const { at, list, only } = await open({ first: row({ state }), kept: pin() });
      await list.press(button, only());
      expect([state, button, at.sent, list.getState().comparing]).toEqual([state, button, [], undefined]);
    }
  });

  it("allows an allowed one once more by itself, once each time it is opened", async () => {
    const { at, list } = await open({ first: row({ state: "approved" }), kept: pin() });
    expect(at.sent).toEqual([]);
    await list.toggle(mine.machine);
    expect(at.sent).toEqual([["key-helper-approve", { params, body: { helper, round: 1, warn: "no" } }]]);
    await list.load();
    expect(at.sent.length).toBe(1);
  });

  it("sends nothing by itself for a blocked one, or for one it never compared", async () => {
    for (const [first, kept] of [
      [row({ state: "blocked" }), pin()],
      [row({ state: "approved" }), undefined],
      [row({ state: "approved" }), { ...pin(), user: "minh" }],
      [row({ state: "approved" }), { ...pin(), server: "https://b.example" }],
      [row({ state: "approved" }), { ...pin(), pub: new Uint8Array(32) }],
    ] as const) {
      const { at, list, only } = await open({ first, kept });
      expect(only().fits).toBe(first.state === "blocked");
      await list.toggle(mine.machine);
      expect(at.sent).toEqual([]);
    }
  });

  it("keeps the old pin of a new helper until its words are compared", async () => {
    const old = { ...pin("yes"), pub: new Uint8Array(32) };
    const { list, tools, only } = await open({ kept: old });
    expect(only()).toMatchObject({ fits: false, name: "Desk", warn: "no" });
    await list.press("compare", only());
    list.stopComparing();
    expect(list.getState().comparing).toBeUndefined();
    expect(await tools.pins.readPin(tools.store, mine)).toEqual(old);
    await list.press("compare", only());
    await list.same("Desk", false);
    expect(await tools.pins.readPin(tools.store, mine)).toEqual(pin());
  });
});

describe("while another device acts", () => {
  it("an approval that comes after Block changes nothing, and is not sent again", async () => {
    const { at, list, only } = await open({ first: row({ state: "approved" }), kept: pin() });
    at.row = row({ state: "blocked", round: 2 });
    await list.toggle(mine.machine);
    expect(at.sent.length).toBe(1);
    expect(at.sent[0]).not.toHaveProperty([1, "body", "unblock"]);
    expect(list.getState().error).toMatchObject({ kind: "conflict" });
    expect([only().row.state, only().row.round, list.getState().busy]).toEqual(["blocked", 2, false]);
    await list.press("allowAgain", only()); // the person decides anew
    expect(at.sent[1]).toEqual(["key-helper-approve", { params, body: { helper, round: 2, warn: "no", unblock: true } }]);
    expect(only().row.state).toBe("approved");
  });

  it("words compared for a round that is over allow nothing", async () => {
    const { at, list, only, tools } = await open();
    await list.press("compare", only());
    at.row = row({ round: 2 }); // removed and paired again meanwhile
    await list.same("Desk", false);
    expect(at.sent).toEqual([["key-helper-approve", { params, body: { helper, round: 1, warn: "no" } }]]);
    expect(at.row.state).toBe("pending");
    expect(list.getState()).toMatchObject({ error: { kind: "conflict" }, comparing: undefined });
    expect([only().row.round, only().fits]).toEqual([2, true]); // the comparison itself still holds
    expect(await tools.pins.readPin(tools.store, mine)).toEqual(pin());
  });

  it("Allow again held back over a newer Block changes nothing", async () => {
    const { at, list, only } = await open({ first: row({ state: "blocked", round: 2 }), kept: pin() });
    const seen = only();
    at.row = row({ state: "blocked", round: 3 });
    await list.press("allowAgain", seen);
    expect([at.row.state, at.sent.length]).toEqual(["blocked", 1]);
    await list.press("allowAgain", seen); // even the same old button
    expect(at.row.state).toBe("blocked");
    await list.press("allowAgain", only());
    expect(at.row.state).toBe("approved");
  });

  it("a computer removed there leaves the list here, and paired again it waits for a press", async () => {
    const { at, list, only } = await open({ first: row({ state: "approved" }), kept: pin() });
    at.row = row({ state: "removed", round: 2 });
    await list.press("block", only());
    expect(list.getState()).toMatchObject({ computers: [], error: { kind: "conflict" } });
    at.row = row({ round: 2 });
    await list.load();
    at.sent.length = 0;
    await list.toggle(mine.machine);
    expect([at.sent, only().fits, only().row.state]).toEqual([[], true, "pending"]);
  });
});

describe("a blocked computer", () => {
  it("shows the words first where they were never compared, and then only Allow again unblocks it", async () => {
    const { at, list, only } = await open({ first: row({ state: "blocked", round: 2 }) });
    await list.press("allowAgain", only());
    expect([at.sent, list.getState().comparing?.words.length]).toEqual([[], 8]);
    await list.same("Desk", true);
    expect(at.sent).toEqual([["key-helper-approve", { params, body: { helper, round: 2, warn: "unknown", unblock: true } }]]);
  });
});

describe("a statement that doesn't check", () => {
  it.each(["signature", "malformed", "changed", "update"] as const)("leaves only Remove: %s", async (why) => {
    const { at, list, only } = await open({ first: row({ state: "approved" }), kept: pin(), tools: realPins(why) });
    expect(only()).toMatchObject({ why, fits: false, pair: undefined });
    await list.toggle(mine.machine);
    for (const button of ["compare", "allow", "allowAgain", "block"] as const) await list.press(button, only());
    expect([at.sent, list.getState().comparing]).toEqual([[], undefined]);
    await list.press("remove", only());
    expect(at.sent).toEqual([["key-helper-remove", { params }]]);
    expect(list.getState().computers).toEqual([]);
  });

  it("of another account is refused", async () => {
    const { calls } = server();
    const list = new Computers(realPins(), { ...calls, account: async () => "o_other" });
    await list.load();
    expect(list.getState().computers?.[0]).toMatchObject({ why: "changed", fits: false });
  });
});

describe("the list", () => {
  it("does one thing at a time", async () => {
    const { at, list, only } = await open({ kept: pin() });
    let release = () => {};
    at.hold = new Promise((resolve) => (release = resolve));
    const first = list.press("allow", only());
    expect(list.getState().busy).toBe(true);
    await list.press("remove", only());
    expect(at.sent.length).toBe(1);
    release();
    await first;
    expect([at.row.state, list.getState().busy]).toEqual(["approved", false]);
  });

  it("sends nothing by itself again after a lost answer", async () => {
    const { at, list, only } = await open({ kept: pin() });
    at.fail = new ApiError("network", "No connection.", 0);
    await list.press("allow", only());
    expect([at.sent.length, list.getState().busy, only().row.state]).toEqual([1, false, "pending"]);
    expect(list.getState().error).toBe(at.fail);
    at.fail = undefined;
    await list.press("allow", only());
    expect([at.sent.length, list.getState().error, only().row.state]).toEqual([2, undefined, "approved"]);
  });

  it("drops a list that was asked for before the last action or after the screen closed", async () => {
    const { at, calls } = server();
    const tools = realPins();
    await tools.pins.savePin(tools.store, mine, pin(), "compared");
    let release = () => {};
    let slow: Promise<void> | undefined;
    const list = new Computers(tools, {
      ...calls,
      async account() {
        await slow;
        return calls.account();
      },
    });
    await list.load();
    const [c] = list.getState().computers ?? [];
    if (!c) throw new Error("no computer is listed");
    slow = new Promise((resolve) => (release = resolve));
    const late = list.load();
    await list.press("allow", c);
    release();
    await late;
    expect(list.getState().computers?.[0]?.row.state).toBe("approved");

    at.sent.length = 0;
    slow = new Promise((resolve) => (release = resolve));
    const stop = list.start(mine.machine);
    stop();
    release();
    for (let i = 0; i < 20; i++) await new Promise((next) => setTimeout(next));
    expect([at.sent, list.getState().open]).toEqual([[], undefined]);
  });

  it("opens at the computer a request leads to", async () => {
    const { at, calls } = server(row({ state: "approved" }));
    const tools = realPins();
    await tools.pins.savePin(tools.store, mine, pin(), "compared");
    const list = new Computers(tools, calls);
    const told = new Promise<void>((resolve) => {
      list.subscribe(() => list.getState().open && !list.getState().busy && at.sent.length > 0 && resolve());
    });
    list.start(mine.machine);
    await told;
    expect([list.getState().open, at.sent.length]).toEqual([mine.machine, 1]);
  });

  it("says when it could not be read", async () => {
    const { calls } = server();
    const list = new Computers(realPins(), { ...calls, account: () => Promise.reject(new Error("away")) });
    await list.load();
    expect(list.getState().error).toMatchObject({ message: "away" });
    expect(list.getState().computers).toBeUndefined();
  });
});

describe("the examples the server answers too", () => {
  const story = (name: string, routes: string[], from = 0): StoryStep[] => {
    const steps = ownerSteps(name).filter((s) => !s.from && s.route.startsWith("key-helper"));
    const cut = steps.slice(from, from + routes.length);
    expect(cut.map((s) => s.route)).toEqual(routes);
    return cut;
  };
  const played = (steps: StoryStep[]) => {
    const { client, left } = playSteps(steps);
    const calls = callsOf(client.call as unknown as Call);
    const list = new Computers(realPins(), calls);
    return { list, left, only: () => (list.getState().computers ?? [])[0] as Computer };
  };

  it("pairing: compare, allow, and allow once more when it is opened again", async () => {
    const { list, left, only } = played(
      story("a key, from pairing to the end", ["key-helpers", "key-helper-approve", "key-helpers", "key-helper-approve"]),
    );
    await list.load();
    await list.press("compare", only());
    await list.same("Studio", false);
    await list.load();
    await list.toggle(mine.machine);
    expect([left(), list.getState().error]).toEqual([[], undefined]);
  });

  it("block, allow again, remove, and paired again it waits", async () => {
    const name = "blocked, allowed again, removed and paired again";
    const steps = story(name, ["key-helper-block", "key-helpers", "key-helper-approve", "key-helper-remove", "key-helpers"]);
    const before: StoryStep[] = story("a key, from pairing to the end", ["key-helpers", "key-helper-approve"], 2);
    const { list, left, only } = played([...before, ...steps]);
    await keyPins.savePin((list as unknown as { tools: KeyTools }).tools.store, mine, pin(), "compared");
    await list.load();
    await list.toggle(mine.machine);
    await list.press("block", only());
    await list.press("allowAgain", only());
    await list.press("remove", only());
    expect(list.getState().computers).toEqual([]);
    await list.load();
    expect([only().row.state, only().row.round, only().fits]).toEqual(["pending", 3, true]);
    expect([left(), list.getState().error]).toEqual([[], undefined]);
  });
});
