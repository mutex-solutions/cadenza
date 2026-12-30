import type { Client } from "@cadenza/app-transport";
import { afterEach, describe, expect, it, vi } from "vitest";
import { askServerHas, askVersion, heardFeatures, heardHas, readVersion } from "../serverFeatures.ts";
import { askKeys, askKeysAgain, followKeys, keysKnown, keySwitch, whenKeysKnown } from "./switch.ts";

const url = "https://cadenza.example.com";
const server = (version: () => Promise<unknown>) => ({ call: vi.fn(version) }) as unknown as Client;
const yes = { features: ["share", "agent-keys-v2"] };

/** A source whose first answer waits for release; those after it come at once. */
function slowFirst(first: () => unknown, next: () => unknown) {
  let release!: () => void;
  const late = new Promise<void>((done) => (release = done));
  let asked = 0;
  const client = server(async () => (asked++ ? next() : late.then(first)));
  return { client, release };
}

describe("what is known of a source's keys", () => {
  it.each<[string, () => Promise<unknown>, string, boolean | undefined]>([
    ["a server that names them", async () => yes, url, true],
    ["a source without HTTPS", async () => yes, "http://cadenza.example.com", false],
    ["a server with the switch off", async () => ({ features: ["share"] }), url, false],
    ["a server with only the old protocol", async () => ({ features: ["agent-keys"] }), url, false],
    ["an older server", async () => ({}), url, false],
    ["a server that answers 404 or not at all", () => Promise.reject(new Error("404")), url, undefined],
  ])("is what it said when asked: %s", async (_name, version, at, known) => {
    const client = server(version);
    expect(keysKnown(client, at)).toBeUndefined();
    await askKeys(client);
    expect(keysKnown(client, at)).toBe(known);
  });

  it("is what a newer answer said, not the late one to the question that was waited for", async () => {
    const no = { features: [] };
    const fails = () => {
      throw new Error("404");
    };
    for (const [first, next, known] of [
      [() => yes, () => no, false],
      [() => yes, fails, undefined],
      [() => no, () => yes, true],
      [fails, () => yes, true],
    ] as const) {
      const { client, release } = slowFirst(first, next);
      const asking = askKeys(client);
      await readVersion(client).catch(() => undefined);
      release();
      // Nothing to decide by comes back.
      expect(await asking).toBeUndefined();
      expect(keysKnown(client, url)).toBe(known);
    }
  });

  it("stays a no when the source gives no answer after it, and is unknown after a yes", async () => {
    const away = server(() => Promise.reject(new Error("offline")));
    heardFeatures(away, []);
    await askKeys(away);
    expect(keysKnown(away, url)).toBe(false);
    heardFeatures(away, ["agent-keys-v2"]);
    await askKeys(away);
    expect(keysKnown(away, url)).toBeUndefined();
  });

  it("is asked again only of a source that named them before", async () => {
    const source = server(async () => yes);
    await askKeysAgain(source);
    heardFeatures(source, ["share"]);
    await askKeysAgain(source);
    expect(source.call).not.toHaveBeenCalled();
    heardFeatures(source, ["agent-keys-v2"]);
    await askKeysAgain(source);
    expect(source.call).toHaveBeenCalledTimes(1);
  });

  it("is told each time the source was asked something", async () => {
    const source = server(() => Promise.reject(new Error("offline")));
    const told: unknown[] = [];
    const stop = whenKeysKnown(source, url, (known) => told.push(known));
    heardFeatures(source, ["agent-keys-v2"]);
    await askKeys(source);
    heardFeatures(source);
    stop();
    heardFeatures(source, ["agent-keys-v2"]);
    expect(told).toEqual([true, undefined, false]);
  });

  it("can't be asked for as other features are, where one answer decides", () => {
    const source = server(async () => yes);
    // @ts-expect-error -- only keysKnown says it
    heardHas(source, "agent-keys-v2");
    // @ts-expect-error -- only keysKnown says it
    void askServerHas(source, "agent-keys-v2");
  });
});

describe("following a source whose keys are on show", () => {
  afterEach(() => vi.useRealTimers());

  it("tells at once when the source says no or gives no answer, whoever asked", async () => {
    let answer: () => Promise<unknown> = async () => ({ features: [] });
    const source = server(() => answer());
    const told: boolean[] = [];
    const { keys, shown, screens } = setup();
    heardFeatures(source, ["agent-keys-v2"]);
    const stop = followKeys(source, url, keys, (yes) => told.push(yes));
    await askVersion(source);
    answer = () => Promise.reject(new Error("404"));
    await askVersion(source).catch(() => undefined);
    heardFeatures(source, ["agent-keys-v2"]);
    heardFeatures(source);
    expect(told).toEqual([true, false, false, true, false]);
    expect(shown.at(-1)).toBeNull();
    heardFeatures(source, ["agent-keys-v2"]);
    await vi.waitFor(() => expect(shown.at(-1)).toBe(screens));
    stop();
    heardFeatures(source, ["agent-keys-v2"]);
    expect(told).toHaveLength(6);
  });

  it("believes what the source said last, not an earlier yes", async () => {
    vi.useFakeTimers();
    const source = server(() => Promise.reject(new Error("offline")));
    const told: boolean[] = [];
    const { keys, load } = setup();
    heardFeatures(source, ["agent-keys-v2"]);
    heardFeatures(source, []);
    followKeys(source, url, keys, (yes) => told.push(yes))();
    expect(told).toEqual([false]);
    heardFeatures(source, ["agent-keys-v2"]);
    await askVersion(source).catch(() => undefined);
    const stop = followKeys(source, url, keys, (yes) => told.push(yes));
    expect(told).toEqual([false, false]);
    expect(load).not.toHaveBeenCalled();
    // One that gave no answer may still have them.
    await vi.advanceTimersByTimeAsync(30_000);
    expect(source.call).toHaveBeenCalledTimes(2);
    stop();
  });

  it("asks again by itself, also after no answer, until the source says no", async () => {
    vi.useFakeTimers();
    let answer: () => Promise<unknown> = () => Promise.reject(new Error("offline"));
    const source = server(() => answer());
    const told: boolean[] = [];
    const { keys } = setup();
    heardFeatures(source, ["agent-keys-v2"]);
    const stop = followKeys(source, url, keys, (yes) => told.push(yes));
    await vi.advanceTimersByTimeAsync(30_000);
    answer = async () => ({ features: ["agent-keys-v2"] });
    await vi.advanceTimersByTimeAsync(30_000);
    answer = async () => ({ features: ["share"] });
    await vi.advanceTimersByTimeAsync(30_000);
    expect(told).toEqual([true, false, true, false]);
    await vi.advanceTimersByTimeAsync(300_000);
    expect(source.call).toHaveBeenCalledTimes(3);
    stop();
    const left = followKeys(source, url, keys, (yes) => told.push(yes));
    left();
    await vi.advanceTimersByTimeAsync(300_000);
    expect(source.call).toHaveBeenCalledTimes(3);
  });

  it("asks nothing by itself of a source that never named keys or took them back, also after no answer", async () => {
    vi.useFakeTimers();
    for (const said of [undefined, ["share"]]) {
      const source = server(() => Promise.reject(new Error("offline")));
      if (said) heardFeatures(source, said);
      const { keys, load } = setup();
      const stop = followKeys(source, url, keys, () => undefined);
      await askKeys(source);
      await vi.advanceTimersByTimeAsync(300_000);
      expect(source.call).toHaveBeenCalledTimes(1);
      expect(load).not.toHaveBeenCalled();
      stop();
    }
  });
});

function setup() {
  const screens = { title: "a stand-in" } as never;
  const load = vi.fn(async () => screens);
  const shown: unknown[] = [];
  const failed = vi.fn();
  return { screens, load, shown, failed, keys: keySwitch(load, (s) => shown.push(s), failed) };
}

describe("the screens about keys for agents", () => {
  it("are not loaded where no keys are offered", async () => {
    const { load, shown, keys } = setup();
    await keys.show(null);
    expect(load).not.toHaveBeenCalled();
    expect(shown).toEqual([]);
  });

  it("load once for a source that offers them", async () => {
    const { screens, load, shown, keys } = setup();
    await keys.show(url);
    await keys.show(url);
    expect(load).toHaveBeenCalledTimes(1);
    expect(shown).toEqual([null, screens]);
  });

  it("close when the source stops offering them, and load again for another", async () => {
    const { load, shown, keys } = setup();
    await keys.show(url);
    await keys.show(null);
    expect(shown.at(-1)).toBeNull();
    expect(load).toHaveBeenCalledTimes(1);
    await keys.show("https://other.example.com");
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("stay away when they arrive after the source is gone", async () => {
    let arrive: (screens: never) => void = () => undefined;
    const shown: unknown[] = [];
    const keys = keySwitch(
      () => new Promise<never>((done) => (arrive = done)),
      (s) => shown.push(s),
      vi.fn(),
    );
    const opening = keys.show(url);
    await keys.show(null);
    arrive({ title: "late" } as never);
    await opening;
    expect(shown).toEqual([null, null]);
  });

  it("are asked for again after they could not be loaded", async () => {
    const { screens, load, shown, failed, keys } = setup();
    load.mockRejectedValueOnce(new Error("offline"));
    await keys.show(url);
    expect(failed).toHaveBeenCalledTimes(1);
    await keys.show(url);
    expect(shown.at(-1)).toBe(screens);
  });
});
