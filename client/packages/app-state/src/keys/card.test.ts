import { ApiError, type Client } from "@cadenza/app-transport";
import type { Admin, KeyHelperRow, KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { heardFeatures } from "../serverFeatures.ts";
import { RequestCard, stopLine, usableKey, type CardPhone, type CardTools, type CardView } from "./card.ts";

const NOW = 1_800_000_000;
const KEY = "npm_made_up_for_this_test";
const order: Admin[] = ["no", "unknown", "yes"];
const strongest = (...all: Admin[]) => order[Math.max(...all.map((w) => order.indexOf(w)))] ?? "unknown";
const flush = () => vi.advanceTimersByTimeAsync(0);
const conflict = (reason?: string) => new ApiError("conflict", "it changed", 409, undefined, undefined, { reason });

/** Something the test lets go when it wants. */
function gate() {
  let open!: () => void;
  const waits = new Promise<void>((done) => (open = done));
  return { waits, open };
}

const signed = () => ({
  id: "kr_1",
  address: "https://registry.npmjs.org:443",
  fields: [{ label: "npm token" }],
  asked: NOW,
  deadline: NOW + 600,
  admin: "no" as Admin,
  saysAgent: "Claude",
  saysTask: "",
  saysWhy: "To read packages",
});

type Pin = NonNullable<Awaited<ReturnType<CardTools<null>["pins"]["readPin"]>>>;

/** What a check says of a helper's statement: its signature stands for its state. */
function pairSaid(sig: string, pair: { server: string; user: string; helper: string; public: number[] }) {
  if (sig === "sig") return { ok: true as const, pair: { ...pair, public: new Uint8Array(pair.public) } };
  return { ok: false as const, why: sig === "newer" ? ("update" as const) : ("signature" as const) };
}

/** A server, a device and its card. on: what the server does first when a call reaches it. */
function world(change: { request?: object; phone?: CardPhone } = {}) {
  const row: KeyRequestRow = {
    ...{ id: "kr_1", machine: "m_1", warned: "no", request: JSON.stringify({ ...signed(), ...change.request }), sig: "sig" },
    ...{ state: "waiting", result: "", uses: 0, status: 0, mine: false, last_report_missing: false },
  };
  const pair = { server: "https://a.example", user: "dana", helper: "h_1", public: [1, 2] };
  const helper: KeyHelperRow = { machine: "m_1", name: "Evil", state: "approved", round: 3, warned: "no", statement: "", sig: "sig" };
  const w = {
    row,
    pair,
    helpers: [helper],
    pin: { pub: new Uint8Array([1, 2]), server: "https://a.example", name: "Studio", user: "dana", warn: "no" } as Pin | undefined,
    why: undefined as "update" | "signature" | "changed" | "malformed" | undefined,
    approved: "approved",
    on: {} as Record<string, () => unknown>,
    calls: [] as string[],
    bodies: [] as unknown[],
    views: [] as CardView[],
    seals: [] as string[][],
    now: () => w.views.at(-1)!,
    count: (name: string) => w.calls.filter((c) => c === name).length,
  };
  const answers: Record<string, () => unknown> = {
    me: () => ({ owner_id: "o_1" }),
    "key-helpers": () => ({ helpers: w.helpers }),
    "key-helper-approve": () => ({ state: w.approved, warned: "no" }),
    "key-request": () => ({ ...w.row }),
    "key-answer": () => ({ state: "sent" }),
    "key-refuse": () => ({ state: "closed" }),
  };
  const call = async (name: string, options?: { params?: unknown; body?: unknown }) => {
    w.calls.push(name);
    if (options?.body) w.bodies.push([options.params, options.body]);
    await w.on[name]?.();
    return answers[name]?.();
  };
  const client = { call, baseUrl: "https://a.example" } as unknown as Client;
  heardFeatures(client, ["agent-keys"]);
  const tools = {
    crypto: {
      checkRequest: (body, _sig, pin, expected, now) => {
        if (w.why) return { ok: false, why: w.why };
        if (!pin) return { ok: false, why: "not-paired" };
        const request = JSON.parse(body) as ReturnType<typeof signed>;
        if (expected.id !== request.id || expected.account !== "o_1") return { ok: false, why: "changed" };
        return now >= request.deadline || request.asked > now + 120 ? { ok: false, why: "late" } : { ok: true, request };
      },
      checkPair: (_body, sig) => pairSaid(sig, w.pair),
      sealAnswer: vi.fn(async (_body: string, values: string[]) => {
        w.seals.push(values);
        await w.on.seal?.();
        return "sealed";
      }),
    },
    pins: {
      readPin: async () => w.pin,
      savePin: vi.fn(async (_store, _place, pin) => {
        await w.on.save?.();
        if (!w.pin || w.pin.pub[0] !== pin.pub[0]) return undefined;
        return (w.pin = { ...w.pin, warn: pin.warn });
      }),
    },
    store: null,
  } satisfies CardTools<null>;
  const [reload, show] = [vi.fn(), vi.fn<(row: KeyRequestRow) => void>()];
  const tell = (view: CardView) => void w.views.push(view);
  const card = new RequestCard({ client, row, tools, strongest, phone: change.phone, reload, show, tell });
  const opened = async () => {
    void card.open();
    await flush();
    return w.now();
  };
  const send = async (typed = KEY) => {
    card.type(typed);
    void card.send();
    await flush();
    return w.now();
  };
  return { w, card, client, tools, reload, show, opened, send };
}

/** A phone that does as told, and says how often it was asked and whether its screen is hidden. */
function phoneOf(answer: { unlock?: Awaited<ReturnType<CardPhone["unlock"]>>; hides?: boolean } = {}) {
  const p = { ...answer, asked: 0, hidden: 0, before: undefined as (() => unknown) | undefined };
  const phone: CardPhone = {
    unlock: async () => {
      p.asked += 1;
      await p.before?.();
      return p.unlock ?? "unlocked";
    },
    hideScreen: async () => {
      if (p.hides === false) return undefined;
      p.hidden += 1;
      return () => void (p.hidden -= 1);
    },
  };
  return { p, phone };
}

beforeEach(() => void vi.useFakeTimers({ now: NOW * 1000 }));
afterEach(() => void vi.useRealTimers());

it("shows a field after this device's approval was repeated and the request was read again", async () => {
  const { w, card, opened } = world();
  const approving = gate();
  w.on["key-helper-approve"] = () => approving.waits;
  expect(await opened()).toEqual({ step: "checking", typed: "" });
  card.type(KEY);
  expect(w.now().typed).toBe("");
  approving.open();
  await flush();
  expect(w.calls).toEqual(["me", "key-helpers", "key-helper-approve", "key-request"]);
  expect(w.bodies).toEqual([[{ machine: "m_1" }, { helper: "h_1", round: 3, warn: "no" }]]);
  const until = new Date((NOW + 600) * 1000).toTimeString().slice(0, 5);
  const says = ["Claude", "To read packages"];
  // The name is the person's own, not the server's.
  const face = { name: "Studio", address: "registry.npmjs.org", until, warn: "no", label: "npm token", says };
  expect(w.now()).toEqual({ step: "open", face, typed: "", error: undefined });
});

it.each<[string, (w: ReturnType<typeof world>["w"]) => void]>([
  ["not-paired", (w) => (w.pin = undefined)],
  ["update", (w) => (w.why = "update")],
  ["signature", (w) => (w.why = "signature")],
  ["malformed", (w) => (w.why = "malformed")],
  ["pending", (w) => (w.helpers[0]!.state = "pending")],
  ["blocked", (w) => (w.helpers[0]!.state = "blocked")],
  ["removed", (w) => (w.helpers = [])],
  // The server keeps a removed computer in its list.
  ["removed", (w) => (w.helpers[0]!.state = "removed")],
  ["changed", (w) => (w.pair.public = [9, 9])],
  ["changed", (w) => (w.pair.server = "https://b.example")],
  ["changed", (w) => (w.pair.user = "eve")],
  ["changed", (w) => (w.helpers[0]!.sig = "forged")],
  // Its statement is one of a later version.
  ["update", (w) => (w.helpers[0]!.sig = "newer")],
])("shows nothing of a request and approves nothing by itself: %s", async (stop, spoil) => {
  const { w, card, opened, send } = world();
  spoil(w);
  expect(await opened()).toMatchObject({ step: "stopped", stop });
  await send();
  expect(w.views.every((v) => !v.face && !v.typed)).toBe(true);
  expect([w.count("key-helper-approve"), w.count("key-answer")]).toEqual([0, 0]);
  expect(stopLine(w.now().stop!, w.now().name)).toMatch(/\.$/);
  card.close();
});

it("shows a conflict of the approval, and never sends it again", async () => {
  const { w, opened, reload } = world();
  w.on["key-helper-approve"] = () => Promise.reject(conflict());
  expect(await opened()).toMatchObject({ step: "stopped", stop: "conflict", name: "Studio" });
  expect([w.count("key-helper-approve"), w.count("key-request"), reload.mock.calls.length]).toEqual([1, 0, 1]);
});

it.each(["pending", "blocked", "removed"])("reads the request again when its computer is %s, for that has ended it", async (state) => {
  const { w, opened, reload } = world();
  w.helpers[0]!.state = state;
  expect(await opened()).toMatchObject({ step: "stopped", stop: state });
  expect(reload).toHaveBeenCalledTimes(1);
});

it("shows no field when the approval didn't end in approved", async () => {
  const { w, opened } = world();
  w.approved = "blocked";
  expect(await opened()).toMatchObject({ stop: "pending" });
  expect(w.count("key-request")).toBe(0);
});

it.each<[string, Partial<KeyRequestRow>, string]>([
  ["another request", { id: "kr_2" }, "changed"],
  ["another request that is good itself", { id: "kr_2", request: JSON.stringify({ ...signed(), id: "kr_2" }) }, "changed"],
  ["another computer", { machine: "m_2" }, "changed"],
  ["an answered one", { state: "sent" }, "over"],
])("shows no field when the second reading gives %s", async (_name, change, stop) => {
  const { w, opened, reload, show } = world();
  w.on["key-helper-approve"] = () => void (w.row = { ...w.row, ...change });
  expect(await opened()).toMatchObject({ step: "stopped", stop });
  expect(w.views.some((v) => v.face)).toBe(false);
  // What was just read is shown without another reading.
  expect([reload.mock.calls.length, show.mock.calls]).toEqual(stop === "over" ? [0, [[w.row]]] : [1, []]);
});

it("a request that is gone is over, and another failure can be tried again", async () => {
  const { w, card, opened, reload } = world();
  w.on["key-request"] = () => Promise.reject(new ApiError("network", "no way", 0));
  expect(await opened()).toMatchObject({ stop: "failed", error: { kind: "network" } });
  expect(reload).not.toHaveBeenCalled();
  w.on = {};
  void card.open();
  await flush();
  expect(w.now().step).toBe("open");
  // The computer may have been blocked since: it is looked at again too.
  expect([w.count("key-helpers"), w.count("key-helper-approve")]).toEqual([2, 2]);
  const gone = world();
  gone.w.on["key-request"] = () => Promise.reject(new ApiError("not_found", "no such request", 404));
  expect(await gone.opened()).toMatchObject({ stop: "over" });
});

it.each<[Admin, Admin, Admin]>([
  ["yes", "no", "no"],
  ["no", "unknown", "no"],
  ["no", "no", "unknown"],
  ["no", "no", "yes"],
])("shows the strongest warning of request %s, server %s and pin %s, and keeps it", async (admin, warned, pin) => {
  const { w, opened, send } = world({ request: { admin } });
  Object.assign(w.row, { warned });
  w.pin!.warn = pin;
  const want = strongest(admin, warned, pin);
  expect((await opened()).face?.warn).toBe(want);
  expect(w.pin?.warn).toBe(want);
  await send();
  expect(w.bodies.at(-1)).toEqual([{ id: "kr_1" }, { sealed: "sealed", seen_warn: want }]);
});

it("sends what was typed once, sealed, and the field is empty from then on", async () => {
  const { w, card, opened, reload } = world();
  await opened();
  const sealing = gate();
  w.on.seal = () => sealing.waits;
  card.type(KEY);
  expect(w.now().typed).toBe(KEY);
  void card.send();
  void card.send();
  expect(w.now()).toMatchObject({ step: "sending", typed: "" });
  card.type(KEY);
  void card.refuse();
  sealing.open();
  await flush();
  expect([w.seals, w.count("key-answer"), w.count("key-refuse")]).toEqual([[[KEY]], 1, 0]);
  expect(JSON.stringify(w.bodies)).not.toContain(KEY);
  expect(w.now()).toMatchObject({ step: "stopped", stop: "over", typed: "" });
  expect(reload).toHaveBeenCalledTimes(1);
});

it("a warning or a name that changed since it was shown is shown first, and only a new Send goes out", async () => {
  const { w, opened, send } = world();
  await opened();
  w.pin!.warn = "unknown";
  expect(await send()).toMatchObject({ step: "open", typed: "", face: { warn: "unknown" } });
  w.pin!.name = "Attic";
  expect(await send()).toMatchObject({ step: "open", typed: "", face: { name: "Attic" } });
  expect(w.count("key-answer")).toBe(0);
  await send();
  expect(w.bodies.at(-1)).toEqual([{ id: "kr_1" }, { sealed: "sealed", seen_warn: "unknown" }]);
});

it("opens no new field after stale when another helper was compared meanwhile", async () => {
  const { w, opened, send, reload } = world();
  await opened();
  const other = { pub: new Uint8Array([7]), server: "https://a.example", name: "New", user: "dana", warn: "no" } as const;
  w.row.warned = "unknown";
  w.on["key-answer"] = () => Promise.reject(conflict("stale"));
  w.on.save = () => void (w.pin = other);
  expect(await send()).toMatchObject({ step: "stopped", stop: "changed", typed: "" });
  expect([w.count("key-answer"), w.pin, reload.mock.calls.length]).toEqual([1, other, 1]);
});

it("shows no field when another helper was compared while the request's warning was being kept", async () => {
  const { w, opened } = world({ request: { admin: "yes" } });
  const saving = gate();
  w.on.save = () => saving.waits;
  await opened();
  const other = { ...w.pin!, pub: new Uint8Array([7]), name: "New" };
  w.pin = other;
  saving.open();
  await flush();
  expect(w.now()).toMatchObject({ step: "stopped", stop: "changed" });
  expect([w.count("key-helper-approve"), w.pin]).toEqual([0, other]);
});

it("the server's stale shows the stronger warning and is not answered by itself", async () => {
  const { w, opened, send } = world();
  await opened();
  w.on["key-answer"] = () => Promise.reject(conflict("stale"));
  w.row.warned = "unknown";
  expect(await send()).toMatchObject({ step: "open", typed: "", face: { warn: "unknown" }, error: { reason: "stale" } });
  expect(w.count("key-answer")).toBe(1);
  w.on = {};
  await send();
  expect(w.bodies.at(-1)).toEqual([{ id: "kr_1" }, { sealed: "sealed", seen_warn: "unknown" }]);
});

const lost = () => Promise.reject(new ApiError("network", "no way", 0));

it("shows an acknowledged answer as sent at once, without waiting for another reading", async () => {
  const { w, opened, send, show, reload } = world();
  await opened();
  w.on["key-request"] = lost;
  await send();
  expect(show.mock.calls).toEqual([[{ ...w.row, state: "sent", mine: true }]]);
  expect(reload).toHaveBeenCalledTimes(1);
});

it("reads the request after a lost reply, and doesn't send again", async () => {
  const { w, opened, send, show } = world();
  await opened();
  w.on["key-answer"] = () => {
    w.row = { ...w.row, state: "sent", mine: true };
    return lost();
  };
  expect(await send()).toMatchObject({ stop: "over", typed: "" });
  expect([w.count("key-answer"), show.mock.calls]).toEqual([1, [[w.row]]]);
});

it.each([
  ["no answer", new ApiError("network", "no way", 0)],
  ["a server that failed", new ApiError("internal", "oh", 500)],
])("after %s to Send it says that it is unsure, only reads, and offers nothing else", async (_name, error) => {
  const { w, card, opened, send, show } = world();
  await opened();
  w.on["key-answer"] = () => Promise.reject(error);
  w.on["key-request"] = lost;
  expect(await send()).toEqual({ step: "stopped", stop: "unsure", typed: "" });
  expect(stopLine("unsure")).toBe("Couldn't check whether it was sent.");
  const before = w.calls.length;
  // Neither by itself nor by hand does it do more than read. It takes no Refuse, which could end the person's own answer.
  await vi.advanceTimersByTimeAsync(10_000);
  void card.refuse();
  void card.open();
  await flush();
  expect(w.calls.slice(before)).toEqual(["key-request", "key-request", "key-request"]);
  expect(w.now().stop).toBe("unsure");
  w.on = {};
  w.row = { ...w.row, state: "live", mine: true };
  await vi.advanceTimersByTimeAsync(5_000);
  expect(show.mock.calls).toEqual([[w.row]]);
  expect(w.count("key-answer")).toBe(1);
});

it("a key that didn't arrive is asked for again, in an empty field", async () => {
  const { w, card, opened, send } = world();
  await opened();
  w.on = { "key-answer": lost, "key-request": lost };
  await send();
  w.on = {};
  void card.open();
  await flush();
  expect(w.now()).toMatchObject({ step: "open", typed: "", error: { message: "The key didn't arrive. Type it again." } });
  expect(w.count("key-answer")).toBe(1);
  // Nothing left the device: there is nothing to be unsure of.
  const offline = world();
  await offline.opened();
  const never = new ApiError("network", "no way", 0, undefined, undefined, { neverSent: true });
  offline.w.on = { "key-answer": () => Promise.reject(never), "key-request": lost };
  expect(await offline.send()).toMatchObject({ stop: "failed" });
});

it("becomes the receipt when it was answered elsewhere, and keeps what is typed until then", async () => {
  const { w, card, opened, show } = world();
  await opened();
  card.type(KEY);
  await vi.advanceTimersByTimeAsync(4_999);
  expect(w.count("key-request")).toBe(1);
  await vi.advanceTimersByTimeAsync(1);
  expect([w.count("key-request"), w.now().typed]).toEqual([2, KEY]);
  // No answer says nothing.
  w.on["key-request"] = lost;
  await vi.advanceTimersByTimeAsync(5_000);
  expect([w.now().step, w.now().typed]).toEqual(["open", KEY]);
  w.on = {};
  w.row = { ...w.row, state: "live" };
  await vi.advanceTimersByTimeAsync(5_000);
  expect([show.mock.calls, w.now().typed]).toEqual([[[w.row]], ""]);
  // The receipt reads from here on.
  await vi.advanceTimersByTimeAsync(60_000);
  expect(w.count("key-request")).toBe(4);
});

it("reads as soon as the page is back, and not while it is hidden", async () => {
  const { w, card, opened, show } = world();
  await opened();
  card.leave();
  await vi.advanceTimersByTimeAsync(20_000);
  expect(w.count("key-request")).toBe(1);
  w.row = { ...w.row, state: "sent" };
  card.back();
  await flush();
  expect(show.mock.calls).toEqual([[w.row]]);
});

it("a card without a field becomes the receipt too", async () => {
  const { w, opened, show } = world();
  w.pin = undefined;
  expect(await opened()).toMatchObject({ stop: "not-paired" });
  w.row = { ...w.row, state: "sent" };
  await vi.advanceTimersByTimeAsync(5_000);
  expect(show.mock.calls).toEqual([[w.row]]);
});

it("a server that never ends a request is asked only so often", async () => {
  const { w, opened } = world({ request: { deadline: NOW + 1e6 } });
  await opened();
  await vi.advanceTimersByTimeAsync(300 * 5_000);
  expect(w.count("key-request")).toBe(201);
});

it("a Refuse after another device answered shows that answer, and ends nothing", async () => {
  const { w, card, opened, show } = world();
  await opened();
  w.row = { ...w.row, state: "sent" };
  w.on["key-refuse"] = () => Promise.reject(conflict("just_answered"));
  void card.refuse();
  await flush();
  expect([w.count("key-refuse"), show.mock.calls]).toEqual([1, [[w.row]]]);
});

it.each([
  [
    "throws",
    () => {
      throw new Error(KEY);
    },
  ],
  ["fails", () => Promise.reject(new Error(KEY))],
])("a seal that %s sends nothing, and its error isn't passed on", async (_name, fail) => {
  const { w, tools, opened, send } = world();
  await opened();
  tools.crypto.sealAnswer.mockImplementation(fail);
  const { error, step } = await send();
  expect([step, w.count("key-answer")]).toEqual(["open", 0]);
  expect([String(error), (error as Error).cause]).toEqual([expect.not.stringContaining(KEY), undefined]);
});

it("the field goes at the deadline, and a late Send sends nothing", async () => {
  const { w, card, opened, send } = world();
  await opened();
  card.type(KEY);
  await vi.advanceTimersByTimeAsync(599_000);
  expect(w.now().typed).toBe(KEY);
  await vi.advanceTimersByTimeAsync(1_000);
  expect(w.now()).toEqual({ step: "stopped", stop: "late", typed: "", name: undefined, error: undefined });
  // A device that slept: its clock went on, its timers didn't.
  const slept = world({ request: { asked: NOW + 600, deadline: NOW + 1200 } });
  await slept.opened();
  vi.setSystemTime((NOW + 1200) * 1000);
  expect(await slept.send()).toMatchObject({ stop: "late" });
  await send();
  expect([slept.w.count("key-answer"), w.count("key-answer")]).toEqual([0, 0]);
});

it("a Refuse after the deadline asks the server nothing", async () => {
  const { w, card, opened } = world();
  await opened();
  await vi.advanceTimersByTimeAsync(600_000);
  void card.refuse();
  await flush();
  expect([w.now().stop, w.count("key-refuse")]).toEqual(["late", 0]);
});

it("a computer whose clock is 12 hours ahead gets no field", async () => {
  const ahead = NOW + 12 * 3600;
  const { opened } = world({ request: { asked: ahead, deadline: ahead + 600 } });
  expect(await opened()).toMatchObject({ step: "stopped", stop: "late" });
});

it("a key that comes back after the deadline gets no new field", async () => {
  const { w, opened, send } = world();
  await opened();
  const sending = gate();
  w.on["key-answer"] = () => sending.waits.then(() => Promise.reject(new ApiError("network", "no way", 0)));
  await send();
  await vi.advanceTimersByTimeAsync(601_000);
  expect(w.now().step).toBe("sending");
  sending.open();
  await flush();
  expect(w.now()).toMatchObject({ step: "stopped", stop: "late" });
});

it("a field that would come back after the deadline passed during Send stays away", async () => {
  const { w, opened, send } = world();
  w.row.warned = "unknown";
  await opened();
  // Compared again meanwhile under another name, so Send keeps the warning once more and shows the new name first.
  w.pin = { ...w.pin!, name: "Attic", warn: "no" };
  const saving = gate();
  w.on.save = () => saving.waits;
  expect((await send()).step).toBe("sending");
  await vi.advanceTimersByTimeAsync(601_000);
  saving.open();
  await flush();
  expect(w.now()).toMatchObject({ step: "stopped", stop: "late" });
});

it("refuses once, and a key typed before is gone", async () => {
  const { w, card, opened, reload } = world();
  await opened();
  card.type(KEY);
  void card.refuse();
  expect(w.now().typed).toBe("");
  void card.refuse();
  await flush();
  void card.refuse();
  await flush();
  expect([w.count("key-refuse"), w.count("key-answer"), reload.mock.calls.length]).toEqual([1, 0, 1]);
});

it("a refusal that fails opens no field for a computer that is blocked", async () => {
  const { w, card, opened } = world();
  w.helpers[0]!.state = "blocked";
  await opened();
  w.on["key-refuse"] = () => Promise.reject(new ApiError("network", "no way", 0));
  void card.refuse();
  await flush();
  // The person hears that it didn't go through.
  expect(w.now()).toMatchObject({ step: "stopped", stop: "blocked", error: { kind: "network" } });
  expect([w.count("key-refuse"), w.count("key-helper-approve")]).toEqual([1, 0]);
});

it.each(["key-helpers", "seal"])("a card closed during %s does nothing more", async (at) => {
  const { w, card, opened, send, reload } = world();
  if (at === "seal") await opened();
  const waiting = gate();
  w.on[at] = () => waiting.waits;
  if (at === "seal") await send();
  else await opened();
  const before = w.calls.length;
  card.close();
  const told = w.views.length;
  waiting.open();
  await flush();
  void card.open();
  await vi.advanceTimersByTimeAsync(700_000);
  expect([w.calls.length, w.views.length, reload.mock.calls.length]).toEqual([before, told, 0]);
  expect(w.now()).toEqual({ step: "checking", typed: "" });
});

it("closing empties the field", async () => {
  const { w, card, opened } = world();
  await opened();
  card.type(KEY);
  card.close();
  expect(w.now()).toEqual({ step: "checking", typed: "" });
  void card.refuse();
  expect(w.count("key-refuse")).toBe(0);
});

it("sends nothing to a server that has just said it has no keys any more", async () => {
  const { w, client, opened, send } = world();
  await opened();
  heardFeatures(client, []);
  await send();
  expect(w.count("key-answer")).toBe(0);
  expect(w.now()).toMatchObject({ stop: "over", typed: "" });
});

it("a hidden page keeps its field and loses what was typed", async () => {
  const { w, card, opened } = world();
  await opened();
  card.type(KEY);
  card.leave();
  expect(w.now()).toMatchObject({ step: "open", typed: "" });
  card.back();
  expect(w.now().step).toBe("open");
});

it.each([
  ["cannot-hide", { hides: false }, 0],
  ["still-locked", { unlock: "cancelled" as const }, 1],
  ["cannot-unlock", { unlock: "unavailable" as const }, 1],
])("a phone shows no field: %s", async (stop, answer, asked) => {
  const { p, phone } = phoneOf(answer);
  const { w, opened, send } = world({ phone });
  expect(await opened()).toMatchObject({ step: "stopped", stop });
  await send();
  expect([p.asked, w.count("key-answer")]).toEqual([asked, 0]);
});

it.each([
  [
    "hide its screen",
    { hides: false },
    "cannot-hide",
    "This app can't take a key. Answer in a browser, but not on the computer that asks.",
  ],
  [
    "ask for its unlock",
    { unlock: "unavailable" as const },
    "cannot-unlock",
    "This phone can't ask for its unlock. Answer in a browser, but not on the computer that asks.",
  ],
] as const)("a phone that can't %s says who asks and where to answer", async (_name, answer, stop, line) => {
  const { w, opened } = world({ phone: phoneOf(answer).phone });
  expect(await opened()).toMatchObject({ step: "stopped", stop, face: { name: "Studio", address: "registry.npmjs.org" } });
  expect(stopLine(w.now().stop!)).toBe(line);
});

it.each([
  ["cannot-hide", { hides: false }],
  ["still-locked", { unlock: "cancelled" as const }],
  ["cannot-unlock", { unlock: "unavailable" as const }],
])("a card without a field, %s, says so when the request's time is over", async (stop, answer) => {
  const { w, opened } = world({ phone: phoneOf(answer).phone });
  expect((await opened()).stop).toBe(stop);
  await vi.advanceTimersByTimeAsync(600_000);
  expect(w.now().stop).toBe("late");
});

it("a phone that takes no key sends nobody to compare words for it", async () => {
  const phone = { ...phoneOf({ hides: false }).phone, takesKeys: false as const };
  const { w, opened } = world({ phone });
  w.pin = undefined;
  expect(await opened()).toMatchObject({ step: "stopped", stop: "cannot-hide" });
  expect([w.now().face, w.count("key-helper-approve")]).toEqual([undefined, 0]);
});

it("a phone that takes no key reads the request again when the app is back, for it may be answered elsewhere", async () => {
  const { w, card, opened } = world({ phone: phoneOf({ hides: false }).phone });
  await opened();
  w.row.state = "sent";
  card.leave();
  card.back();
  await flush();
  expect(w.now().stop).toBe("over");
});

it("a phone hides its screen before the unlock and until the card closes", async () => {
  const { p, phone } = phoneOf();
  const asking = gate();
  p.before = () => asking.waits;
  const { w, card, opened } = world({ phone });
  expect(await opened()).toMatchObject({ step: "unlocking" });
  expect(p.hidden).toBe(1);
  // The phone's own question takes the front, and gives it back after the answer.
  card.leave();
  asking.open();
  await flush();
  card.back();
  await flush();
  expect([w.now().step, p.asked]).toEqual(["open", 1]);
  card.close();
  expect(p.hidden).toBe(0);
});

it("a phone asks for its unlock again after the app left the front, and has emptied the field", async () => {
  const { p, phone } = phoneOf();
  const { w, card, opened } = world({ phone });
  await opened();
  card.type(KEY);
  card.leave();
  expect(w.now()).toMatchObject({ step: "locked", typed: "" });
  card.type(KEY);
  expect([w.now().typed, p.asked]).toEqual(["", 1]);
  card.back();
  await flush();
  expect([w.now().step, w.now().typed, p.asked, p.hidden]).toEqual(["open", "", 2, 1]);
});

it("a phone that was left while the request was checked doesn't ask until the app is back", async () => {
  const { p, phone } = phoneOf();
  const { w, card, opened } = world({ phone });
  const helpers = gate();
  w.on["key-helpers"] = () => helpers.waits;
  await opened();
  card.leave();
  helpers.open();
  await flush();
  expect([w.now().step, p.asked]).toEqual(["locked", 0]);
  card.back();
  await flush();
  expect([w.now().step, p.asked]).toEqual(["open", 1]);
});

it("a phone left during a Send that fails is locked afterwards", async () => {
  const { p, phone } = phoneOf();
  const { w, card, opened, send } = world({ phone });
  await opened();
  const sending = gate();
  w.on["key-answer"] = () => sending.waits.then(() => Promise.reject(conflict("stale")));
  await send();
  card.leave();
  sending.open();
  await flush();
  expect([w.now().step, p.asked]).toEqual(["locked", 1]);
});

it("a card closed while the phone hides its screen lets go of it", async () => {
  const { p, phone } = phoneOf();
  const hiding = gate();
  const hide = phone.hideScreen;
  phone.hideScreen = () => hiding.waits.then(hide);
  const { card, opened } = world({ phone });
  await opened();
  card.close();
  hiding.open();
  await flush();
  expect([p.hidden, p.asked]).toEqual([0, 0]);
});

it.each(["http://registry.npmjs.org", "https://registry.npmjs.org/x", "https://a@b.example", "https://rеgistry.example", ""])(
  "takes no address but a plain HTTPS one: %s",
  async (address) => {
    expect(await world({ request: { address } }).opened()).toMatchObject({ stop: "malformed" });
  },
);

it("shows a port that isn't the usual one, and a card without fields or words still opens", async () => {
  const odd = { address: "https://npm.example:8443", fields: [], saysAgent: "", saysWhy: "" };
  expect((await world({ request: odd }).opened()).face).toMatchObject({ address: "npm.example:8443", label: "", says: [] });
});

it("a look-alike letter stands only in the agent's own words", async () => {
  const { face } = await world({ request: { fields: [{ label: "nрm key" }], saysAgent: "Clаude" } }).opened();
  expect([face?.label, face?.says[0]]).toEqual(["", "Clаude"]);
});

it("takes a key of 1 to 512 bytes without control characters", async () => {
  expect(["a", "é".repeat(256), "x".repeat(512)].map(usableKey)).toEqual([true, true, true]);
  expect(["", `${"é".repeat(256)}x`, "x".repeat(513), "a\nb", "a\u0000"].map(usableKey)).toEqual([false, false, false, false, false]);
  const { w, opened, send } = world();
  await opened();
  expect(await send("a\nb")).toMatchObject({ step: "open", typed: "a\nb" });
  expect(w.seals).toEqual([]);
});
