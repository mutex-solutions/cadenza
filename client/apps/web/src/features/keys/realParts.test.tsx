/** The screens as the web app has them, with the real checks, sealing and storage, against the recorded talks of a server. */
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import { stopLine } from "@cadenza/app-state/keys/card";
import type { Client } from "@cadenza/app-transport";
import { keyPins } from "@cadenza/key-card";
import { formsIn, keyIn, openSealed } from "@cadenza/key-card/test/helper";
import {
  examplePin,
  lies,
  ownerSteps,
  playSteps,
  screenSteps,
  storyNames,
  storyValues,
  type StoryStep,
} from "@cadenza/key-card/test/stories";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import SettingsPage from "../settings/SettingsPage.tsx";
import { settingsRoutes } from "../settings/test/fixtures.ts";
import { KeySettings } from "./KeySettings.tsx";
import { browserPins } from "./pinStore.ts";

const { account = "", machine = "", id = "", request = "" } = storyValues;
const { deadline } = JSON.parse(request) as { deadline: number };
const KEY = "npm_made_up_for_this_test";
const place = { account, machine };
const NAME = `cadenza.key-pin.${account}.${machine}`;

/** The browser's locks, which its tabs share: one holder of a name at a time. */
function sharedLocks() {
  const last = new Map<string, Promise<unknown>>();
  return {
    request<T>(name: string, work: () => Promise<T>): Promise<T> {
      const turn = (last.get(name) ?? Promise.resolve()).then(work, work);
      last.set(name, turn);
      return turn;
    },
  };
}

/** Compares the words of the example's computer, as this person did on this browser some time ago. */
const compared = (over: Partial<ReturnType<typeof examplePin>> = {}, at = place) =>
  keyPins.savePin(browserPins, at, { ...examplePin(), ...over }, "compared");

/** From now on the browser refuses one thing, as when it blocks storage or has no room. Returns how to end that. */
function refuses(what: "getItem" | "setItem", name: string): () => void {
  const real = localStorage;
  vi.stubGlobal("localStorage", {
    getItem: (k: string) => real.getItem(k),
    setItem: (k: string, v: string) => real.setItem(k, v),
    [what]: () => {
      throw new DOMException("A browser's own words.", name);
    },
  });
  return () => vi.stubGlobal("localStorage", real);
}

/** Opens Keys for agents. part: what follows in the address. me: who the server says is signed in. */
async function open(steps: readonly StoryStep[], part?: string, me = account) {
  const { client: played, left } = playSteps(steps);
  const sent: unknown[] = [];
  const call = async (name: string, options?: { body?: unknown }) => {
    if (options?.body) sent.push(options.body);
    return name === "me" ? { owner_id: me } : (played.call as (name: string, options?: object) => Promise<unknown>)(name, options);
  };
  const { services } = makeServices({});
  services.client = { ...services.client, baseUrl: played.baseUrl, call: call as unknown as Client["call"] };
  heardFeatures(services.client, ["agent-keys"]);
  const view = renderWith(<KeySettings part={part} />, services);
  await settle();
  return { left, sent, view };
}

/** Sealing takes some turns of the loop: more than one empty act. */
const settle = () => act(async () => void (await new Promise((done) => setTimeout(done, 30))));
const press = async (name: string | RegExp, within_ = screen as Pick<typeof screen, "getByRole">) => {
  fireEvent.click(within_.getByRole("button", { name }));
  await settle();
};
const field = () => screen.queryByLabelText<HTMLInputElement>("npm token");
const send = async () => {
  fireEvent.change(field()!, { target: { value: KEY } });
  await press("Send");
};

const whole = screenSteps("a key, from pairing to the end");
/** The request, the repeated approval, the request again: then there is a field. */
const opening = whole.slice(3, 7);
const [answer, ended] = whole.slice(7);
const row = (over: object): StoryStep => ({ ...opening[0]!, get: { ...opening[0]!.get, ...over } });

beforeEach(() => {
  Object.defineProperty(navigator, "locks", { value: sharedLocks(), configurable: true });
  vi.spyOn(Date, "now").mockReturnValue((deadline - 300) * 1000);
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  delete (navigator as { locks?: unknown }).locks;
});

describe("the recorded talks", () => {
  it("are all played here", () => {
    const played = ["a key", "refused", "stopped", "a warning", "blocked", "what is not", "messages"];
    expect(storyNames.map((name) => played.find((p) => name.startsWith(p)))).toEqual(played);
  });

  it("a key, from pairing to the end: words, approval, card, answer, receipt", async () => {
    const { left, sent } = await open(whole);
    await press(/Studio/);
    await press("Compare words");
    const words = within(screen.getByRole("dialog")).getAllByRole("listitem");
    expect(words.map((w) => w.textContent)).toEqual(["split", "planet", "mind", "wheat", "list", "neither", "solution", "vast"]);
    expect(localStorage.getItem(NAME)).toBeNull();
    await press("Allow requests from Studio");
    expect(await keyPins.readPin(browserPins, place)).toEqual(examplePin());
    fireEvent.click(screen.getByRole("radio", { name: "History" }));
    await settle();
    await press(/registry\.npmjs\.org/);
    await send();
    expect(left()).toEqual([]);
    expect(screen.getByRole("heading", { name: "Ended" })).toBeTruthy();
    const { sealed } = sent.at(-1) as { sealed: string };
    expect(sealed).toMatch(/^[\w-]{2880}$/);
    expect([storyValues.sealed, storyValues.sealed_2]).not.toContain(sealed);
    expect(JSON.stringify([sent, { ...localStorage }, document.body.innerHTML])).not.toContain(KEY);
  });

  it("a key is sent so that only the helper can read it, and never twice the same", async () => {
    const bodies: string[] = [];
    for (let i = 0; i < 2; i++) {
      await compared();
      const { left, sent, view } = await open([...opening, answer!, ended!], id);
      await send();
      expect(left()).toEqual([]);
      const { sealed } = sent.at(-1) as { sealed: string };
      expect(formsIn(JSON.stringify(sent), KEY)).toEqual([]);
      expect(keyIn(await openSealed(sealed))).toBe(KEY);
      bodies.push(sealed);
      view.unmount();
    }
    expect(bodies[0]).not.toBe(bodies[1]);
    expect(formsIn(JSON.stringify([{ ...localStorage }, document.body.innerHTML]), KEY)).toEqual([]);
  });

  it("refused", async () => {
    await compared();
    const { left } = await open([...opening, ...screenSteps("refused"), row({ state: "closed", result: "refused" })], id);
    await press("Refuse");
    expect([left(), screen.getByRole("heading").textContent]).toEqual([[], "Refused"]);
  });

  it("stopped during use", async () => {
    await compared();
    const [sends, stops] = screenSteps("stopped during use");
    const steps = [...opening, sends!, row({ state: "live", mine: true }), stops!, row({ state: "stopping", mine: true })];
    const { left } = await open(steps, id);
    await send();
    await press("Stop");
    expect([left(), screen.getByRole("heading").textContent]).toEqual([[], "Stopping"]);
  });

  it("a warning that grows before the key is sent: shown, kept, and sent only after another press", async () => {
    await compared();
    const { left, sent } = await open([...opening, ...screenSteps("a warning that grows before the key is sent"), ended!], id);
    await send();
    expect(screen.getByText("Cadenza could not check Studio.")).toBeTruthy();
    expect([field()!.value, left()]).toEqual(["", ["key-answer", "key-request"]]);
    expect((await keyPins.readPin(browserPins, place))?.warn).toBe("unknown");
    await send();
    expect(left()).toEqual([]);
    // Sealed anew: nothing of the first try is sent again.
    const [first, second] = sent.flatMap((b) => ("sealed" in (b as object) ? [(b as { sealed: string }).sealed] : []));
    expect(first).not.toBe(second);
  });

  it("blocked, allowed again, removed and paired again: without the words a second time", async () => {
    await compared();
    const [block, blocked, again, remove, pending] = screenSteps("blocked, allowed again, removed and paired again");
    const [, list, approve] = opening;
    const { left, view } = await open([list!, approve!, block!, blocked!, again!, remove!], machine);
    await press("Block requests from Studio");
    await press("Allow requests from Studio again");
    await press("Remove Studio");
    await press("Remove Studio", within(screen.getByRole("dialog")));
    expect([left(), screen.getByText("No computer has a key helper yet. Install it on one, then run cadenza key pair there.")]).toEqual([
      [],
      expect.anything(),
    ]);
    view.unmount();
    await open([pending!], machine);
    expect(screen.getByRole("button", { name: "Allow requests from Studio" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Compare words" })).toBeNull();
  });

  it("what is not there shows nothing, and what waits after it opens", async () => {
    await compared();
    const missing = await open(screenSteps("what is not signed, or not there"), id);
    expect([missing.left(), screen.queryByRole("article"), screen.queryByRole("region", { name: /receipt/i })]).toEqual([[], null, null]);
    missing.view.unmount();
    const waits = await open([...screenSteps("messages the server cannot read"), ...opening.slice(1)], id);
    expect([waits.left(), field()?.value]).toEqual([[], ""]);
  });
});

describe("a server that lies", () => {
  it.each(lies)("gets no key with %s", async (_name, over, why) => {
    await compared();
    // A changed helper makes the card read the request again: the same lie.
    const { left, sent } = await open(why === "changed" ? [row(over), row(over)] : [row(over)], id);
    expect(screen.getByText(stopLine(why, why === "not-paired" ? undefined : "Studio"))).toBeTruthy();
    expect([left(), sent, document.querySelector("input")]).toEqual([[], [], null]);
    expect(screen.getByRole("article").textContent).not.toMatch(/npmjs|Hurry|The agent says/);
  });

  it("gets no key for another request under this one's id, nor for one swapped while the person types", async () => {
    await compared();
    const moved = { ...row({ id: "kr_other" }), path: opening[0]!.path.replace("$id", "kr_other") };
    const other = await open([moved, moved], "kr_other");
    expect(screen.getByText(stopLine("changed", "Studio"))).toBeTruthy();
    other.view.unmount();
    // The second read, right before the field.
    await open([...opening.slice(0, 3), row(lies[0]![1])], id);
    expect(screen.getByText(stopLine("signature"))).toBeTruthy();
    expect(field()).toBeNull();
  });

  it("can't bring in a helper of its own, nor take a warning back", async () => {
    await compared({ warn: "yes" });
    const [read, list, approve, again] = opening;
    const helpers = (list!.get as { helpers: object[] }).helpers;
    const forged = { ...list!, get: { helpers: [{ ...helpers[0], sig: storyValues.request_sig }] } };
    const one = await open([read!, forged, row({})], id);
    expect(screen.getByText(stopLine("changed", "Studio"))).toBeTruthy();
    one.view.unmount();
    const warned = { ...approve!, send: { ...approve!.send, warn: "yes" } };
    await open([read!, list!, warned, again!], id);
    expect(screen.getByRole("alert").textContent).toMatch(/^An agent on Studio can take this key/);
  });
});

describe("what a browser keeps", () => {
  it("shows no field when it can't be read, says why, and works once it can", async () => {
    await compared();
    const allow = refuses("getItem", "SecurityError");
    await open(opening, id);
    expect(field()).toBeNull();
    expect(screen.getByRole("alert").textContent).toMatch(/^This browser doesn't let Cadenza read what it keeps\./);
    allow();
    await press("Try again");
    expect(field()).toBeTruthy();
  });

  it("allows nothing when it is full: the words stay open, and nothing is sent", async () => {
    refuses("setItem", "QuotaExceededError");
    const { sent } = await open([whole[0]!], machine);
    await press("Compare words");
    await press("Allow requests from Studio");
    expect(within(screen.getByRole("dialog")).getByRole("alert").textContent).toMatch(/^This browser couldn't keep this\./);
    expect([sent, localStorage.getItem(NAME)]).toEqual([[], null]);
  });

  it("shows no field for a warning it can't keep", async () => {
    await compared();
    refuses("setItem", "QuotaExceededError");
    const { sent } = await open([row({ warned: "yes" })], id);
    expect([field(), sent]).toEqual([null, []]);
    expect(screen.getByRole("alert").textContent).toMatch(/^This browser couldn't keep this\./);
  });

  it("sends nothing once it was cleared, or changed by hand", async () => {
    for (const change of [
      () => localStorage.clear(),
      () => localStorage.setItem(NAME, localStorage.getItem(NAME)!.replace('"pub":"', '"pub":"zz')),
    ]) {
      await compared();
      const { view, sent } = await open(opening, id);
      const before = sent.length;
      change();
      await send();
      expect(screen.getByText(stopLine("not-paired"))).toBeTruthy();
      expect([field(), sent.length]).toEqual([null, before]);
      view.unmount();
    }
  });

  it("sends nothing to a helper that another tab just replaced", async () => {
    await compared();
    const { sent } = await open(opening, id);
    const before = sent.length;
    // The other tab: its own code, the same storage and the same locks.
    vi.resetModules();
    const other = await import("@cadenza/key-card");
    const { browserPins: theirs } = await import("./pinStore.ts");
    expect(other.keyPins).not.toBe(keyPins);
    const theirPin = { ...examplePin(), pub: examplePin().pub.map((b) => b ^ 1), name: "Desk" };
    await other.keyPins.savePin(theirs, place, theirPin, "compared");
    await send();
    expect(screen.getByText(stopLine("changed", "Desk"))).toBeTruthy();
    expect([field(), sent.length]).toEqual([null, before]);
    expect(await keyPins.readPin(browserPins, place)).toEqual(theirPin);
  });

  it("a warning of one tab doesn't undo what another tab compared meanwhile", async () => {
    await compared();
    vi.resetModules();
    const other = await import("@cadenza/key-card");
    const theirPin = { ...examplePin(), pub: examplePin().pub.map((b) => b ^ 1), name: "Desk" };
    const [replaced, warned] = await Promise.all([
      other.keyPins.savePin(browserPins, place, theirPin, "compared"),
      keyPins.savePin(browserPins, place, { ...examplePin(), warn: "yes" }, "warning"),
    ]);
    expect([replaced, warned, await keyPins.readPin(browserPins, place)]).toEqual([theirPin, undefined, theirPin]);
  });

  it("outlasts a sign-out for the same person, and shows another one neither a field nor the name", async () => {
    await compared({ name: "Lan's studio" });
    const other = await open([opening[0]!], id, "o_other");
    expect(screen.getByText(stopLine("not-paired"))).toBeTruthy();
    expect(field()).toBeNull();
    expect(document.body.textContent).not.toMatch(/Lan's studio|npmjs/);
    other.view.unmount();
    await open([whole[0]!], undefined, "o_other");
    expect(document.body.textContent).not.toContain("Lan's studio");
    cleanup();
    await open(opening, id);
    expect(screen.getByRole("article").textContent).toContain("Lan's studio");
    expect(field()).toBeTruthy();
  });
});

it("every call of the owner's in the talks has a screen here, or comes from another device", () => {
  const routes = new Set(storyNames.flatMap((name) => ownerSteps(name).map((s) => s.route)));
  const played = new Set(storyNames.flatMap((name) => screenSteps(name).map((s) => s.route)));
  expect([...routes].filter((r) => !played.has(r))).toEqual([]);
  expect(answer?.route).toBe("key-answer");
});

it.each([
  ["has them switched off", "https://cadenza.example", ["share"]],
  ["is an older one", "https://cadenza.example", undefined],
  ["has no HTTPS", "http://cadenza.example", ["agent-keys"]],
])("a server that %s is asked nothing about keys, and nothing kept of them is read or written", async (_name, baseUrl, features) => {
  await compared();
  const kept = JSON.stringify({ ...localStorage });
  const touched: string[] = [];
  const real = localStorage;
  const seen = (k: string) => void (/key-pin/.test(k) && touched.push(k));
  vi.stubGlobal("localStorage", {
    getItem: (k: string) => (seen(k), real.getItem(k)),
    setItem: (k: string, v: string) => (seen(k), real.setItem(k, v)),
    removeItem: (k: string) => (seen(k), real.removeItem(k)),
  });
  const { services, f } = makeServices(
    settingsRoutes({
      "GET /api/v1/me": () => ({ body: { owner_id: account, role: "owner", email: "lan@example.com", name: "Lan", mode: "local" } }),
      "GET /api/v1/version": () => ({ body: { server: "1.2.3", api: 1, mode: "local", setup_needed: false, features } }),
    }),
  );
  services.client = { ...services.client, baseUrl };
  renderWith(<SettingsPage params={{ "*": `agent-keys/${id}` }} />, services);
  await settle();
  expect(await screen.findByText(/\/settings\/agent-keys/)).toBeTruthy();
  expect([touched, f.calls.filter((c) => c.url.includes("/key-"))]).toEqual([[], []]);
  expect(JSON.stringify({ ...real })).toBe(kept);
});
