// What holds for every category of the phone's settings sync: the first answer, and changes while the source answers.
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { AppState } from "react-native";
import { act, render } from "@testing-library/react-native";
import { changeNotificationSettings, choosing, SYNC_OFF, type Source } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import type { SourceConn } from "./connections";
import { syncNotes } from "./syncNotes";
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
beforeEach(() => mockKept.clear());

type Category = "appearance" | "notifications" | "notes";
type Doc = Record<string, { v: unknown; t: number }>;
type Look = "light" | "dark" | "auto";

const home: Source = { id: "home:7380", name: "Home", url: "http://home:7380", addedAt: 0 };
const look = { style: "studio", scheme: "ink", font: "geist", textSize: "m" } as unknown as LookPrefs;

/** A phone whose person chose `appearance`, and the server it syncs through, which keeps the newest value of each key. */
async function phone(category: Category, doc: Doc, features = ["notes", "one-setting"]) {
  const kept: Record<string, Doc> = { appearance: {}, notifications: {}, notes: {}, [category]: doc };
  const at = {
    kept,
    account: "ana",
    prefs: {
      question: true,
      review: true,
      request: true,
      publish: true,
      shows: "who",
      shows_rev: 1,
      private_titles: true,
      quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
    } as NotificationSettings,
    write: undefined as (() => Promise<void>) | undefined,
    owed: false,
    merged: [] as string[],
    /** Waited for once before a merge is answered. */
    hold: undefined as (() => Promise<void>) | undefined,
    appearance: "auto" as Look,
  };
  const call = async (name: string, opts?: { params?: { category: string }; body?: unknown }) => {
    const cat = opts?.params?.category ?? "";
    if (name === "version") return { features };
    if (name === "me") return { owner_id: at.account };
    if (name === "synced-settings") return { settings: kept[cat] };
    if (name === "notification-settings") return at.prefs;
    if (name === "notification-settings-change") {
      const write = at.write;
      at.write = undefined;
      await write?.();
      const change = opts?.body as Partial<NotificationSettings>;
      at.prefs = { ...at.prefs, ...change };
      if (change.shows)
        Object.assign(at.prefs, { private_titles: change.shows !== "everything", shows_rev: (at.prefs.shows_rev ?? 0) + 1 });
      return at.prefs;
    }
    at.merged.push(cat);
    for (const [k, s] of Object.entries((opts?.body as { settings: Doc }).settings)) if (s.t > (kept[cat]![k]?.t ?? -1)) kept[cat]![k] = s;
    const answer = structuredClone(kept[cat]!);
    const { hold } = at;
    at.hold = undefined;
    await hold?.();
    return { settings: answer };
  };
  const client = { call } as unknown as Client;
  const sync: { current: SettingsSync | null } = { current: null };
  const conns = { [home.id]: { source: home, signedIn: true, client } };
  const sources = { list: [home], conns, listNow: () => [home] } as unknown as Sources;
  function Probe() {
    sync.current = useSettingsSync({
      appearance: at.appearance,
      setAppearance: (a) => void (at.appearance = a as Look),
      look,
      setLook: jest.fn(),
      sources,
      owed: async () => at.owed,
      ready: true,
    });
    return null;
  }
  const view = await render(<Probe />);
  const signOut = () => void (conns[home.id]!.signedIn = false);
  return { at, client, sync, view, signOut, again: () => view.rerender(<Probe />) };
}
type Phone = Awaited<ReturnType<typeof phone>>;

interface Case {
  category: Category;
  key: string;
  /** What is chosen here first, what the source has, and what is chosen while it answers. */
  mine: string;
  theirs: string;
  newer: string;
  choose(p: Phone, v: string): Promise<unknown>;
  now(p: Phone): unknown;
}
const CASES: Case[] = [
  {
    category: "appearance",
    key: "appearance",
    mine: "light",
    theirs: "auto",
    newer: "dark",
    choose: async (p, v) => {
      p.at.appearance = v as Look;
      await p.again();
    },
    now: (p) => p.at.appearance,
  },
  {
    category: "notifications",
    key: "shows",
    mine: "everything",
    theirs: "nothing",
    newer: "who",
    choose: (p, v) => changeNotificationSettings(p.client, (s) => ({ ...s, shows: v as "who" })),
    now: (p) => p.at.prefs.shows,
  },
  {
    category: "notes",
    key: "notes_start",
    mine: "owner",
    theirs: "level",
    newer: "owner",
    choose: (_, v) => notePrefs.setStart(v as "owner"),
    now: () => notePrefs.start(),
  },
];

/** The person chose here, the source has another choice, at time zero unless told otherwise, and "Use synced settings" is pressed. */
async function first(c: Case, t = 0) {
  const p = await phone(c.category, { [c.key]: { v: c.theirs, t } });
  await act(async () => void (await c.choose(p, c.mine)));
  await act(async () => {
    expect(await p.sync.current!.turnOn(home.url, [c.category])).toBe(true);
    await p.sync.current!.join("theirs");
  });
  return p;
}

/** The first round, up to where the source has the settings and its answer is on the way. */
async function held(p: Phone) {
  let answer!: (e?: Error) => void;
  const reply = new Promise<void>((resolve, reject) => (answer = (e) => (e ? reject(e) : resolve())));
  p.at.hold = () => reply;
  let round!: Promise<void>;
  await act(async () => void (round = p.sync.current!.syncNow()));
  round.catch(() => undefined);
  expect(p.at.merged).toHaveLength(1);
  return async (e?: Error, open = true) => {
    await act(async () => {
      answer(e);
      await round.catch(() => undefined);
    });
    if (open) await p.again();
  };
}
const syncNow = (p: Phone) => act(() => p.sync.current!.syncNow());

describe.each(CASES)("the phone's settings sync of $category", (c) => {
  it("uses the synced choice when it is at time zero, and only once", async () => {
    const p = await first(c);
    await syncNow(p);
    await p.again();
    expect(await c.now(p)).toBe(c.theirs);
    await act(async () => void (await c.choose(p, c.newer)));
    await syncNow(p);
    expect(await c.now(p)).toBe(c.newer);
    expect(p.at.kept[c.category]![c.key]?.v).toBe(c.newer);
  });

  it.each(["off", "account", "signed out", "unmount"])("changes nothing when the answer comes after: %s", async (event) => {
    const p = await first(c, 5);
    const answer = await held(p);
    const { choice, setChoice } = p.sync.current!;
    if (event === "off") await act(() => setChoice({ ...choice, on: false }));
    if (event === "account") await act(() => setChoice(SYNC_OFF));
    if (event === "signed out") p.signOut();
    if (event === "unmount") await p.view.unmount();
    const before = await c.now(p);
    await answer(undefined, event !== "unmount");
    expect(await c.now(p)).toBe(before);
    expect(before).toBe(c.mine);
  });

  it("keeps the first answer while offline, until a sync succeeds", async () => {
    const p = await first(c);
    await (
      await held(p)
    )(new Error("offline"));
    expect(await c.now(p)).toBe(c.mine);
    await syncNow(p);
    await p.again();
    expect(await c.now(p)).toBe(c.theirs);
  });
});

// Notes have two values and no page tells of a change: they have a test of their own below.
describe.each(CASES.filter((c) => c.category !== "notes"))("the phone's settings sync of $category", (c) => {
  it.each([1, 2])("keeps the newest of %i choices made while the source answers", async (changes) => {
    const p = await first(c, 5);
    const answer = await held(p);
    if (changes === 2) await act(async () => void (await c.choose(p, c.mine)));
    await act(async () => void (await c.choose(p, c.newer)));
    await answer();
    expect(await c.now(p)).toBe(c.newer);
    await syncNow(p);
    expect(await c.now(p)).toBe(c.newer);
    expect(p.at.kept[c.category]![c.key]?.v).toBe(c.newer);
  });
});

it("keeps how notes start as chosen while the source answers", async () => {
  // The source has the notice as seen, and here somebody chooses that agents see titles meanwhile.
  const p = await phone("notes", { notes_start: { v: "owner", t: 5 }, everything_seen: { v: true, t: 5 } });
  await act(async () => {
    await p.sync.current!.turnOn(home.url, ["notes"]);
    await p.sync.current!.join("theirs");
  });
  const answer = await held(p);
  await notePrefs.setStart("level");
  await answer();
  expect(await notePrefs.start()).toBe("level");
  expect(await notePrefs.flag("notesNoticeSeen")).toBe(true);
  await syncNow(p);
  expect(p.at.kept.notes!.notes_start?.v).toBe("level");
});

it("takes No names from a source that only knows private titles, and never sends Everything", async () => {
  const p = await phone("notifications", { private_titles: { v: true, t: 5 } });
  await act(async () => void (await p.sync.current!.turnOn(home.url, ["notifications"])));
  await act(async () => void (await changeNotificationSettings(p.client, (s) => ({ ...s, shows: "everything" }))));
  await act(() => p.sync.current!.join("theirs"));
  await syncNow(p);
  expect(p.at.prefs.shows).toBe("nothing");
  expect(p.at.kept.notifications!.shows?.v).not.toBe("everything");
  await syncNow(p);
  expect(p.at.prefs.shows).toBe("nothing");
  expect(p.at.kept.notifications!.shows?.v).toBe("nothing");
});

it("sends a choice about notifications at once, with the time it was made at", async () => {
  const p = await phone("notifications", {});
  await act(async () => void (await p.sync.current!.turnOn(home.url, ["notifications"])));
  await syncNow(p);
  p.at.merged.length = 0;
  await act(async () => void (await changeNotificationSettings(p.client, (s) => ({ ...s, question: false }))));
  expect(p.at.merged).toEqual(["notifications"]);
  expect(p.at.kept.notifications!.question).toMatchObject({ v: false });
  expect(JSON.parse(mockKept.get(STORE_KEYS.settingsSyncStamps)!)).toMatchObject({ seen: { question: false } });
});

it.each([true, false])("focus syncs Notes while a notification reply waits (older first: %s)", async (olderFirst) => {
  const p = await phone("notifications", {});
  await act(async () => void (await p.sync.current!.turnOn(home.url, ["notifications", "notes"])));
  await syncNow(p);
  p.at.merged.length = 0;
  const before = p.at.prefs;
  let old!: () => void;
  let latest!: () => void;
  void choosing(p.client, new Promise<NotificationSettings>((r) => (old = () => r(before))));
  void choosing(p.client, new Promise<NotificationSettings>((r) => (latest = () => r(p.at.prefs))));
  if (olderFirst) old();
  const active = jest
    .mocked(AppState.addEventListener)
    .mock.calls.filter(([kind]) => kind === "change")
    .at(-1)!;
  await act(async () => (active[1] as (s: string) => void)("active"));
  expect(p.at.merged).toEqual(["notes"]);
  p.at.prefs = { ...before, shows: "nothing" };
  await act(async () => latest());
  expect(p.at.kept.notifications!.shows?.v).toBe("nothing");
  await act(async () => old());
  expect(p.at.merged).toEqual(["notes", "notifications", "notes"]);
});

it("goes on with an answer the version before kept for the appearance alone", async () => {
  mockKept.set(STORE_KEYS.settingsSync, JSON.stringify({ on: true, joined: true, through: home.url, categories: ["appearance"] }));
  mockKept.set(STORE_KEYS.settingsSyncStamps, JSON.stringify({ account: "ana", appearance: { appearance: 0 }, appearanceJoin: "theirs" }));
  const p = await phone("appearance", { appearance: { v: "dark", t: 0 } });
  await syncNow(p);
  expect(p.at.appearance).toBe("dark");
});

it("syncs the rest through a source from before notes", async () => {
  const p = await phone("notifications", { shows: { v: "nothing", t: 0 } }, ["one-setting"]);
  await act(async () => {
    await p.sync.current!.turnOn(home.url, ["appearance", "notifications", "notes"]);
    await p.sync.current!.join("theirs");
  });
  await syncNow(p);
  expect(p.at.prefs.shows).toBe("nothing");
  expect(p.at.merged).toEqual(["appearance", "notifications"]);
});

it("keeps both presses when notes return to Only you during overlapping rounds", async () => {
  const p = await first(CASES[2]!, 5);
  const answer = await held(p);
  const releases: (() => void)[] = [];
  const rounds: Promise<void>[] = [];
  for (const start of ["level", "owner"] as const) {
    await notePrefs.setStart(start);
    p.at.hold = () => new Promise<void>((r) => releases.push(r));
    await act(async () => void rounds.push(p.sync.current!.syncNow()));
  }
  await answer();
  for (const [i, release] of releases.entries())
    await act(async () => {
      release();
      await rounds[i];
    });
  expect(await notePrefs.start()).toBe("owner");
  await syncNow(p);
  expect(p.at.kept.notes!.notes_start?.v).toBe("owner");
});

it.each(["reading", "saving the start", "saving the notice"])(
  "a newer Notes revision while %s stops the older round from recording its answer",
  async (during) => {
    const p = await phone("notes", { notes_start: { v: "level", t: 5 }, everything_seen: { v: true, t: 5 } });
    let current = { notes: { notes_start: 1 } };
    const newer = async () => {
      current = { notes: { notes_start: 10 } };
      await notePrefs.setStart("owner");
    };
    const { start, setStart, setFlag } = notePrefs;
    p.at.hold = async () => {
      if (during === "reading") {
        jest.spyOn(notePrefs, "start").mockImplementationOnce(async () => {
          const value = await start();
          await newer();
          return value;
        });
      } else if (during === "saving the start") {
        jest.spyOn(notePrefs, "setStart").mockImplementationOnce(async (...args) => {
          await setStart(...args);
          await newer();
        });
      } else {
        jest.spyOn(notePrefs, "setFlag").mockImplementationOnce(async (...args) => {
          await setFlag(...args);
          await newer();
        });
      }
    };
    try {
      const result = await syncNotes({ client: p.client } as SourceConn, current, () => current);
      expect(result).toBeUndefined();
      expect(await notePrefs.start()).toBe("owner");
      expect(await notePrefs.flag("notesNoticeSeen")).toBe(during === "saving the notice");
    } finally {
      jest.restoreAllMocks();
    }
  },
);

it("leaving before answering about Notes keeps the joined categories on disk", async () => {
  const p = await phone("notes", { notes_start: { v: "level", t: 5 } });
  await act(async () => void (await p.sync.current!.turnOn(home.url, ["appearance"])));
  const before = mockKept.get(STORE_KEYS.settingsSync);
  await act(async () => expect(await p.sync.current!.turnOn(home.url, ["appearance", "notes"])).toBe(true));
  await p.view.unmount();
  expect(mockKept.get(STORE_KEYS.settingsSync)).toEqual(before);
});

it("keeps the last switch press while the phone saves a synced choice", async () => {
  const p = await phone("notifications", { question: { v: false, t: 5 } });
  await act(async () => {
    await p.sync.current!.turnOn(home.url, ["notifications"]);
    await p.sync.current!.join("theirs");
  });
  let release!: () => void;
  p.at.write = () => new Promise<void>((r) => (release = r));
  let round!: Promise<void>;
  await act(async () => void (round = p.sync.current!.syncNow()));
  expect(release).toBeDefined();
  const choose = (question: boolean) => changeNotificationSettings(p.client, (n) => ({ ...n, question }));
  let edits!: Promise<unknown>;
  await act(async () => void (edits = Promise.all([choose(false), choose(true)])));
  await act(async () => {
    release();
    await edits;
    await round;
  });
  expect(p.at.prefs.question).toBe(true);
  await syncNow(p);
  expect(p.at.kept.notifications!.question?.v).toBe(true);
});

it("after restart an owed choice waits through an unrelated switch and a slow resend", async () => {
  const p = await phone("notifications", {});
  await act(async () => void (await p.sync.current!.turnOn(home.url, ["notifications"])));
  p.at.merged.length = 0;
  await p.view.unmount();
  const next = await phone("notifications", {});
  next.at.owed = true;
  await act(async () => void (await changeNotificationSettings(next.client, (s) => ({ ...s, review: false }))));
  expect(next.at.merged).toEqual([]);
  let release!: () => void;
  next.at.write = () => new Promise<void>((r) => (release = r));
  const resend = changeNotificationSettings(next.client, (s) => ({ ...s, shows: "nothing" }));
  await syncNow(next);
  expect(next.at.merged).toEqual([]);
  next.at.owed = false;
  release();
  await act(async () => void (await resend));
  expect(next.at.kept.notifications!.shows?.v).toBe("nothing");
});
