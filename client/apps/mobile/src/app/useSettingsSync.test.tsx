import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, render, waitFor } from "@testing-library/react-native";
import { SYNC_OFF, type Source } from "@cadenza/app-state";
import { useSettingsSync, type SettingsSync } from "./useSettingsSync";
import type { Sources } from "./useSources";
import { STORE_KEYS } from "../lib/storeKeys";
import { notePrefs } from "../native/notePrefs";
import type { LookPrefs } from "../lib/palette";

const mockKept = new Map<string, string>();
jest.mock("../native/secureStore", () => ({
  secureStore: {
    getItemAsync: jest.fn(async (k: string) => mockKept.get(k) ?? null),
    setItemAsync: jest.fn(async (k: string, v: string) => void mockKept.set(k, v)),
    deleteItemAsync: jest.fn(async (k: string) => void mockKept.delete(k)),
  },
}));
// Each test is a phone that never synced.
beforeEach(() => mockKept.clear());

type Doc = Record<string, { v: unknown; t: number; by?: string }>;
const PREFS = {
  question: true,
  review: true,
  request: true,
  publish: true,
  private_titles: true,
  quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
};

/** A sync source in memory: newest value per key wins, as on the server. */
function fakeServer(held: Record<string, Doc> = {}, features: string[] = []) {
  const docs: Record<string, Doc> = { appearance: {}, notes: {}, notifications: {}, sources: {}, ...held };
  let prefs = { ...PREFS };
  const sent: Record<string, Doc[]> = {};
  const who: { account: string; server?: string } = { account: "ana" };
  const call = jest.fn(async (name: string, opts?: { params?: { category: string }; body?: unknown }) => {
    const cat = opts?.params?.category ?? "";
    if (name === "version") return { features };
    if (name === "me") return { owner_id: who.account, server_id: who.server };
    if (name === "synced-settings") return { settings: docs[cat] };
    if (name === "synced-settings-merge") {
      const inDoc = (opts?.body as { settings: Doc }).settings;
      (sent[cat] ??= []).push(inDoc);
      for (const [k, v] of Object.entries(inDoc)) if (!docs[cat]![k] || v.t > docs[cat]![k]!.t) docs[cat]![k] = v;
      return { settings: docs[cat] };
    }
    if (name === "version") return { server: "0.3.3" };
    if (name === "notification-settings") return prefs;
    if (name === "notification-settings-set") return (prefs = opts?.body as typeof prefs);
    return undefined;
  });
  const set = (change: Partial<typeof PREFS>) => void (prefs = { ...prefs, ...change });
  return { call, docs, sent, who, set, prefs: () => prefs };
}

const home: Source = { id: "home:7380", name: "Home", url: "http://home:7380", addedAt: 0 };
const acme: Source = { id: "acme.example", name: "Acme", url: "https://acme.example", addedAt: 0 };
const look: LookPrefs = { style: "studio", scheme: "ink", font: "geist", textSize: "m" } as unknown as LookPrefs;

function setup(server: ReturnType<typeof fakeServer>, list: Source[], appearance: "light" | "auto" = "light") {
  const ref: { current: SettingsSync | null } = { current: null };
  const sources = {
    list,
    conns: Object.fromEntries(list.map((s) => [s.id, { source: s, signedIn: s.id === home.id, client: { call: server.call } }])),
    addSignedOut: jest.fn(async () => undefined),
    removedElsewhere: jest.fn(async () => undefined),
    rename: jest.fn(async () => undefined),
  } as unknown as Sources;
  const setAppearance = jest.fn();
  const setLook = jest.fn();
  function Probe(p: { list: Source[]; dark?: boolean }) {
    ref.current = useSettingsSync({
      appearance: p.dark ? "dark" : appearance,
      setAppearance,
      look,
      setLook,
      sources: { ...sources, list: p.list, listNow: () => p.list },
      ready: true,
    });
    return null;
  }
  return { ref, sources, setAppearance, setLook, Probe };
}

describe("useSettingsSync", () => {
  it("turns back off if the source is away when starting", async () => {
    const server = fakeServer();
    const { ref, Probe } = setup(server, [home]);
    await render(<Probe list={[home]} />);
    server.call.mockRejectedValueOnce(new Error("away"));
    await act(async () => {
      await expect(ref.current!.turnOn(home.url, ["appearance"])).rejects.toThrow("away");
    });
    expect(ref.current!.choice.on).toBe(false);
  });

  it("goes on through a source whose server moved, wherever it moves", async () => {
    const server = fakeServer();
    const { ref, sources, Probe } = setup(server, [home]);
    const view = await render(<Probe list={[home]} />);
    await act(async () => void (await ref.current!.turnOn(home.url, ["appearance"])));
    for (const url of ["https://home:7443", "https://notes.example.com"]) {
      const moved = { ...home, url };
      Object.assign(sources.conns[home.id]!, { source: moved });
      await view.rerender(<Probe list={[moved]} />);
      expect(ref.current!.choice).toMatchObject({ on: true, joined: true, through: url });
    }
    await view.unmount();
    // The phone closed between the move and this: the choice still names the address the source was added at.
    const kept = JSON.stringify({ on: true, joined: true, through: home.url, categories: ["appearance"] });
    mockKept.set(STORE_KEYS.settingsSync, kept);
    const again = await render(<Probe list={[{ ...home, url: "https://home:7443" }]} />);
    await waitFor(() => expect(ref.current!.choice.through).toBe("https://home:7443"));
    await again.unmount();
  });

  it("joins at once when the source holds no settings yet, then syncs each source as its own entry", async () => {
    const server = fakeServer({ sources: { "acme.example": { v: { url: acme.url, name: "Acme" }, t: 5, by: "laptop" } } });
    const { ref, sources, Probe } = setup(server, [home]);
    const view = await render(<Probe list={[home]} />);
    let asked: boolean | "empty" = true;
    await act(async () => {
      asked = await ref.current!.turnOn(home.url, ["appearance", "notifications", "sources"]);
    });
    expect(asked).toBe(false);
    expect(ref.current!.choice).toMatchObject({ on: true, joined: true, through: home.url });
    await act(() => ref.current!.syncNow());
    expect(server.sent.sources?.[0]).toMatchObject({ "home:7380": { v: { url: home.url, name: "Home" } } });
    expect(JSON.stringify(server.sent.sources)).not.toMatch(/token/);
    expect(sources.addSignedOut).toHaveBeenCalledWith(acme.url, "Acme");
    expect(Object.keys(server.docs.notifications!).sort()).toEqual(["private_titles", "publish", "question", "quiet", "request", "review"]);
    await view.unmount();
  });

  it("asks the first time when the source's settings differ, and uses the other devices' when chosen", async () => {
    const server = fakeServer({ appearance: { appearance: { v: "dark", t: 5, by: "laptop" } } });
    const { ref, setAppearance, Probe } = setup(server, [home]);
    const view = await render(<Probe list={[home]} />);
    let asked: boolean | "empty" = false;
    await act(async () => {
      asked = await ref.current!.turnOn(home.url, ["appearance"]);
    });
    expect(asked).toBe(true);
    expect(ref.current!.choice.joined).toBe(false);
    await act(() => ref.current!.syncNow());
    expect(server.sent.appearance).toBeUndefined();
    await act(() => ref.current!.join("theirs"));
    await act(() => ref.current!.syncNow());
    expect(setAppearance).toHaveBeenCalledWith("dark");
    await view.unmount();
  });

  it.each([
    ["light", "auto"],
    ["auto", "light"],
  ] as const)("uses synced appearance once on a zero tie (phone %s, source %s)", async (local, remote) => {
    const server = fakeServer({ appearance: { appearance: { v: remote, t: 0 }, font: { v: "plex", t: 0 } } });
    const { ref, setAppearance, setLook, Probe } = setup(server, [home], local);
    await render(<Probe list={[home]} />);
    await act(async () => {
      expect(await ref.current!.turnOn(home.url, ["appearance"])).toBe(true);
      await ref.current!.join("theirs");
    });
    await act(() => ref.current!.syncNow());
    expect(server.sent.appearance![0]!.appearance).toMatchObject({ v: local, t: 0 });
    expect(setAppearance.mock.calls).toEqual([[remote]]);
    expect(setLook.mock.calls).toEqual([[{ font: "plex" }]]);

    // The probe still supplies the same local values. A routine tie must not apply them again.
    await act(() => ref.current!.syncNow());
    expect(setAppearance).toHaveBeenCalledTimes(1);
    expect(setLook).toHaveBeenCalledTimes(1);
  });

  async function firstMerge(notifications = false) {
    const server = fakeServer({ appearance: { appearance: { v: "auto", t: 0 }, font: { v: "plex", t: 0 } } });
    const phone = setup(server, [home]);
    const { Probe, ref } = phone;
    const view = await render(<Probe list={[home]} />);
    await act(async () => {
      expect(await ref.current!.turnOn(home.url, notifications ? ["appearance", "notifications"] : ["appearance"])).toBe(true);
      await ref.current!.join("theirs");
    });
    const answer = server.call.getMockImplementation()!;
    server.call.mockImplementationOnce(answer); // me
    return { ...phone, view, server, answer };
  }

  it("keeps the first choice after an offline merge until reconnect succeeds", async () => {
    const { server, ref, setAppearance } = await firstMerge();
    server.call.mockRejectedValueOnce(new Error("offline"));
    await act(async () => {
      await expect(ref.current!.syncNow()).rejects.toThrow("offline");
    });
    expect(ref.current!.last).toBe(0);
    await act(() => ref.current!.syncNow());
    await act(() => ref.current!.syncNow());
    expect(setAppearance.mock.calls).toEqual([["auto"]]);
  });

  it.each(["disable", "source", "category"])("drops the pending appearance preference on %s", async (event) => {
    const { ref } = await firstMerge(true);
    const { choice, setChoice } = ref.current!;
    await act(() =>
      setChoice({
        ...choice,
        on: event !== "disable",
        through: event === "source" ? acme.url : home.url,
        categories: event === "category" ? ["notifications"] : choice.categories,
      }),
    );
    expect(JSON.parse(mockKept.get(STORE_KEYS.settingsSyncStamps)!).joins?.appearance).toBeUndefined();
  });

  it("does not repeat a successful appearance merge when notifications fail", async () => {
    const { server, answer, ref, setAppearance } = await firstMerge(true);
    server.call.mockImplementationOnce(answer).mockRejectedValueOnce(new Error("offline"));
    await act(async () => {
      await expect(ref.current!.syncNow()).rejects.toThrow("offline");
    });
    await act(() => ref.current!.syncNow());
    expect(setAppearance.mock.calls).toEqual([["auto"]]);
  });

  it.each(["edit", "disable", "source", "category", "unmount", "success"])("a slow first appearance reply after %s", async (event) => {
    const { server, answer, ref, Probe, view, setAppearance, setLook } = await firstMerge(true);
    let release!: () => void;
    const gate = new Promise<void>((resolve) => (release = resolve));
    server.call.mockImplementationOnce(async (...args) => {
      const out = await answer(...args);
      await gate;
      return out;
    });
    let round!: Promise<void>;
    await act(async () => void (round = ref.current!.syncNow()));
    expect(server.sent.appearance![0]!.appearance).toMatchObject({ v: "light", t: 0 });
    const { choice, setChoice } = ref.current!;
    if (event === "edit") await view.rerender(<Probe list={[home]} dark />);
    if (event === "disable") await act(() => setChoice({ ...choice, on: false }));
    if (event === "source") await act(() => setChoice({ ...choice, through: acme.url }));
    if (event === "category") await act(() => setChoice({ ...choice, categories: ["notifications"] }));
    if (event === "unmount") await view.unmount();
    await act(async () => {
      release();
      await round;
    });
    expect(setAppearance.mock.calls).toEqual(event === "success" ? [["auto"]] : []);
    if (event === "edit" || event === "success") {
      expect(setLook.mock.calls).toEqual([[{ font: "plex" }]]);
      await act(() => ref.current!.syncNow());
      if (event === "edit") expect(server.docs.appearance!.appearance?.v).toBe("dark");
    } else {
      expect(setLook).not.toHaveBeenCalled();
      expect(server.sent.notifications).toBeUndefined();
      expect(ref.current!.last).toBe(0);
    }
  });

  it("uses only the parts of a synced look this app knows", async () => {
    const by = "laptop";
    const server = fakeServer({
      appearance: {
        style: { v: "aurora", t: 5, by },
        scheme: { v: "constructor", t: 5, by },
        font: { v: "plex", t: 5, by },
        textSize: { v: 7, t: 5, by },
      },
    });
    const { ref, setLook, Probe } = setup(server, [home]);
    await render(<Probe list={[home]} />);
    await act(async () => {
      await ref.current!.turnOn(home.url, ["appearance"]);
      await ref.current!.join("theirs");
    });
    await act(() => ref.current!.syncNow());
    expect(setLook.mock.calls).toEqual([[{ font: "plex" }]]);
  });

  it("asks the first time even when the source's settings match this phone's, and not again after the answer", async () => {
    const server = fakeServer({ appearance: { appearance: { v: "light", t: 5, by: "browser" } } });
    const { ref, Probe } = setup(server, [home]);
    const view = await render(<Probe list={[home]} />);
    let asked: boolean | "empty" = false;
    await act(async () => {
      asked = await ref.current!.turnOn(home.url, ["appearance"]);
    });
    expect(asked).toBe(true);
    await act(() => ref.current!.join("theirs"));
    await act(async () => {
      asked = await ref.current!.turnOn(home.url, ["appearance"]);
    });
    expect(asked).toBe(false);
    expect(ref.current!.choice.joined).toBe(true);
    await view.unmount();
  });

  it("does not carry a pending appearance choice into another account", async () => {
    const server = fakeServer({ appearance: { appearance: { v: "auto", t: 0 } } });
    const { ref, setAppearance, Probe } = setup(server, [home]);
    await render(<Probe list={[home]} />);
    await act(async () => {
      await ref.current!.turnOn(home.url, ["appearance"]);
      await ref.current!.join("theirs");
    });
    server.who.account = "ben";
    await act(() => ref.current!.syncNow());
    expect(server.sent.appearance).toBeUndefined();
    expect(setAppearance).not.toHaveBeenCalled();
    expect(ref.current!.choice).toEqual(SYNC_OFF);
  });

  it("turns off, sending nothing, when someone else signs in to the source", async () => {
    const server = fakeServer();
    const { ref, Probe } = setup(server, [home, acme]);
    const view = await render(<Probe list={[home, acme]} />);
    await act(async () => void (await ref.current!.turnOn(home.url, ["appearance", "sources"])));
    await act(() => ref.current!.syncNow());
    expect(JSON.stringify(server.sent.sources)).toContain(acme.url);
    server.who.account = "ben";
    server.sent.sources = [];
    await act(() => ref.current!.syncNow());
    expect(server.sent.sources).toEqual([]);
    expect(ref.current!.choice).toEqual(SYNC_OFF);
    await view.unmount();
  });

  describe("the account at the source isn't the one of last time", () => {
    async function next(restart: boolean) {
      const server = fakeServer();
      const made = setup(server, [home]);
      const view = await render(<made.Probe list={[home]} />);
      await act(async () => void (await made.ref.current!.turnOn(home.url, ["appearance"])));
      await act(() => made.ref.current!.syncNow());
      expect(made.ref.current!.stoppedAt).toBeUndefined();
      server.who.account = "ben";
      server.docs.appearance = {};
      server.sent.appearance = [];
      await act(() => made.ref.current!.syncNow());
      if (restart) {
        await view.unmount();
        await render(<made.Probe list={[home]} />);
      }
      return { ...made, server };
    }

    it.each([true, false])("asks before anything is sent, also when it has no settings yet (app started again: %s)", async (restart) => {
      const { ref, server } = await next(restart);
      expect(ref.current!.stoppedAt).toBe(home.id);
      const turnOn = async () => {
        let asked: unknown;
        await act(async () => void (asked = await ref.current!.turnOn(home.url, ["appearance"])));
        return asked;
      };
      expect(await turnOn()).toBe("empty");
      await act(() => ref.current!.syncNow());
      expect(server.sent.appearance).toEqual([]);
      expect(ref.current!.choice.on).toBe(false);
      await act(() => ref.current!.join("mine"));
      expect(ref.current!.stoppedAt).toBeUndefined();
      await act(() => ref.current!.syncNow());
      expect(server.docs.appearance).toHaveProperty("style");
      // Ben is the person of last time now, also when his copy is deleted.
      await act(() => ref.current!.setChoice({ ...ref.current!.choice, on: false, joined: false }));
      server.docs.appearance = {};
      expect(await turnOn()).toBe(false);
    });

    it("asks when sync was turned off by hand before", async () => {
      const server = fakeServer();
      const { ref, Probe } = setup(server, [home]);
      await render(<Probe list={[home]} />);
      await act(async () => void (await ref.current!.turnOn(home.url, ["appearance"])));
      await act(() => ref.current!.setChoice({ ...ref.current!.choice, on: false }));
      server.who.account = "ben";
      let asked: unknown;
      await act(async () => void (asked = await ref.current!.turnOn(home.url, ["appearance"])));
      expect(asked).toBe("empty");
      expect(ref.current!.proposal).toMatchObject({ through: home.url, empty: true });
      expect(server.sent.appearance).toBeUndefined();
      expect(ref.current!.stoppedAt).toBeUndefined();
    });

    it("asks the next person of a source that an older version of the app synced through, after another source was used", async () => {
      const server = fakeServer();
      const { ref, sources, Probe } = setup(server, [home, acme]);
      Object.assign(sources.conns[acme.id]!, { signedIn: true });
      mockKept.set(STORE_KEYS.settingsSync, JSON.stringify({ on: false, joined: true, through: home.url, categories: ["appearance"] }));
      mockKept.set(STORE_KEYS.settingsSyncStamps, JSON.stringify({ account: "ana" }));
      await render(<Probe list={[home, acme]} />);
      const turnOn = async (through: string) => {
        let asked: unknown;
        await act(async () => void (asked = await ref.current!.turnOn(through, ["appearance"])));
        return asked;
      };
      server.who.account = "ana at acme";
      expect(await turnOn(acme.url)).toBe(false);
      server.who.account = "ben";
      expect(await turnOn(home.url)).toBe("empty");
    });

    it("doesn't ask the same person, also when the server didn't say its id last time or doesn't now", async () => {
      const server = fakeServer();
      const { ref, Probe } = setup(server, [home]);
      await render(<Probe list={[home]} />);
      for (const id of [undefined, "srv_1", undefined]) {
        server.who.server = id;
        let asked: unknown;
        await act(async () => void (asked = await ref.current!.turnOn(home.url, ["appearance"])));
        expect(asked).toBe(false);
        await act(() => ref.current!.setChoice({ ...ref.current!.choice, on: false }));
        expect(ref.current!.stoppedAt).toBeUndefined();
      }
    });
  });

  /** Every home server calls its owner the same; its own id tells it from the next one. */
  describe("on a home server", () => {
    const stampsKept = () => JSON.parse(mockKept.get(STORE_KEYS.settingsSyncStamps)!) as { server?: string };
    async function synced(first: string | undefined, older = false) {
      const server = fakeServer();
      Object.assign(server.who, { account: "o_owner", server: first });
      const made = setup(server, [home]);
      const view = await render(<made.Probe list={[home]} />);
      await act(async () => void (await made.ref.current!.turnOn(home.url, ["appearance"])));
      await act(() => made.ref.current!.syncNow());
      await view.unmount();
      // As the version before kept it.
      if (older) mockKept.set(STORE_KEYS.settingsSyncStamps, JSON.stringify({ ...stampsKept(), server: undefined }));
      server.sent.appearance = [];
      await render(<made.Probe list={[home]} />);
      return { ...made, server };
    }

    it("turns off, sending nothing, when another server is there with the same owner name", async () => {
      const { ref, server, setAppearance } = await synced("one");
      server.who.server = "two";
      const before = structuredClone(server.docs);
      await act(() => ref.current!.syncNow());
      expect(server.sent.appearance).toEqual([]);
      expect(server.docs).toEqual(before);
      expect(setAppearance).not.toHaveBeenCalled();
      expect(ref.current!.choice).toEqual(SYNC_OFF);
    });

    it("goes on after a restart on the same server", async () => {
      const { ref, server } = await synced("one");
      await act(() => ref.current!.syncNow());
      expect(server.sent.appearance).toHaveLength(1);
      expect(ref.current!.choice.on).toBe(true);
    });

    it("takes the server that is there for a choice of an older version, once, also when the round fails", async () => {
      const { ref, server } = await synced("one", true);
      const answer = server.call.getMockImplementation()!;
      server.call.mockImplementation(async (name, opts) => {
        if (name === "synced-settings-merge") throw new Error("away");
        return answer(name, opts);
      });
      await act(async () => expect(ref.current!.syncNow()).rejects.toThrow("away"));
      server.call.mockImplementation(answer);
      expect(ref.current!.choice.on).toBe(true);
      expect(stampsKept().server).toBe("one");
      server.who.server = "two";
      await act(() => ref.current!.syncNow());
      expect(server.sent.appearance).toEqual([]);
      expect(ref.current!.choice).toEqual(SYNC_OFF);
    });

    it.each([undefined, "one"])("goes on when the server is too old to say its id (known before: %s)", async (first) => {
      const { ref, server } = await synced(first);
      server.who.server = undefined;
      await act(() => ref.current!.syncNow());
      expect(server.sent.appearance).toHaveLength(1);
      expect(ref.current!.choice.on).toBe(true);
    });
  });

  it.each([0, 5])("can keep this phone's settings instead (source stamp %i)", async (t) => {
    const server = fakeServer({ appearance: { appearance: { v: "dark", t, by: "laptop" } } });
    const { ref, setAppearance, Probe } = setup(server, [home]);
    const view = await render(<Probe list={[home]} />);
    await act(async () => void (await ref.current!.turnOn(home.url, ["appearance"])));
    await act(() => ref.current!.join("mine"));
    await act(() => ref.current!.syncNow());
    expect(setAppearance).not.toHaveBeenCalled();
    expect(server.docs.appearance!.appearance?.v).toBe("light");
    await view.unmount();
  });

  it("sends a removed source as a removal, and removes one another device removed", async () => {
    // One instant for the whole test: a removal made in the same millisecond as joining still wins.
    const clock = jest.spyOn(Date, "now").mockReturnValue(Date.now());
    const server = fakeServer();
    const { ref, sources, Probe } = setup(server, [home, acme]);
    const view = await render(<Probe list={[home, acme]} />);
    await act(async () => void (await ref.current!.turnOn(home.url, ["sources"])));
    await act(() => ref.current!.syncNow());
    await view.rerender(<Probe list={[home]} />);
    await act(() => ref.current!.syncNow());
    expect(server.docs.sources!["acme.example"]?.v).toEqual({ removed: true });
    expect(server.docs.sources!["acme.example"]!.t).toBeGreaterThan(server.docs.sources!["home:7380"]!.t);

    server.docs.sources!["home:7380"] = { v: { removed: true }, t: Date.now() + 1000, by: "laptop" };
    await act(() => ref.current!.syncNow());
    expect(sources.removedElsewhere).toHaveBeenCalledWith(home);
    await view.unmount();
    clock.mockRestore();
  });

  it("sends a look chosen while a sync was on its way with the next one", async () => {
    const server = fakeServer();
    let appearance: "light" | "dark" = "light";
    const { ref, sources } = setup(server, [home]);
    function Probe() {
      const on = { ...sources, list: [home], listNow: () => [home] };
      ref.current = useSettingsSync({ appearance, setAppearance: jest.fn(), look, setLook: jest.fn(), sources: on, ready: true });
      return null;
    }
    const view = await render(<Probe />);
    await act(async () => void (await ref.current!.turnOn(home.url, ["appearance"])));
    await act(() => ref.current!.join("mine"));
    const answer = server.call.getMockImplementation()!;
    let give = () => {};
    server.call.mockImplementationOnce(answer).mockImplementationOnce(async (...args) => {
      const out = await answer(...args);
      await new Promise<void>((r) => (give = r));
      return out;
    });
    let round = Promise.resolve();
    await act(async () => void (round = ref.current!.syncNow()));
    appearance = "dark";
    await view.rerender(<Probe />);
    await act(async () => {
      give();
      await round;
    });
    await act(() => ref.current!.syncNow());
    expect(server.docs.appearance!.appearance?.v).toBe("dark");
    await view.unmount();
  });

  it("never sends Everything it only finds on the server over No names", async () => {
    const server = fakeServer();
    const { ref, Probe } = setup(server, [home]);
    const view = await render(<Probe list={[home]} />);
    await act(async () => void (await ref.current!.turnOn(home.url, ["notifications"])));
    await act(() => ref.current!.syncNow());
    const t = Date.now() - 1000;
    server.docs.notifications!.private_titles = { v: true, t, by: "laptop" };
    // Another app of this server, which doesn't sync, shows more.
    server.set({ private_titles: false });
    await act(() => ref.current!.syncNow());
    expect(server.docs.notifications!.private_titles).toEqual({ v: true, t, by: "laptop" });
    expect(server.prefs().private_titles).toBe(true);
    await view.unmount();
  });

  it("keeps No names it only finds on the server when an older Everything reaches the source afterwards", async () => {
    const server = fakeServer();
    server.set({ private_titles: false });
    const { ref, Probe } = setup(server, [home]);
    const view = await render(<Probe list={[home]} />);
    await act(async () => void (await ref.current!.turnOn(home.url, ["notifications"])));
    await act(() => ref.current!.syncNow());
    const older = Date.now() - 1000;
    // Another app of this server, which doesn't sync, shows less.
    server.set({ private_titles: true });
    await act(() => ref.current!.syncNow());
    // Chosen on another device before that, and only now it gets through. The source keeps the newer one.
    const kept = server.docs.notifications!;
    if (kept.private_titles!.t < older) kept.private_titles = { v: false, t: older, by: "laptop" };
    await act(() => ref.current!.syncNow());
    expect(server.prefs().private_titles).toBe(true);
    expect(kept.private_titles!.v).toBe(true);
    await view.unmount();
  });

  it("applies a notification choice changed on another device to the source it syncs through", async () => {
    const server = fakeServer();
    const { ref, Probe } = setup(server, [home]);
    const view = await render(<Probe list={[home]} />);
    await act(async () => void (await ref.current!.turnOn(home.url, ["notifications"])));
    await act(() => ref.current!.syncNow());
    server.docs.notifications!.publish = { v: false, t: Date.now() + 1000, by: "laptop" };
    await act(() => ref.current!.syncNow());
    expect(server.prefs().publish).toBe(false);
    await view.unmount();
  });

  it("takes how new notes start from another device, and gives a newer choice made here", async () => {
    const server = fakeServer({ notes: { notes_start: { v: "owner", t: 5, by: "browser" } } }, ["notes"]);
    const { ref, Probe } = setup(server, [home]);
    await render(<Probe list={[home]} />);
    await act(async () => {
      await ref.current!.turnOn(home.url, ["notes"]);
      await ref.current!.join("theirs");
    });
    await act(async () => ref.current!.syncNow());
    expect(await notePrefs.start()).toBe("owner");
    await notePrefs.setStart("level");
    await act(async () => ref.current!.syncNow());
    expect(server.docs.notes!.notes_start).toMatchObject({ v: "level", by: "phone" });
  });

  it("never sends the new default as a choice: a phone that saw the old one keeps quiet", async () => {
    // What 0.3.15 kept on a phone whose person never chose.
    mockKept.set(
      "cadenza.settings-sync",
      JSON.stringify({ ...SYNC_OFF, on: true, joined: true, through: home.url, categories: ["notes"] }),
    );
    mockKept.set(
      "cadenza.settings-sync.stamps",
      JSON.stringify({ account: "ana", notes: { notes_start: 0 }, notesSeen: { notes_start: "level", everything_seen: false } }),
    );
    const server = fakeServer({}, ["notes"]);
    const { ref, Probe } = setup(server, [home]);
    await render(<Probe list={[home]} />);
    await act(async () => ref.current!.syncNow());
    expect(server.docs.notes!.notes_start?.t ?? 0).toBe(0);
    expect(await notePrefs.start()).toBe("owner");
  });

  it("keeps a choice of the old default that came by sync and was never written down here", async () => {
    mockKept.set("cadenza.settings-sync.stamps", JSON.stringify({ notes: { notes_start: 5 } }));
    expect(await notePrefs.start()).toBe("level");
    mockKept.set("cadenza.settings-sync.stamps", JSON.stringify({ notes: { notes_start: 0 } }));
    expect(await notePrefs.start()).toBe("owner");
  });

  it("a person back after signing out gets their choice again, and the phone's default is not sent as theirs", async () => {
    const server = fakeServer(
      { notes: { notes_start: { v: "level", t: 5, by: "browser" }, everything_seen: { v: true, t: 5, by: "browser" } } },
      ["notes"],
    );
    const { ref, Probe } = setup(server, [home]);
    await render(<Probe list={[home]} />);
    await act(async () => {
      await ref.current!.turnOn(home.url, ["notes"]);
      await ref.current!.join("theirs");
    });
    await act(async () => ref.current!.syncNow());
    await notePrefs.forget();
    // What sync kept says "level" was chosen; it is not the next person's choice.
    expect(await notePrefs.start()).toBe("owner");
    await act(async () => ref.current!.syncNow());
    expect(server.docs.notes).toMatchObject({ notes_start: { v: "level", t: 5 }, everything_seen: { v: true, t: 5 } });
    expect(await notePrefs.start()).toBe("level");
    expect(await notePrefs.flag("notesNoticeSeen")).toBe(true);
  });

  it("sends nothing about notes to a source older than notes, which would refuse it", async () => {
    const server = fakeServer();
    const { ref, Probe } = setup(server, [home]);
    await render(<Probe list={[home]} />);
    await act(async () => {
      await ref.current!.turnOn(home.url, ["appearance", "notes"]);
    });
    await act(async () => ref.current!.syncNow());
    expect(server.sent.appearance).toBeDefined();
    expect(server.call.mock.calls.filter(([, o]) => o?.params?.category === "notes")).toEqual([]);
  });
});
