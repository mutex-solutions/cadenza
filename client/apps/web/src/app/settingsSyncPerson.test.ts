/** Settings sync belongs to the person who turned it on: it stops when somebody else signs in at the source. */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";

const CHOICE = "cadenza.settings-sync";
const OTHER = "https://other.example";
type Doc = Record<string, { v: unknown; t: number }>;

/** A server that keeps the newest value of each setting. */
function server(appearance: Doc = {}) {
  const docs: Record<string, Doc> = { appearance };
  const sent: Doc[] = [];
  const call = async (name: string, opts?: { params?: { category: string }; body?: unknown }) => {
    const doc = (docs[opts?.params?.category ?? ""] ??= {});
    if (name === "synced-settings") return { settings: structuredClone(doc) };
    if (name !== "synced-settings-merge") return { features: ["notes"] };
    const { settings } = opts?.body as { settings: Doc };
    sent.push(settings);
    for (const [k, s] of Object.entries(settings)) if (s.t > (doc[k]?.t ?? -1)) doc[k] = s;
    return { settings: structuredClone(doc) };
  };
  return { docs, sent, client: { call } as unknown as Client };
}

/** What every tab of this browser shares: the servers, and who is signed in to the other one. */
let world: ReturnType<typeof browser>;
const browser = (id: string) => ({ id, home: server(), other: server({ appearance: { v: "dark", t: 5 } }), signedIn: true });
let tabs: { stop(): void; setLook(look: { appearance: "auto" }): void }[] = [];

/** A page as it loads: with modules of its own, over the storage all tabs share. */
async function open() {
  vi.resetModules();
  const [sync, look, store, words] = await Promise.all([
    import("./settingsSync.ts"),
    import("../theme/look.ts"),
    import("./unsentStore.ts"),
    import("./unsentWords.ts"),
  ]);
  const { id, home, other } = world;
  const heard = new Set<() => void>();
  const list = [{ source: { id, url: OTHER } }];
  // The server first added at this address has moved away and kept its id, with a person of its own.
  if (id !== "other.example") list.unshift({ source: { id: "other.example", url: "https://moved.example" } });
  const scope = { client: other.client };
  const sources = {
    subscribe: (f: () => void) => (heard.add(f), () => void heard.delete(f)),
    getState: () => ({ sources: list }),
    scope: (of: string) => (of === id && world.signedIn ? scope : undefined),
  };
  const tell = () => heard.forEach((f) => f());
  const stop = sync.startSettingsSync(home.client, sources);
  const tab = {
    ...sync,
    ...look,
    stop,
    tell,
    signOut() {
      words.forgetWords(id);
      world.signedIn = false;
      tell();
    },
    signIn(person: string | undefined, at?: string) {
      store.enterSource(id, person, at);
      world.signedIn = true;
      tell();
    },
    hears: (key: string) =>
      window.dispatchEvent(new StorageEvent("storage", { key, newValue: localStorage.getItem(key), storageArea: localStorage })),
  };
  tabs.push(tab);
  return tab;
}
type Tab = Awaited<ReturnType<typeof open>>;
const reload = (tab: Tab) => {
  tab.stop();
  tabs = tabs.filter((t) => t !== tab);
  return open();
};
const later = () => vi.advanceTimersByTimeAsync(2000);
const stored = () => JSON.parse(localStorage.getItem(CHOICE)!) as { on: boolean; joined: boolean; owner?: string; pending?: unknown };
const choice = { on: true, joined: true, through: OTHER, categories: ["appearance" as const] };

/** The first person turned sync on through the other source, answered, and it is done. */
async function answered(id = "other.example") {
  world = browser(id);
  const tab = await open();
  if (id !== "other.example") (await import("./unsentStore.ts")).enterSource("other.example", "neighbour");
  tab.signIn("first");
  tab.setSyncChoice({ ...choice, joined: false });
  await tab.join(world.home.client, world.other.client, "theirs");
  expect(tab.currentLook().appearance).toBe("dark");
  expect(stored().pending).toBeUndefined();
  world.other.sent.length = 0;
  return tab;
}

/** The next person's own settings are at the source; nothing of the last one's may reach them, or the other way round. */
async function stranger(tab: Tab, person: string | undefined, at?: string) {
  // What is still the first person's own round is done.
  await later();
  world.other.sent.length = 0;
  tab.signOut();
  world.other.docs.appearance = { appearance: { v: "light", t: 7 } };
  const before = structuredClone([world.home.docs, world.other.docs]);
  tab.signIn(person, at);
  tab.setLook({ scheme: "nord" });
  await later();
  window.dispatchEvent(new Event("focus"));
  await later();
  return before;
}
function nothingMoved(tab: Tab, before: unknown) {
  expect(world.other.sent).toEqual([]);
  expect(world.home.sent).toEqual([]);
  expect([world.home.docs, world.other.docs]).toEqual(before);
  expect(tab.currentLook().appearance).toBe("dark");
}

/** A change made here reaches the source. */
async function goesOn(tab: Tab) {
  await later();
  world.other.sent.length = 0;
  vi.setSystemTime(Date.now() + 1000);
  tab.setLook({ appearance: "light" });
  await later();
  expect(world.other.docs.appearance?.appearance?.v).toBe("light");
  expect(stored()).toMatchObject({ on: true, joined: true });
}

beforeEach(() => {
  vi.useFakeTimers({ now: 10_000 });
  localStorage.setItem("cadenza.account", "me");
  localStorage.setItem("cadenza.signedIn", "1");
});
afterEach(() => {
  for (const t of tabs) t.stop();
  tabs[0]?.setLook({ appearance: "auto" });
  tabs = [];
  localStorage.clear();
  vi.useRealTimers();
});

describe.each(["other.example", "other.example.2"])("settings sync through a source with the id %s", (id) => {
  it.each([true, false])("stops when someone else signs in there (page loaded again: %s)", async (again) => {
    let tab = await answered(id);
    if (again) tab = await reload(tab);
    const before = await stranger(tab, "second");
    nothingMoved(tab, before);
    expect(stored()).toMatchObject({ on: false, joined: false });
    // Also when the page loads once more.
    tab = await reload(tab);
    await later();
    nothingMoved(tab, before);
  });

  it("is off for the first person too when they come back after someone else, and asks when they turn it on", async () => {
    const tab = await answered(id);
    await stranger(tab, "second");
    tab.signOut();
    world.other.docs.appearance = { appearance: { v: "dark", t: 5 } };
    const before = structuredClone([world.home.docs, world.other.docs]);
    tab.signIn("first");
    await later();
    nothingMoved(tab, before);
    expect(stored()).toMatchObject({ on: false, joined: false, through: OTHER, categories: ["appearance"] });
    expect(await tab.turnOn(world.home.client, world.other.client)).toBe(true);
    nothingMoved(tab, before);
    await tab.join(world.home.client, world.other.client, "theirs");
    await goesOn(tab);
  });

  it("goes on for the same person after a reload, and after signing in again", async () => {
    let tab = await reload(await answered(id));
    await goesOn(tab);
    tab.signOut();
    tab = await reload(tab);
    tab.signIn("first");
    tab.setLook({ appearance: "dark" });
    await goesOn(tab);
  });

  it("goes on with a choice of an older version, and is then the person's who is there", async () => {
    world = browser(id);
    localStorage.setItem(CHOICE, JSON.stringify(choice));
    let tab = await open();
    expect(stored().owner).toBeUndefined();
    tab.signIn("first");
    await goesOn(tab);
    tab.setLook({ appearance: "dark" });
    await later();
    tab = await reload(tab);
    world.other.sent.length = 0;
    nothingMoved(tab, await stranger(tab, "second"));
  });
});

it("takes nobody for the owner of an older choice while nobody is signed in", async () => {
  world = browser("other.example");
  world.signedIn = false;
  localStorage.setItem(CHOICE, JSON.stringify(choice));
  await open();
  await later();
  expect(stored()).toEqual(choice);
  expect(world.other.sent).toEqual([]);
});

it("goes on for someone the source gave no name when they turned it on in an older version", async () => {
  world = browser("other.example");
  localStorage.setItem(CHOICE, JSON.stringify(choice));
  await goesOn(await open());
});

it("waits, and says so, when the source doesn't say who signed in", async () => {
  const tab = await reload(await answered());
  const before = await stranger(tab, undefined);
  expect(await tab.addCategory(world.home.client, world.other.client, "notes")).toBe(false);
  await later();
  nothingMoved(tab, before);
  const { renderHook } = await import("@testing-library/react");
  expect(renderHook(() => tab.useSyncChoice()).result.current).toMatchObject({ unnamed: true, later: ["notes"] });
  tab.signOut();
  tab.signIn("first");
  await goesOn(tab);
});

it("stops in every tab, also in one that still knows the server that was there before", async () => {
  const one = await answered();
  one.signIn("first", "first-server-id0");
  await later();
  const two = await open();
  await later();
  world.other.sent.length = 0;
  const before = await stranger(two, "first", "another-server-0");
  one.tell();
  one.hears(CHOICE);
  await later();
  nothingMoved(two, before);
  expect(stored()).toMatchObject({ on: false, joined: false });
  // The question answered in one tab holds in the other.
  await two.join(world.home.client, world.other.client, "mine");
  const answer = localStorage.getItem(CHOICE);
  one.hears(CHOICE);
  await later();
  expect(localStorage.getItem(CHOICE)).toBe(answer);
  expect(stored().joined).toBe(true);
});

describe("the account at the source isn't the one of last time", () => {
  /** The next person is there, with no settings of their own yet. */
  async function empty(tab: Tab, person: string) {
    await stranger(tab, person);
    world.other.docs.appearance = {};
    world.other.sent.length = 0;
    return structuredClone([world.home.docs, world.other.docs]);
  }

  it.each([true, false])("asks before anything is sent, also when it has no settings yet (page loaded again: %s)", async (again) => {
    let tab = await answered();
    const before = await empty(tab, "second");
    if (again) tab = await reload(tab);
    expect(await tab.turnOn(world.home.client, world.other.client)).toBe("empty");
    await later();
    nothingMoved(tab, before);
    // Closed without an answer: asked again.
    tab.setSyncChoice({ ...choice, on: false, joined: false });
    expect(await tab.turnOn(world.home.client, world.other.client)).toBe("empty");
    nothingMoved(tab, before);
    await tab.join(world.home.client, world.other.client, "mine");
    expect(world.other.docs.appearance?.appearance?.v).toBe("dark");
    // Answered: this is the person of last time now.
    tab.setSyncChoice({ ...choice, on: false });
    expect(await tab.turnOn(world.home.client, world.other.client)).toBe(false);
  });

  it("asks when sync went through another source in between", async () => {
    const tab = await answered();
    const before = await empty(tab, "second");
    expect(await tab.turnOn(world.home.client, world.home.client, "")).toBe(false);
    expect(await tab.turnOn(world.home.client, world.other.client, OTHER)).toBe("empty");
    expect(world.other.sent).toEqual([]);
    expect(world.other.docs).toEqual(before[1]);
  });

  it("asks when sync was turned off by hand before the next person came", async () => {
    const tab = await answered();
    tab.setSyncChoice({ ...choice, on: false });
    const before = await empty(tab, "second");
    expect(await tab.turnOn(world.home.client, world.other.client)).toBe("empty");
    nothingMoved(tab, before);
    // Nothing went off by itself.
    expect(stored()).not.toHaveProperty("stoppedAt");
  });

  it("asks nothing of the same person whose settings there were deleted", async () => {
    const tab = await answered();
    tab.setSyncChoice({ ...choice, on: false, joined: false });
    world.other.docs.appearance = {};
    expect(await tab.turnOn(world.home.client, world.other.client)).toBe(false);
    expect(world.other.docs.appearance?.appearance?.v).toBe("dark");
  });
});

it("remembers where sync went off by itself until the switch is used again", async () => {
  const { renderHook } = await import("@testing-library/react");
  let tab = await answered();
  const stoppedAt = () => renderHook(() => tab.useSyncChoice()).result.current.stoppedAt;
  expect(stoppedAt()).toBeUndefined();
  await stranger(tab, "second");
  expect(stoppedAt()).toBe(OTHER);
  tab = await reload(tab);
  expect(stoppedAt()).toBe(OTHER);
  // Choosing another source is not using the switch.
  tab.syncThrough("");
  expect(stoppedAt()).toBe(OTHER);
  await tab.turnOn(world.home.client, world.home.client, "");
  expect(stoppedAt()).toBeUndefined();
  tab.setSyncChoice({ ...choice, through: "", on: false });
  expect(stoppedAt()).toBeUndefined();
});

it("another source can be chosen while nobody is signed in at the last one", async () => {
  const tab = await reload(await answered());
  tab.signOut();
  expect(await tab.turnOn(world.home.client, world.home.client, "")).toBe(false);
  expect(world.home.docs.appearance?.appearance?.v).toBe("dark");
  expect(stored()).toMatchObject({ on: true, joined: true, through: "" });
});
