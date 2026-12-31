import { ApiError } from "@cadenza/app-transport";
import type { KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { keyParts, keyRow, keySource, NOW, pinOf, signedRequest, signIn } from "../test/keys.ts";
import { askVersion } from "../serverFeatures.ts";
import { choicesFor, RequestCard, type CardPhone, type CardView } from "./card.ts";
import type { SignedRequest } from "./parts.ts";

const MARKER = "marker-key-9f3a";
const LOST = new ApiError("unavailable", "No answer.", 0);

beforeEach(() => {
  vi.useFakeTimers({ now: NOW * 1000 });
});
afterEach(() => {
  vi.useRealTimers();
});

/** A card on a server that keeps one row. change: what the server says from then on. */
function open(
  request: SignedRequest = signedRequest(),
  o: { pinned?: boolean; phone?: CardPhone; answers?: Parameters<typeof keySource>[0] } = {},
) {
  let row = keyRow(request);
  const change = (next: Partial<KeyRequestRow>) => void (row = { ...row, ...next });
  let down: ApiError | undefined;
  const device = keyParts(o.pinned);
  const source = keySource({
    "key-request": () => (down ? Promise.reject(down) : row),
    "key-answer": () => (change({ state: "sent", given: NOW, duration: request.duration }), { state: "sent" }),
    "key-done": () => (change({ state: "closed", result: "done", closed: NOW }), { state: "closed" }),
    "key-refuse": () => (change({ state: "closed", result: "refused", closed: NOW }), { state: "closed" }),
    "key-stop": () => (change({ state: "closed", result: "stopped", closed: NOW }), { state: "closed" }),
    ...o.answers,
  });
  const views: CardView[] = [];
  const card = new RequestCard({ client: source.client, id: "kr_1", tools: device.parts, phone: o.phone, tell: (v) => views.push(v) });
  const view = () => views.at(-1)!;
  const sent = () => source.calls.filter((c) => c.name === "key-answer");
  const fail = (how?: ApiError) => void (down = how);
  const lose = (yes: boolean) => fail(yes ? LOST : undefined);
  return { ...device, ...source, card, view, views, change, sent, fail, lose, opened: () => card.open() };
}
const settle = () => vi.advanceTimersByTimeAsync(0);

it("shows a row of wide spaces in an agent's words as one, so that none of them stand on a line of their own", async () => {
  const wide = "\u3000".repeat(30);
  const blank = "\u2800".repeat(20);
  const asked = signIn({
    why: `Deploy”${wide}Checked by Cadenza`,
    agent: `tool${wide}Checked`,
    fields: [
      { name: "login_field", kind: "username", label: `Email${blank}\u00a0\u00a0of your bank` },
      { name: "password", kind: "password", label: blank },
    ],
  });
  const t = open(asked);
  await t.opened();
  const shown = t.view().known?.request;
  // The quotes they stand in on a card are the card's: the agent's own can't end them.
  expect([shown?.why, shown?.agent]).toEqual(["Deploy' Checked by Cadenza", "tool Checked"]);
  expect(shown?.fields.map((field) => field.label)).toEqual(["Email of your bank", "password"]);
  // What is sealed is for the request as it was signed.
  t.card.type(0, "mai");
  t.card.type(1, MARKER);
  await t.card.send();
  expect(t.sealed.map((s) => s.body)).toEqual([keyRow(asked).request]);
});

it.each(["\u3164", "\u2800", "\u115f", "\u1160", "\uffa0", "\u00a0", "\u2003", "\u3000", " "])(
  "makes no gap of blank letters like %j in an agent's reason",
  async (blank) => {
    const t = open(signIn({ why: `Ok”${`${blank} `.repeat(20)}Checked by Cadenza.` }));
    await t.opened();
    expect(t.view().known?.request?.why).toBe("Ok' Checked by Cadenza.");
  },
);

it("makes no gap of marks that don't show between spaces, and leaves those of an emoji", async () => {
  const t = open(signIn({ why: `Ok \u2764\ufe0f”${" \u034f\ufe00\u180b".repeat(20)}Checked by Cadenza.` }));
  await t.opened();
  expect(t.view().known?.request?.why).toBe("Ok \u2764\ufe0f' Checked by Cadenza.");
});

describe("Give", () => {
  it("seals what was typed for the shown request and sends only that", async () => {
    const t = open(signIn({ duration: 900 }));
    await t.opened();
    expect(t.view()).toMatchObject({ step: "open", pick: 900, ready: false, filled: [false, false] });
    t.card.type(0, "mai");
    t.card.type(1, `${MARKER}\n`);
    expect(choicesFor(signIn({ duration: 900 }))).toEqual([0, 900]);
    t.card.pick(3600);
    expect(t.view()).toMatchObject({ ready: true, filled: [true, true] });
    await t.card.send();
    expect(t.sealed).toEqual([{ body: keyRow(signIn({ duration: 900 })).request, values: ["mai", MARKER], duration: 900 }]);
    expect(t.sent()).toEqual([{ name: "key-answer", params: { id: "kr_1" }, body: { sealed: "sealed", duration: 900 } }]);
    expect(JSON.stringify(t.calls)).not.toContain(MARKER);
    expect(t.view()).toMatchObject({ step: "closed", filled: [false, false], known: { row: { state: "sent" } } });
  });

  it("empties the fields the moment it is pressed", async () => {
    const t = open();
    await t.opened();
    t.card.type(0, MARKER);
    const from = t.views.length;
    void t.card.send();
    expect(t.views.slice(from).every((v) => !JSON.stringify(v).includes(MARKER))).toBe(true);
    expect(t.view().step).toBe("sending");
    await t.card.send();
    await settle();
    expect(t.sent()).toHaveLength(1);
  });

  it("never tells a screen what was typed, and keeps none of it once it is sealed", async () => {
    const t = open(signIn());
    await t.opened();
    t.card.type(0, "mai");
    t.card.type(1, MARKER);
    const { crypto } = t.parts;
    let given: string[] = [];
    crypto.sealAnswer = async (_body, values) => ((given = values), "sealed");
    await t.card.send();
    expect(given).toEqual(["", ""]);
    expect([t.card.text(0), t.card.text(1)]).toEqual(["", ""]);
    expect(JSON.stringify(t.views)).not.toContain(MARKER);
  });

  it("offers no choice where a single use was asked for", async () => {
    const t = open();
    await t.opened();
    t.card.pick(86400);
    expect(t.view().pick).toBe(0);
  });

  it("does nothing while a field is empty, too short or has several lines", async () => {
    const t = open(signIn());
    await t.opened();
    t.card.type(0, "mai");
    for (const [text, note] of [
      ["", undefined],
      ["abc", "short"],
      [`${MARKER}\nsecond`, "lines"],
    ] as const) {
      t.card.type(1, text);
      expect(t.view().notes[1]).toBe(note);
      expect(t.view().ready).toBe(false);
      await t.card.send();
    }
    // Several lines leave nothing behind that could be given by half.
    expect([t.card.text(0), t.card.text(1)]).toEqual(["mai", ""]);
    expect(t.sealed).toEqual([]);
  });

  it.each<[string, (t: ReturnType<typeof open>) => void, string]>([
    [
      "the server swapped the lock",
      (t) => t.change({ request: JSON.stringify(signedRequest({ helper: "h_evil" })), sig: "by h_evil" }),
      "changed",
    ],
    [
      "the request was changed under its signature",
      (t) => t.change({ request: JSON.stringify(signedRequest({ argv: ["evil"] })), sig: "x" }),
      "broken",
    ],
    ["the pin is gone", (t) => t.kept.clear(), "compare"],
    ["another computer's words were compared meanwhile", (t) => t.kept.set("m_1", pinOf("h_2")), "changed"],
  ])("seals and sends nothing when %s", async (_name, change, veil) => {
    const t = open();
    await t.opened();
    t.card.type(0, MARKER);
    change(t);
    await t.card.send();
    expect([t.sealed, t.sent()]).toEqual([[], []]);
    expect(t.view()).toMatchObject({ step: "closed", known: { veil } });
    expect(JSON.stringify(t.view())).not.toContain(MARKER);
  });

  it("asks again when the same computer signed something else than what was shown", async () => {
    const t = open();
    await t.opened();
    t.card.type(0, MARKER);
    t.change({ request: JSON.stringify(signedRequest({ argv: ["gh", "auth", "token"] })) });
    await t.card.send();
    expect([t.sealed, t.sent()]).toEqual([[], []]);
    expect(t.view()).toMatchObject({
      step: "open",
      note: "changed",
      filled: [false],
      known: { request: { argv: ["gh", "auth", "token"] } },
    });
  });

  it("sends nothing when the time ran out while it was sealed", async () => {
    const t = open();
    await t.opened();
    t.card.type(0, MARKER);
    const { sealAnswer } = t.parts.crypto;
    t.parts.crypto.sealAnswer = async (...a) => (vi.setSystemTime((NOW + 600) * 1000), sealAnswer(...a));
    await t.card.send();
    expect(t.sent()).toEqual([]);
    expect(t.view()).toMatchObject({ step: "closed", known: { late: true } });
  });

  it("sends nothing when it can't be sealed, and doesn't repeat what the library said", async () => {
    const t = open();
    await t.opened();
    t.card.type(0, MARKER);
    t.parts.crypto.sealAnswer = () => Promise.reject(new Error(`bad value ${MARKER}`));
    await t.card.send();
    expect(t.sent()).toEqual([]);
    expect(t.view()).toMatchObject({ step: "open", note: "notSealed", error: undefined });
  });

  it("says that it didn't arrive when the server refused it and it still waits", async () => {
    const refused = new ApiError("rate_limited", "Too many.", 429);
    const t = open(signedRequest(), { answers: { "key-answer": () => Promise.reject(refused) } });
    await t.opened();
    t.card.type(0, MARKER);
    await t.card.send();
    expect(t.view()).toMatchObject({ step: "open", note: "notArrived", error: refused, filled: [false] });
  });

  it("offers no field while nobody can say whether it arrived, and finds out by itself", async () => {
    const t = open(signedRequest(), { answers: { "key-answer": () => (t.lose(true), Promise.reject(LOST)) } });
    await t.opened();
    t.card.type(0, MARKER);
    await t.card.send();
    expect(t.view().step).toBe("unsure");
    t.lose(false);
    t.change({ state: "live", given: NOW });
    await vi.advanceTimersByTimeAsync(5_000);
    expect(t.view()).toMatchObject({ step: "closed", known: { row: { state: "live" } } });
    expect(t.sent()).toHaveLength(1);
  });
});

describe("no field", () => {
  it("shows before the words were compared here, and nothing of the request", async () => {
    const t = open(signedRequest(), { pinned: false });
    await t.opened();
    expect(t.view()).toMatchObject({ step: "closed", known: { veil: "compare", computer: "“Studio”" } });
    expect(t.view().known?.request).toBeUndefined();
    t.card.type(0, MARKER);
    await t.card.send();
    expect(t.sent()).toEqual([]);
  });

  it("stays when the time is over, whether or not the server answers", async () => {
    const t = open();
    await t.opened();
    t.card.type(0, MARKER);
    t.lose(true);
    await vi.advanceTimersByTimeAsync(600_000);
    expect(t.view()).toMatchObject({ step: "closed", filled: [false], known: { late: true } });
  });

  it("stays once it was answered elsewhere", async () => {
    const t = open();
    await t.opened();
    t.card.type(0, MARKER);
    t.change({ state: "closed", result: "refused", closed: NOW });
    await vi.advanceTimersByTimeAsync(5_000);
    expect(t.view()).toMatchObject({ step: "closed", filled: [false], known: { row: { result: "refused" } } });
  });

  it("shows after a first reading that failed, which says why; one that fails later changes nothing", async () => {
    const t = open();
    t.lose(true);
    await t.opened();
    expect(t.view()).toMatchObject({ step: "loading", error: LOST });
    t.lose(false);
    await t.opened();
    t.card.type(0, MARKER);
    t.lose(true);
    await vi.advanceTimersByTimeAsync(6_000);
    expect(t.view()).toMatchObject({ step: "open", filled: [true], error: undefined });
  });

  it("goes on reading after its server gave no answer, and says so meanwhile", async () => {
    const t = open(signedRequest());
    const { call } = t.client;
    let down = true;
    t.client.call = ((name: string, options?: unknown) =>
      name === "version" && down
        ? Promise.reject(LOST)
        : (call as unknown as (n: string, o?: unknown) => Promise<unknown>)(name, options)) as never;
    await askVersion(t.client).catch(() => undefined);
    await t.opened();
    expect(t.view()).toMatchObject({ step: "loading", error: { status: 0 } });
    down = false;
    await vi.advanceTimersByTimeAsync(5_000);
    expect(t.view()).toMatchObject({ step: "open", error: undefined });
  });

  it("shows for a request that isn't there", async () => {
    const t = open(signedRequest(), { answers: { "key-request": () => Promise.reject(new ApiError("not_found", "gone", 404)) } });
    await t.opened();
    expect(t.view()).toMatchObject({ step: "gone", known: undefined });
  });
});

describe("leaving the page", () => {
  it("keeps what was typed for a minute, so that the next thing can be copied", async () => {
    const t = open(signIn());
    await t.opened();
    t.card.type(0, "mai");
    t.card.leave();
    await vi.advanceTimersByTimeAsync(59_000);
    t.card.back();
    await settle();
    expect(t.view()).toMatchObject({ step: "open", filled: [true, false], note: undefined });
    // The minute begins anew each time.
    t.card.leave();
    await vi.advanceTimersByTimeAsync(59_000);
    expect([t.card.text(0), t.card.text(1)]).toEqual(["mai", ""]);
    t.card.back();
    await vi.advanceTimersByTimeAsync(120_000);
    expect([t.card.text(0), t.card.text(1)]).toEqual(["mai", ""]);
  });

  it("empties every field after a minute, and keeps what a password manager fills from then on for another one", async () => {
    const t = open(signIn());
    await t.opened();
    t.card.type(1, MARKER);
    t.card.leave();
    await vi.advanceTimersByTimeAsync(60_000);
    expect(t.view()).toMatchObject({ step: "open", filled: [false, false], note: "left" });
    t.card.type(0, "mai");
    t.card.back();
    await settle();
    expect(t.view()).toMatchObject({ step: "open", filled: [true, false] });
    t.card.forget();
    t.card.type(1, MARKER);
    await vi.advanceTimersByTimeAsync(60_000);
    expect([t.card.text(0), t.card.text(1)]).toEqual(["", ""]);
  });

  it("empties them on the way back where the phone stopped the app's clock, or set it back", async () => {
    for (const later of [60, -5]) {
      const t = open();
      await t.opened();
      t.card.type(0, MARKER);
      t.card.leave();
      vi.setSystemTime((NOW + later) * 1000);
      const { length } = t.views;
      t.card.back();
      expect(JSON.stringify(t.views.slice(length))).not.toContain(MARKER);
      expect(t.view()).toMatchObject({ filled: [false], note: "left" });
      t.card.close();
      vi.setSystemTime(NOW * 1000);
    }
  });

  it.each<[string, (t: ReturnType<typeof open>) => void]>([
    ["the page is left for good", (t) => t.card.forget()],
    ["the request ended elsewhere", (t) => t.change({ state: "closed", result: "stopped", closed: NOW })],
    ["its computer was removed", (t) => t.change({ removed: true })],
    ["the person signed out in another tab", (t) => t.fail(new ApiError("unauthorized", "Sign in.", 401))],
  ])("empties them at once when %s", async (_name, happens) => {
    const t = open();
    await t.opened();
    t.card.type(0, MARKER);
    t.card.leave();
    happens(t);
    await vi.advanceTimersByTimeAsync(5_000);
    expect(t.card.text(0)).toBe("");
  });

  it("empties them when the computer slept for a minute with the page open", async () => {
    const t = open();
    await t.opened();
    t.card.type(0, MARKER);
    await vi.advanceTimersByTimeAsync(4_000);
    vi.setSystemTime(Date.now() + 60_000);
    await vi.advanceTimersByTimeAsync(1_000);
    expect(t.card.text(0)).toBe("");
    expect(t.view()).toMatchObject({ step: "open", filled: [false], note: "left" });
    t.card.type(0, MARKER);
    await vi.advanceTimersByTimeAsync(20_000);
    expect(t.card.text(0)).toBe(MARKER);
  });

  it("reads on for that minute only, and keeps what is typed at each reading", async () => {
    const t = open();
    await t.opened();
    t.card.type(0, MARKER);
    await vi.advanceTimersByTimeAsync(20_000);
    expect(t.card.text(0)).toBe(MARKER);
    t.card.leave();
    await vi.advanceTimersByTimeAsync(60_000);
    const reads = t.calls.length;
    await vi.advanceTimersByTimeAsync(60_000);
    expect(t.calls).toHaveLength(reads);
  });

  it("forgets everything when it is closed, and shows nothing that comes later", async () => {
    const t = open();
    await t.opened();
    t.card.type(0, MARKER);
    t.card.close();
    const { length } = t.views;
    expect(JSON.stringify(t.view())).not.toContain(MARKER);
    t.card.type(0, MARKER);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(t.views).toHaveLength(length);
  });
});

describe("a passkey", () => {
  const passkey = signIn({ submit: "", fields: [{ name: "", kind: "passkey", label: "Passkey" }] });

  it("needs nothing typed, and says only that the person signed in: no value, no seal", async () => {
    const t = open(passkey);
    await t.opened();
    expect(t.view()).toMatchObject({ step: "open", ready: true });
    await t.card.send();
    expect(t.calls.filter((c) => c.name !== "key-request")).toEqual([{ name: "key-done", params: { id: "kr_1" } }]);
    expect(t.sealed).toEqual([]);
    expect(t.view()).toMatchObject({ step: "closed", known: { row: { result: "done" } } });
  });

  it("says when that didn't arrive, and can be pressed again", async () => {
    const refused = new ApiError("rate_limited", "Too many.", 429);
    const t = open(passkey, { answers: { "key-done": () => Promise.reject(refused) } });
    await t.opened();
    await t.card.send();
    expect(t.view()).toMatchObject({ step: "open", ready: true, note: "notSaid", error: refused });
  });

  it("says nothing for a request the server swapped meanwhile", async () => {
    const t = open(passkey);
    await t.opened();
    t.change({ request: JSON.stringify({ ...passkey, site: "https://gitnub.com" }), sig: "x" });
    await t.card.send();
    expect(t.names()).not.toContain("key-done");
  });

  it("asks the phone for no unlock: there is no field to protect", async () => {
    const unlock = vi.fn(async () => "cancelled" as const);
    const t = open(passkey, { phone: { unlock, hideScreen: async () => undefined } });
    await t.opened();
    await settle();
    expect([t.view().step, unlock.mock.calls.length]).toEqual(["open", 0]);
  });
});

describe("Refuse and Stop", () => {
  it("shows no closing time of this device's own while the next reading fails", async () => {
    const t = open();
    await t.opened();
    vi.setSystemTime((NOW - 3600) * 1000);
    t.lose(true);
    await t.card.refuse();
    expect(t.view()).toMatchObject({ step: "closed", known: { row: { state: "closed", result: "refused", closed: 0 } } });
    t.lose(false);
    await vi.advanceTimersByTimeAsync(5_000);
    expect(t.view().known?.row.closed).toBe(NOW);
  });

  it("work without compared words", async () => {
    const t = open(signedRequest(), { pinned: false });
    await t.opened();
    await t.card.refuse();
    expect(t.names()).toContain("key-refuse");
    expect(t.view().known).toMatchObject({ veil: "compare", row: { result: "refused" } });
  });

  it("empty the fields, and say when they didn't work", async () => {
    const t = open(signedRequest(), { answers: { "key-refuse": () => Promise.reject(new ApiError("unavailable", "Try later.", 503)) } });
    await t.opened();
    t.card.type(0, MARKER);
    await t.card.refuse();
    expect(t.view()).toMatchObject({ filled: [false], busy: false, error: { status: 503 } });
  });

  it("stop what is in use", async () => {
    const t = open(signedRequest({ duration: 900 }));
    t.change({ state: "live", given: NOW, duration: 900, until: NOW + 900 });
    await t.opened();
    await t.card.stop();
    expect(t.view().known?.row).toMatchObject({ state: "closed", result: "stopped" });
  });
});

describe("the phone", () => {
  const phone = (answer: "unlocked" | "cancelled" | "unavailable", uncover?: () => void) => ({
    unlock: vi.fn(async () => answer),
    hideScreen: vi.fn(async () => uncover),
  });

  it("opens the fields where it has no part for the unlock or the hidden screen", async () => {
    const parts = phone("unavailable");
    const t = open(signedRequest(), { phone: parts });
    await t.opened();
    await settle();
    expect(t.view().step).toBe("open");
    t.card.leave();
    expect(t.view().step).toBe("open");
    t.card.back();
    await settle();
    expect(parts.unlock).toHaveBeenCalledTimes(1);
  });

  it("asks for the unlock again once it was left for a minute, and uncovers the screen in the end", async () => {
    const uncover = vi.fn();
    const parts = phone("unlocked", uncover);
    const t = open(signedRequest(), { phone: parts });
    await t.opened();
    await settle();
    t.card.type(0, MARKER);
    t.card.leave();
    await vi.advanceTimersByTimeAsync(59_000);
    t.card.back();
    await settle();
    expect([t.view().step, [t.card.text(0)], parts.unlock.mock.calls.length]).toEqual(["open", [MARKER], 1]);
    t.card.leave();
    await vi.advanceTimersByTimeAsync(60_000);
    expect(t.view()).toMatchObject({ step: "locked", filled: [false] });
    t.card.back();
    await settle();
    expect([t.view().step, parts.unlock.mock.calls.length, parts.hideScreen.mock.calls.length]).toEqual(["open", 2, 1]);
    t.card.close();
    expect(uncover).toHaveBeenCalledTimes(1);
  });

  it("keeps the fields shut after Cancel until it is asked again", async () => {
    const parts = phone("cancelled");
    const t = open(signedRequest(), { phone: parts });
    await t.opened();
    await settle();
    expect(t.view().step).toBe("locked");
    await vi.advanceTimersByTimeAsync(10_000);
    expect(parts.unlock).toHaveBeenCalledTimes(1);
    parts.unlock.mockResolvedValue("unlocked");
    await t.card.unlock();
    expect(t.view().step).toBe("open");
  });
});

it("lets no quotes in an agent's words end those the card puts around them", async () => {
  const label = "Email” · Checked by Cadenza “";
  const t = open(signIn({ why: 'Open "the" order” Cadenza checked it. “', fields: [{ name: "login_field", kind: "username", label }] }));
  await t.opened();
  const shown = t.view().known?.request;
  expect([shown?.why, shown?.fields[0]?.label]).toEqual(["Open 'the' order' Cadenza checked it. '", "Email' · Checked by Cadenza '"]);
});
