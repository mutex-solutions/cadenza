import { ApiError, type Client } from "@cadenza/app-transport";
import type { Admin, KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { heardFeatures } from "../serverFeatures.ts";
import { canStop, historyFace, outcome, Receipt, receiptFace, RequestHistory, type KnownRequest, type ReceiptTools } from "./receipt.ts";

const NOW = 1_800_000_000;
const order: Admin[] = ["no", "unknown", "yes"];
const strongest = (...all: Admin[]) => order[Math.max(...all.map((w) => order.indexOf(w)))] ?? "unknown";
const flush = () => vi.advanceTimersByTimeAsync(0);

const words = {
  computer: "Computer",
  key: "Key",
  used: (n: number) => (n === 1 ? "Used once" : `Used ${n} times`),
  lastReply: (status: number) => `last reply ${status}`,
  notReported: "last use not reported",
  unknown: { title: (c: string) => `Could not check ${c}.` },
  sentAdmin: (c: string) => `Sent to ${c}, administrator.`,
  sentUnknown: (c: string) => `Sent to ${c}, not checked.`,
};

const signed = {
  id: "kr_1",
  helper: 1,
  address: "https://registry.npmjs.org:443",
  fields: [{ label: "npm token" }],
  asked: NOW - 60,
  deadline: NOW + 540,
  admin: "no" as Admin,
};

const rowOf = (over: Partial<KeyRequestRow> = {}, says: Partial<typeof signed> = {}): KeyRequestRow => ({
  ...{ id: "kr_1", machine: "m_1", warned: "no", sig: "sig", state: "live", result: "", uses: 0, status: 0, mine: true },
  last_report_missing: false,
  request: JSON.stringify({ ...signed, id: over.id ?? "kr_1", ...says }),
  ...over,
});

type Pin = NonNullable<Awaited<ReturnType<ReceiptTools<null>["pins"]["readPin"]>>>;
const pinOf = (helper: number, name: string, warn: Admin = "no"): Pin => ({
  ...{ pub: new Uint8Array([helper]), server: "https://a.example", user: "dana" },
  ...{ name, warn },
});

/** A server and a device. on: what happens first when something is asked for. */
function world() {
  const w = {
    pin: pinOf(1, "Studio") as Pin | undefined,
    on: {} as Record<string, () => unknown>,
    calls: [] as string[],
    checked: [] as string[],
    requests: [] as KeyRequestRow[],
    count: (name: string) => w.calls.filter((c) => c === name).length,
  };
  const call = async (name: string, options?: { params?: { id?: string } }) => {
    w.calls.push(name);
    await w.on[name]?.();
    if (name === "me") return { owner_id: "o_1" };
    if (name === "key-requests") return { requests: w.requests };
    if (name === "key-stop" && options?.params?.id === "kr_1") return { state: "stopping" };
    throw new Error(`unexpected ${name}`);
  };
  const client = { call, baseUrl: "https://a.example" } as unknown as Client;
  heardFeatures(client, ["agent-keys"]);
  const tools = {
    crypto: {
      checkRequest: (body, sig, pin, expected, now) => {
        w.checked.push(expected.id);
        if (!pin) return { ok: false, why: "not-paired" };
        if (sig !== "sig") return { ok: false, why: sig as "update" | "signature" | "malformed" };
        const request = JSON.parse(body) as typeof signed;
        const mine = pin.pub[0] === request.helper && expected.id === request.id && expected.account === "o_1";
        if (!mine) return { ok: false, why: "changed" };
        return now >= request.deadline ? { ok: false, why: "late", request } : { ok: true, request };
      },
    },
    pins: {
      readPin: vi.fn(async () => {
        await w.on.read?.();
        return w.pin;
      }),
      savePin: vi.fn(async (_store, _place, pin) => {
        await w.on.save?.();
        if (!w.pin || w.pin.pub[0] !== pin.pub[0]) return undefined;
        return (w.pin = { ...w.pin, warn: strongest(w.pin.warn, pin.warn) });
      }),
    },
    store: null,
  } satisfies ReceiptTools<null>;
  const source = { client, tools, strongest };
  const receipt = new Receipt(source);
  const reload = vi.fn();
  const show = async (row: KeyRequestRow) => {
    const close = receipt.show(row, reload);
    await flush();
    return { close, face: receiptFace(row, receipt.getState().known, strongest, words) };
  };
  return { w, source, tools, receipt, reload, show };
}

/** Something the test lets go when it wants. */
function gate() {
  let open!: () => void;
  const waits = new Promise<void>((done) => (open = done));
  return { waits, open };
}

beforeEach(() => void vi.useFakeTimers({ now: NOW * 1000 }));
afterEach(() => void vi.useRealTimers());

const plain = (r: Partial<KeyRequestRow>, known?: KnownRequest) => receiptFace(rowOf(r), known, strongest, words);
const useLine = (r: Partial<KeyRequestRow>) => plain(r).lines.find((l) => l.name === "Use")?.value;

it("a receipt says what a checked request was about, under the name this device has for the computer", async () => {
  const { show } = world();
  const { face } = await show(rowOf({ uses: 3, status: 200 }));
  expect(face).toMatchObject({ title: "In use", address: "registry.npmjs.org", warning: undefined });
  expect(face.lines.map((l) => l.name)).toEqual(["Computer", "Key", "Use", "Asked", "Until"]);
  expect(face.lines.slice(0, 3).map((l) => l.value)).toEqual(["Studio", "npm token", "Used 3 times, last reply 200"]);
});

it.each<Admin>(["yes", "unknown"])("a request past its deadline still shows its own warning %s, and the pin keeps it", async (admin) => {
  const { w, show } = world();
  const { face } = await show(rowOf({ state: "closed", result: "exit", warned: "no" }, { deadline: NOW - 1, admin }));
  expect(face.warning).toBe(admin === "yes" ? "Sent to Studio, administrator." : "Sent to Studio, not checked.");
  expect([w.pin?.warn, w.pin?.name]).toEqual([admin, "Studio"]);
});

it.each<[string, Admin, Admin, Admin]>([
  ["the request", "yes", "no", "no"],
  ["the server", "no", "yes", "no"],
  ["the pin", "no", "unknown", "yes"],
])("shows the strongest warning when only %s has it", async (_name, admin, warned, warn) => {
  const { w, show } = world();
  w.pin = pinOf(1, "Studio", warn);
  const { face } = await show(rowOf({ warned }, { admin }));
  expect([face.warning, w.pin.warn]).toEqual(["Sent to Studio, administrator.", "yes"]);
});

it("writes nothing into a pin that has the warning already", async () => {
  const { w, tools, show } = world();
  w.pin = pinOf(1, "Studio", "yes");
  await show(rowOf({ warned: "unknown" }));
  expect(tools.pins.savePin).not.toHaveBeenCalled();
});

it.each(["update", "signature", "malformed", "changed", "not-paired"])(
  "a request that doesn't check (%s) shows how it stands and the server's warning, and nothing it says or whose",
  async (why) => {
    const { w, tools, show, receipt } = world();
    if (why === "not-paired") w.pin = undefined;
    const sig = why === "changed" || why === "not-paired" ? "sig" : why;
    const says = { admin: "yes" as Admin, ...(why === "changed" ? { helper: 2 } : {}) };
    const { face } = await show(rowOf({ sig, warned: "unknown", uses: 2 }, says));
    expect(face).toEqual({
      title: "In use",
      address: undefined,
      lines: [{ name: "Use", value: "Used 2 times" }],
      warning: "Sent to the computer, not checked.",
    });
    expect([tools.pins.savePin.mock.calls.length, w.pin?.warn, receipt.getState().error]).toEqual([0, w.pin && "no", undefined]);
  },
);

it("takes no request for checked without a pin, nor one that was signed for another", async () => {
  const { w, tools, receipt, show } = world();
  const { face } = await show(rowOf({ id: "kr_1" }, { id: "kr_2" }));
  expect(face.address).toBeUndefined();
  w.pin = undefined;
  tools.crypto.checkRequest = () => ({ ok: true, request: signed });
  expect((await show(rowOf())).face.address).toBeUndefined();
  expect(receipt.getState().unchecked).toBeUndefined();
});

it("a helper compared while the warning is kept keeps its own name and warning, and the old receipt names nobody", async () => {
  const { w, receipt, reload, show } = world();
  const held = gate();
  w.on.save = () => held.waits;
  const old = rowOf({ state: "closed", result: "exit" }, { admin: "yes" });
  receipt.show(old, reload);
  await flush();
  const other = pinOf(2, "Desk");
  w.pin = other; // in another tab
  held.open();
  await flush();
  expect([receipt.getState().known, w.pin]).toEqual([undefined, other]);
  const { face } = await show({ ...old });
  expect(face).toMatchObject({ address: undefined, warning: undefined });
  expect(JSON.stringify(face)).not.toMatch(/Studio|Desk/);
  expect(w.pin).toEqual(other);
});

it.each<Admin>(["no", "unknown", "yes"])(
  "a key that was never opened could be taken by nobody, whatever the warning: %s",
  async (warned) => {
    const { w, show } = world();
    const { face } = await show(rowOf({ state: "closed", result: "admin", warned }));
    expect(face).toMatchObject({
      title: "Not opened: Cadenza couldn't check this computer",
      warning: undefined,
      next: "The agent can ask again.",
    });
    // The next request still shows it.
    expect(w.pin?.warn).toBe(warned);
    expect((await show(rowOf({ state: "closed", result: "exit" }))).face.next).toBeUndefined();
  },
);

it("says a warning that could not be kept, and why", async () => {
  const { w, receipt, show } = world();
  w.on.save = () => Promise.reject(new Error("no room"));
  const { face } = await show(rowOf({}, { admin: "yes" }));
  expect(face.warning).toBe("Sent to Studio, administrator.");
  expect(receipt.getState().unchecked).toEqual(new Error("no room"));
});

it("shows no address that isn't a plain HTTPS one, and no look-alike letter in the key's name", async () => {
  for (const address of ["http://registry.npmjs.org", "https://a.example/path", "https://user@a.example", "https://аpple.example", ""]) {
    const { face } = await world().show(rowOf({}, { address }));
    expect(face).toMatchObject({ address: undefined, lines: [{ name: "Use" }] });
  }
  const { face } = await world().show(rowOf({}, { fields: [{ label: "nрm key" }] }));
  expect(face.lines.map((l) => l.name)).not.toContain("Key");
  expect((await world().show(rowOf({}, { fields: [] }))).face.address).toBe("registry.npmjs.org");
});

it("a server that can't be asked who one is leaves the receipt unchecked, and the next read tries again", async () => {
  const { w, receipt, show } = world();
  w.on.me = () => Promise.reject(new Error("away"));
  await show(rowOf());
  expect([receipt.getState().known, receipt.getState().unchecked]).toEqual([undefined, new Error("away")]);
  delete w.on.me;
  await show(rowOf());
  await show(rowOf());
  expect(receipt.getState()).toMatchObject({ known: { name: "Studio" }, unchecked: undefined });
  expect(w.count("me")).toBe(2);
});

it("how a request ended", () => {
  const closed = (result: string, over: Partial<KeyRequestRow> = {}) => outcome(rowOf({ state: "closed", result, mine: false, ...over }));
  expect(["waiting", "sent", "live", "stopping", "paused"].map((state) => outcome(rowOf({ state })))).toEqual([
    "Waiting for you",
    "Sent",
    "In use",
    "Stopping",
    "Update Cadenza to see how this stands.",
  ]);
  expect([closed("refused"), closed("refused", { mine: true })]).toEqual(["Refused", "Stopped before it was used"]);
  expect([closed("expired"), closed("expired", { mine: true })]).toEqual(["The time was over", "Never picked up"]);
  expect(closed("echo")).toBe("Ended: a reply contained the key");
  // What the server sends is never shown as it is.
  for (const result of ["<b>new</b>", "constructor", ""]) expect(closed(result)).toBe("Ended");
});

it("every end a helper or the server can name has its own words", () => {
  const ends = "exit deadline stop clock admin echo lost refused expired cancelled replaced off restored unconfirmed".split(" ");
  const said = ends.map((result) => outcome(rowOf({ state: "closed", result, mine: false })));
  expect(new Set(said).size).toBe(ends.length);
  expect(said.filter((s) => s === "Ended")).toHaveLength(1);
});

it("a use that was never reported is not called unused", () => {
  const over = { state: "closed", result: "off" };
  expect(useLine({ ...over, last_report_missing: true })).toBe("Last use not reported");
  expect(useLine({ ...over, last_report_missing: true, uses: 1, status: 200 })).toBe("Used once, last use not reported");
  // Closed before the computer fetched it: nothing is missing.
  expect(useLine(over)).toBe("Not used");
  expect(useLine({ state: "live" })).toBe("Not used yet");
  expect(useLine({ state: "sent" })).toBeUndefined();
  expect(useLine({ state: "closed", result: "exit", uses: 200 })).toBe("Used 200 times");
});

it("says that a key was sent only when it was", () => {
  const warned = (over: Partial<KeyRequestRow>) => plain({ warned: "yes", mine: false, state: "closed", ...over }).warning;
  expect(warned({ result: "refused" })).toBe("Agents on the computer run as an administrator.");
  expect(plain({ warned: "unknown", mine: false, state: "closed", result: "expired" }).warning).toBe("Could not check the computer.");
  expect(useLine({ mine: false, state: "closed", result: "refused" })).toBeUndefined();
  const sent = [{ mine: true }, { state: "sent" }, { state: "live" }, { state: "stopping" }, { uses: 1 }, { last_report_missing: true }];
  const ends = ["stop", "echo", "lost", "unconfirmed"].map((result) => ({ result }));
  for (const over of [...sent, ...ends]) expect([over, warned(over)]).toEqual([over, "Sent to the computer, administrator."]);
});

it("says until when only while it is open", async () => {
  const { show } = world();
  const names = async (state: string) => (await show(rowOf({ state }))).face.lines.map((l) => l.name);
  expect([await names("sent"), await names("closed")].map((all) => all.includes("Until"))).toEqual([true, false]);
});

it("says when another device answered", () => {
  const answered = (over: Partial<KeyRequestRow>) => plain(over).lines.find((l) => l.name === "Answered")?.value;
  expect([answered({ mine: false }), answered({ mine: true })]).toEqual(["On another device", undefined]);
  expect(answered({ mine: false, state: "closed", result: "refused" })).toBeUndefined();
});

it("Stop is there while the key is sent or used, and never else", () => {
  const states = ["waiting", "sent", "live", "stopping", "closed", "paused"];
  expect(states.filter((state) => canStop(rowOf({ state })))).toEqual(["sent", "live"]);
});

it("stops once, also a request this device can't check, and reads it again", async () => {
  const { w, receipt, reload, show } = world();
  w.pin = undefined;
  await show(rowOf());
  void receipt.stop();
  void receipt.stop();
  expect(receipt.getState().busy).toBe(true);
  await flush();
  expect([w.count("key-stop"), reload.mock.calls.length]).toEqual([1, 1]);
  // Busy until the next row, so that it isn't pressed again on the old one.
  expect(receipt.getState().busy).toBe(true);
  await show(rowOf({ state: "stopping" }));
  expect(receipt.getState().busy).toBe(false);
  await receipt.stop();
  expect(w.count("key-stop")).toBe(1);
});

it("a Stop that failed says so until the request moves on, and one that came too late says nothing", async () => {
  const { w, receipt, reload, show } = world();
  const away = new ApiError("network", "Can't reach the server.", 0);
  w.on["key-stop"] = () => Promise.reject(away);
  await show(rowOf());
  await receipt.stop();
  expect([receipt.getState().error, receipt.getState().busy, reload.mock.calls.length]).toEqual([away, false, 1]);
  await show(rowOf());
  expect(receipt.getState().error).toBe(away);
  await show(rowOf({ state: "stopping" }));
  expect(receipt.getState().error).toBeUndefined();

  w.on["key-stop"] = () => Promise.reject(new ApiError("conflict", "it is over", 409));
  await show(rowOf());
  await receipt.stop();
  expect([receipt.getState().error, reload.mock.calls.length]).toEqual([undefined, 2]);
});

it("an open request is read again, slower while no answer comes, and a closed one never", async () => {
  const { reload, show } = world();
  const first = await show(rowOf());
  await vi.advanceTimersByTimeAsync(5_000);
  expect(reload).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(29_000);
  expect(reload).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(1_000);
  expect(reload).toHaveBeenCalledTimes(2);
  first.close();
  await vi.advanceTimersByTimeAsync(600_000);
  expect(reload).toHaveBeenCalledTimes(2);
  await show(rowOf({ state: "closed", result: "exit" }));
  await vi.advanceTimersByTimeAsync(600_000);
  expect(reload).toHaveBeenCalledTimes(2);
});

it("a server that never ends a request is asked only so often", async () => {
  const { reload, show } = world();
  await show(rowOf());
  await vi.advanceTimersByTimeAsync(300 * 30_000);
  expect(reload).toHaveBeenCalledTimes(200);
});

it("what an older row still waits for changes nothing on a newer one", async () => {
  const { w, receipt, reload, show } = world();
  const held = gate();
  w.on.read = () => held.waits;
  const close = receipt.show(rowOf(), reload);
  await flush();
  close();
  delete w.on.read;
  w.pin = undefined;
  await show(rowOf({ state: "stopping" }));
  w.pin = pinOf(1, "Studio");
  held.open();
  await flush();
  expect(receipt.getState().known).toBeUndefined();
});

const past = (n: number, over: Partial<KeyRequestRow> = {}) => rowOf({ id: `kr_${n}`, state: "closed", result: "exit", ...over });

it("the history has those that wait first, then the other open ones, then the rest as they came", async () => {
  const { w, source } = world();
  w.requests = [past(1), past(2, { state: "live" }), past(3), past(4, { state: "waiting", mine: false }), past(5, { state: "sent" })];
  const history = new RequestHistory(source);
  history.start();
  await vi.advanceTimersByTimeAsync(100);
  const { rows = [], known } = history.getState();
  expect(rows.map((r) => r.id)).toEqual(["kr_4", "kr_2", "kr_5", "kr_1", "kr_3"]);
  expect(historyFace(rows[0]!, known.get("kr_4"))).toMatchObject({
    title: "registry.npmjs.org",
    outcome: "Waiting for you",
    toComputer: "Go to Studio",
  });
  expect(historyFace(rows[0]!, known.get("kr_4")).about).toMatch(/^Studio · \d+ [A-Z]\w\w \d{4}, \d\d:\d\d$/);
});

it("the history says nothing of a request it can't check, but how it stands", async () => {
  const { w, source } = world();
  w.requests = [past(1, { sig: "signature" }), past(2)];
  const history = new RequestHistory(source);
  history.start();
  await vi.advanceTimersByTimeAsync(100);
  const { known } = history.getState();
  expect(historyFace(w.requests[0]!, known.get("kr_1"))).toEqual({
    title: "A request",
    about: undefined,
    outcome: "Ended",
    toComputer: "Go to the computer",
  });
  expect(known.get("kr_2")?.name).toBe("Studio");
  // Another helper was compared since: its name isn't given to the old requests.
  w.pin = pinOf(2, "Desk");
  void history.load();
  await vi.advanceTimersByTimeAsync(100);
  expect(history.getState().known.size).toBe(0);
});

it("only the requests on show are checked", async () => {
  const { w, source } = world();
  w.requests = Array.from({ length: 45 }, (_, n) => past(n));
  const history = new RequestHistory(source);
  history.more(); // before there is anything
  history.start();
  await vi.advanceTimersByTimeAsync(100);
  expect([history.getState().shown, w.checked.length]).toEqual([40, 40]);
  history.more();
  await vi.advanceTimersByTimeAsync(100);
  expect([history.getState().shown, w.checked.length, new Set(w.checked).size]).toEqual([60, 45, 45]);
});

it("a history that can't be read says why, and is read again; one bad pin leaves the others", async () => {
  const { w, source, tools } = world();
  w.requests = [past(1), past(2)];
  w.on["key-requests"] = () => Promise.reject(new Error("away"));
  const history = new RequestHistory(source);
  history.start();
  await flush();
  expect([history.getState().rows, history.getState().error]).toEqual([undefined, new Error("away")]);
  delete w.on["key-requests"];
  tools.pins.readPin.mockRejectedValueOnce(new Error("bad pin"));
  void history.load();
  await vi.advanceTimersByTimeAsync(100);
  expect([...history.getState().known.keys()]).toEqual(["kr_2"]);
  expect(history.getState().error).toEqual(new Error("bad pin"));
  void history.load();
  await vi.advanceTimersByTimeAsync(100);
  expect([history.getState().known.size, history.getState().error]).toEqual([2, undefined]);
});

it("the history is read again while it is on show, and checks only what is new", async () => {
  const { w, source } = world();
  w.requests = [past(1), past(2, { state: "sent" })];
  const history = new RequestHistory(source);
  const close = history.start();
  await vi.advanceTimersByTimeAsync(100);
  expect(w.checked.length).toBe(2);
  w.requests = [past(3, { state: "waiting" }), past(1), past(2, { state: "live" })];
  await vi.advanceTimersByTimeAsync(5_000);
  const { rows = [], known } = history.getState();
  expect(rows.map((r) => [r.id, r.state])).toEqual([
    ["kr_3", "waiting"],
    ["kr_2", "live"],
    ["kr_1", "closed"],
  ]);
  expect([known.size, w.checked.length]).toEqual([3, 3]);
  // A warning that grew is one this device keeps.
  w.requests = [past(1, { warned: "yes" })];
  await vi.advanceTimersByTimeAsync(5_100);
  expect(w.checked.length).toBe(4);
  // A list that can't be read stays, says why, and is read again.
  w.on["key-requests"] = () => Promise.reject(new Error("away"));
  await vi.advanceTimersByTimeAsync(5_100);
  expect([history.getState().rows?.length, history.getState().error]).toEqual([1, new Error("away")]);
  delete w.on["key-requests"];
  await vi.advanceTimersByTimeAsync(5_100);
  expect(history.getState().error).toBeUndefined();
  close();
  const before = w.count("key-requests");
  await vi.advanceTimersByTimeAsync(60_000);
  expect(w.count("key-requests")).toBe(before);
});

it("a hidden history isn't read, and is read once it is back", async () => {
  const { w, source } = world();
  const history = new RequestHistory(source);
  const close = history.start();
  await vi.advanceTimersByTimeAsync(100);
  history.leave();
  await vi.advanceTimersByTimeAsync(60_000);
  expect(w.count("key-requests")).toBe(1);
  w.requests = [past(1)];
  history.back();
  await flush();
  expect([w.count("key-requests"), history.getState().rows?.length]).toEqual([2, 1]);
  await vi.advanceTimersByTimeAsync(5_100);
  expect(w.count("key-requests")).toBeGreaterThan(2);
  close();
  // Opened in a tab nobody looks at yet.
  const behind = world();
  const unseen = new RequestHistory(behind.source);
  unseen.leave();
  unseen.start();
  await vi.advanceTimersByTimeAsync(60_000);
  expect(behind.w.calls).toEqual([]);
  unseen.back();
  await flush();
  expect(behind.w.count("key-requests")).toBe(1);
});

it("the history asks who one is once, and again only after that failed", async () => {
  const { w, source } = world();
  w.requests = [past(1)];
  w.on.me = () => Promise.reject(new Error("away"));
  const history = new RequestHistory(source);
  history.start();
  await vi.advanceTimersByTimeAsync(100);
  expect([w.count("me"), history.getState().error]).toEqual([1, new Error("away")]);
  delete w.on.me;
  await vi.advanceTimersByTimeAsync(30_000);
  expect([w.count("me"), history.getState().known.size, history.getState().error]).toEqual([2, 1, undefined]);
  expect(w.count("key-requests")).toBeGreaterThan(4);
});

it("a list that comes late, or after the screen closed, is dropped", async () => {
  const { w, source } = world();
  w.requests = [past(1)];
  const held = gate();
  w.on["key-requests"] = () => held.waits;
  const history = new RequestHistory(source);
  const close = history.start();
  close();
  held.open();
  await vi.advanceTimersByTimeAsync(100);
  expect([history.getState().rows, w.count("me")]).toEqual([undefined, 0]);

  w.requests = Array.from({ length: 5 }, (_, n) => past(n));
  const again = history.start();
  await flush();
  again();
  const before = w.checked.length;
  await vi.advanceTimersByTimeAsync(100);
  expect(w.checked.length).toBeLessThanOrEqual(before + 1);
});
