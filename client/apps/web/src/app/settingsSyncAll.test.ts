/** What holds for every category of settings sync: the first answer, and changes while the source answers. */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { changeNotificationSettings, SYNC_OFF, type SyncChoice } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { currentLook, setLook } from "../theme/look.ts";
import { everythingSeenPref, notesStartPref } from "./notePrefs.ts";
import { addCategory, forgetSync, join, setSyncChoice, startSettingsSync, syncThrough } from "./settingsSync.ts";
import { enterSource } from "./unsentStore.ts";
import { forgetWords } from "./unsentWords.ts";
import { ShowsSending } from "./notificationShows.ts";
import { makeServices } from "./test/helpers.tsx";

type Category = "appearance" | "notifications" | "notes";
type Doc = Record<string, { v: unknown; t: number }>;
interface Sent {
  category: Category;
  settings: Doc;
}

let stop: () => void = () => undefined;
beforeEach(() => vi.useFakeTimers({ now: 10_000 }));
afterEach(() => {
  stop();
  forgetSync();
  localStorage.clear();
  setLook({ appearance: "auto" });
  notesStartPref.set("owner");
  everythingSeenPref.set(false);
  vi.useRealTimers();
});

/** A server that keeps the newest value of each key and the account's notification choices. */
function server(docs: Partial<Record<Category, Doc>>, features = ["notes", "one-setting"]) {
  const kept: Record<Category, Doc> = { appearance: {}, notifications: {}, notes: {}, ...docs };
  const at = {
    kept,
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
    offline: false,
    versionAway: false,
    write: undefined as (() => Promise<void>) | undefined,
    sent: [] as Sent[],
    /** Waited for, by category, before a merge is answered. */
    hold: {} as Partial<Record<Category, () => Promise<void>>>,
  };
  const synced = (category: Category) => ({
    [`GET /api/v1/settings-sync/${category}`]: () => {
      if (at.offline) throw new Error("offline");
      return { body: { settings: kept[category] } };
    },
    [`POST /api/v1/settings-sync/${category}`]: async ({ body }: { body: unknown }) => {
      const { settings } = body as { settings: Doc };
      at.sent.push({ category, settings });
      for (const [k, s] of Object.entries(settings)) if (s.t > (kept[category][k]?.t ?? -1)) kept[category][k] = s;
      const answer = structuredClone(kept[category]);
      await at.hold[category]?.();
      return { body: { settings: answer } };
    },
  });
  const { services } = makeServices({
    ...synced("appearance"),
    ...synced("notifications"),
    ...synced("notes"),
    "GET /api/v1/version": () => {
      if (at.versionAway) throw new Error("offline");
      return { body: { server: "0.3.27", features } };
    },
    "GET /api/v1/notifications/settings": () => ({ body: at.prefs }),
    "POST /api/v1/notifications/settings/change": async ({ body }) => {
      const write = at.write;
      at.write = undefined;
      await write?.();
      const change = body as Partial<NotificationSettings>;
      at.prefs = { ...at.prefs, ...change };
      if (change.shows)
        Object.assign(at.prefs, { private_titles: change.shows !== "everything", shows_rev: (at.prefs.shows_rev ?? 0) + 1 });
      return { body: at.prefs };
    },
  });
  return { at, services };
}
type Server = ReturnType<typeof server>;

interface Case {
  category: Category;
  key: string;
  /** What is chosen here first, what the source has, and what is chosen while it answers. */
  mine: string;
  theirs: string;
  newer: string;
  choose(client: Client, v: string): unknown;
  now(s: Server): unknown;
}
const choosePreview = (client: Client, v: string) => changeNotificationSettings(client, (s) => ({ ...s, shows: v as "who" }));
const CASES: Case[] = [
  {
    category: "appearance",
    key: "appearance",
    mine: "light",
    theirs: "auto",
    newer: "dark",
    choose: (_, v) => setLook({ appearance: v as "auto" }),
    now: () => currentLook().appearance,
  },
  {
    category: "notifications",
    key: "shows",
    mine: "everything",
    theirs: "nothing",
    newer: "who",
    choose: choosePreview,
    now: (s) => s.at.prefs.shows,
  },
  {
    category: "notes",
    key: "notes_start",
    mine: "level",
    theirs: "owner",
    newer: "level",
    // Two values only: the newer choice is made by going there and back.
    choose: (_, v) => {
      notesStartPref.set("owner");
      notesStartPref.set(v as "level");
    },
    now: () => notesStartPref.get(),
  },
];

const only = (c: Category): SyncChoice => ({ ...SYNC_OFF, on: true, categories: [c] });
const last = () => localStorage.getItem("cadenza.settings-sync.last");

/** This browser chose, the source has another choice, at time zero unless told otherwise, and "Use synced settings" is pressed. */
async function first(c: Case, slow = true, t = 0) {
  const s = server({ [c.category]: { [c.key]: { v: c.theirs, t } } });
  const { client, sources } = s.services;
  await c.choose(client, c.mine);
  setSyncChoice(only(c.category));
  stop = startSettingsSync(client, sources);
  const asked = Promise.withResolvers<void>();
  const reply = Promise.withResolvers<void>();
  if (slow)
    s.at.hold[c.category] = () => {
      delete s.at.hold[c.category];
      asked.resolve();
      return reply.promise;
    };
  const done = join(client, client, "theirs");
  if (slow) await asked.promise;
  return { ...s, client, reply, done };
}

describe.each(CASES)("settings sync of $category", (c) => {
  it("uses the synced choice when it is the default, and only once", async () => {
    const s = await first(c, false);
    await s.done;
    expect(c.now(s)).toBe(c.theirs);
    await c.choose(s.client, c.newer);
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(2000);
    expect(c.now(s)).toBe(c.newer);
    expect(s.at.kept[c.category][c.key]?.v).toBe(c.newer);
  });

  it.each([1, 2])("keeps the newest of %i choices made while the source answers, and sends it", async (changes) => {
    const s = await first(c, true, 5);
    vi.setSystemTime(11_000);
    if (changes === 2) await c.choose(s.client, c.mine);
    await c.choose(s.client, c.newer);
    s.reply.resolve();
    await s.done;
    expect(c.now(s)).toBe(c.newer);
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(2000);
    expect(c.now(s)).toBe(c.newer);
    expect(s.at.kept[c.category][c.key]?.v).toBe(c.newer);
  });

  it.each([
    ["switching off", (choice: SyncChoice) => setSyncChoice({ ...choice, joined: true, on: false })],
    ["another source", () => syncThrough("https://other.example")],
    ["another owner", () => forgetSync()],
    ["signing out", () => stop()],
  ] as const)("changes nothing when the answer comes after %s", async (_, leave) => {
    const s = await first(c, true, 5);
    leave(only(c.category));
    s.reply.resolve();
    await s.done;
    expect(c.now(s)).toBe(c.mine);
    expect(last()).toBeNull();
  });

  it("remembers the answer across an offline restart", async () => {
    const s = await first(c);
    s.reply.reject(new Error("offline"));
    await expect(s.done).rejects.toThrow();
    stop();
    stop = startSettingsSync(s.client, s.services.sources);
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(0);
    expect(c.now(s)).toBe(c.theirs);
  });

  it("keeps the first answer while offline, until a sync succeeds", async () => {
    const s = await first(c);
    s.reply.reject(new Error("offline"));
    await expect(s.done).rejects.toThrow();
    expect(c.now(s)).toBe(c.mine);
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(0);
    expect(c.now(s)).toBe(c.theirs);
  });
});

it("one category that fails does not take the answer from the others", async () => {
  const s = server({ notifications: { shows: { v: "nothing", t: 0 } }, notes: { notes_start: { v: "owner", t: 0 } } });
  const { client, sources } = s.services;
  notesStartPref.set("level");
  setSyncChoice({ ...SYNC_OFF, on: true });
  stop = startSettingsSync(client, sources);
  s.at.hold.notifications = () => Promise.reject(new Error("offline"));
  await expect(join(client, client, "theirs")).rejects.toThrow();
  delete s.at.hold.notifications;
  window.dispatchEvent(new Event("focus"));
  await vi.advanceTimersByTimeAsync(0);
  expect(s.at.prefs.shows).toBe("nothing");
  expect(notesStartPref.get()).toBe("owner");
});

const pending = () => (JSON.parse(localStorage.getItem("cadenza.settings-sync") ?? "{}") as { pending?: unknown }).pending;

it("keeps only the browser categories still waiting for their answer", async () => {
  const {
    at,
    services: { client, sources },
  } = server({});
  setSyncChoice({ ...SYNC_OFF, on: true });
  stop = startSettingsSync(client, sources);
  at.hold.notifications = () => Promise.reject(new Error("offline"));
  await expect(join(client, client, "mine")).rejects.toThrow();
  expect(pending()).toMatchObject({ answers: { notifications: "mine", notes: "mine" } });
  expect(pending()).not.toHaveProperty("answers.sources");
  delete at.hold.notifications;
  window.dispatchEvent(new Event("focus"));
  await vi.advanceTimersByTimeAsync(0);
  expect(pending()).toBeUndefined();
});

it("drops a phone-only answer left by a previous browser without dropping Notes", async () => {
  const s = server({ notes: { notes_start: { v: "owner", t: 0 } } });
  const { client, sources } = s.services;
  notesStartPref.set("level");
  setSyncChoice({ ...SYNC_OFF, on: true });
  stop = startSettingsSync(client, sources);
  s.at.offline = true;
  await expect(join(client, client, "theirs")).rejects.toThrow();
  stop();
  const key = "cadenza.settings-sync";
  const kept = JSON.parse(localStorage.getItem(key)!) as { pending: { answers: Record<string, string> } };
  kept.pending.answers.sources = "theirs";
  localStorage.setItem(key, JSON.stringify(kept));
  s.at.offline = false;
  stop = startSettingsSync(client, sources);
  await vi.advanceTimersByTimeAsync(0);
  expect(notesStartPref.get()).toBe("owner");
  expect(pending()).toBeUndefined();
});

/** The person answers "Use synced settings" while the source is away. `leave` signs out, `enter` signs in again and syncs. */
async function answeredOffline(c: Case, t: number, through = "") {
  localStorage.setItem("cadenza.account", "first");
  localStorage.setItem("cadenza.signedIn", "before");
  const s = server({ [c.category]: { [c.key]: { v: c.theirs, t } } });
  const { client } = s.services;
  const sources = otherSource(client);
  setSyncChoice({ ...only(c.category), through });
  if (through) sources.signIn("person");
  stop = startSettingsSync(client, sources);
  await c.choose(client, c.mine);
  s.at.offline = true;
  await expect(join(client, client, "theirs")).rejects.toThrow();
  const leave = () => {
    localStorage.removeItem("cadenza.signedIn");
    forgetWords();
    sources.signOut();
    stop();
  };
  const enter = async () => {
    localStorage.setItem("cadenza.signedIn", "after");
    stop = startSettingsSync(client, sources);
    await vi.advanceTimersByTimeAsync(0);
  };
  return { ...s, client, sources, leave, enter };
}

const OTHER = "https://other.example";
/** Another source, which a person signs in to and out of. */
function otherSource(client: Client) {
  let on = false;
  const heard = new Set<() => void>();
  const turn = (now: boolean) => {
    on = now;
    heard.forEach((f) => f());
  };
  return {
    subscribe: (f: () => void) => (heard.add(f), () => void heard.delete(f)),
    getState: () => ({ sources: [{ source: { id: "other.example", url: OTHER } }] }),
    scope: () => (on ? { client } : undefined),
    signIn(person: string, at?: string) {
      enterSource("other.example", person, at);
      turn(true);
    },
    signOut() {
      forgetWords("other.example");
      turn(false);
    },
  };
}

const later = () => vi.advanceTimersByTimeAsync(2000);
const sentValues = (s: Pick<Server, "at">, c: Case) => s.at.sent.filter(({ settings }) => (settings[c.key]?.t ?? 0) > 5);

describe.each(CASES)("an offline answer for $category", (c) => {
  it.each([0, 5])("is carried out when the same person signs in again (synced at %i)", async (t) => {
    const s = await answeredOffline(c, t);
    s.leave();
    s.at.offline = false;
    await s.enter();
    expect(c.now(s)).toBe(c.theirs);
    await later();
    window.dispatchEvent(new Event("focus"));
    await later();
    expect(c.now(s)).toBe(c.theirs);
    expect(s.at.kept[c.category][c.key]?.v).toBe(c.theirs);
    expect(sentValues(s, c)).toEqual([]);
    expect(pending()).toBeUndefined();
  });

  it.each(["before signing out", "after signing in"])("gives way to a choice made %s", async (when) => {
    const s = await answeredOffline(c, 5);
    vi.setSystemTime(20_000);
    if (when === "before signing out") await c.choose(s.client, c.newer);
    s.leave();
    await s.enter();
    if (when === "after signing in") await c.choose(s.client, c.newer);
    s.at.offline = false;
    window.dispatchEvent(new Event("focus"));
    await later();
    expect(c.now(s)).toBe(c.newer);
    expect(s.at.kept[c.category][c.key]?.v).toBe(c.newer);
  });

  it("is carried out once another tab has taken it over", async () => {
    const s = await answeredOffline(c, 5);
    s.leave();
    await s.enter();
    s.at.offline = false;
    const key = "cadenza.settings-sync";
    window.dispatchEvent(new StorageEvent("storage", { key, newValue: localStorage.getItem(key), storageArea: localStorage }));
    window.dispatchEvent(new Event("focus"));
    await later();
    expect(c.now(s)).toBe(c.theirs);
    expect(s.at.kept[c.category][c.key]?.v).toBe(c.theirs);
  });

  it("is carried out before a category turned on again joins", async () => {
    const s = await answeredOffline(c, 5);
    s.leave();
    await s.enter();
    s.at.offline = false;
    const added = c.category === "notes" ? "appearance" : "notes";
    await addCategory(s.client, s.client, added);
    await later();
    expect(c.now(s)).toBe(c.theirs);
    expect(s.at.kept[c.category][c.key]?.v).toBe(c.theirs);
  });
});

describe.each(CASES)("an offline answer for $category at another source", (c) => {
  it("waits until the same person is back at the other source", async () => {
    const s = await answeredOffline(c, 5, OTHER);
    s.leave();
    s.at.offline = false;
    await s.enter();
    // Setting the categories again must not take the answer along.
    setSyncChoice({ ...only(c.category), through: OTHER, joined: true });
    expect(s.at.sent).toEqual([]);
    s.sources.signIn("person");
    await later();
    expect(c.now(s)).toBe(c.theirs);
    expect(s.at.kept[c.category][c.key]?.v).toBe(c.theirs);
    expect(sentValues(s, c)).toEqual([]);
  });

  it("gives way to a choice made while signed out of the other source", async () => {
    const s = await answeredOffline(c, 5, OTHER);
    s.leave();
    s.at.offline = false;
    await s.enter();
    vi.setSystemTime(20_000);
    await c.choose(s.client, c.newer);
    s.sources.signIn("person");
    await later();
    expect(c.now(s)).toBe(c.newer);
    expect(s.at.kept[c.category][c.key]?.v).toBe(c.newer);
  });

  it.each([
    ["someone else", "stranger", undefined],
    ["the same name on another server", "person", "another-server-id"],
  ])("is asked again when %s signs in to the other source", async (_, person, id) => {
    const s = await answeredOffline(c, 5, OTHER);
    enterSource("other.example", "person", "first-server-id0");
    s.leave();
    s.at.offline = false;
    await s.enter();
    s.sources.signIn(person, id);
    await later();
    expect(c.now(s)).toBe(c.mine);
    expect(s.at.sent).toEqual([]);
    expect(JSON.parse(localStorage.getItem("cadenza.settings-sync")!)).toMatchObject({ on: true, joined: false });
    expect(pending()).toBeUndefined();
  });
});

it("takes No names from a source that only knows private titles, and never sends Everything", async () => {
  const s = server({ notifications: { private_titles: { v: true, t: 5 } } });
  const { client, sources } = s.services;
  setSyncChoice(only("notifications"));
  stop = startSettingsSync(client, sources);
  await choosePreview(client, "everything");
  await join(client, client, "theirs");
  await later();
  window.dispatchEvent(new Event("focus"));
  await later();
  expect(s.at.prefs.shows).toBe("nothing");
  expect(s.at.sent.map(({ settings }) => settings.shows?.v)).not.toContain("everything");
  expect(s.at.kept.notifications.private_titles?.v).toBe(true);
});

it("an unreachable version does not lose the choice to replace synced Notes on restart", async () => {
  const s = server({ notes: { notes_start: { v: "level", t: 5 } } });
  const { client, sources } = s.services;
  setSyncChoice(only("notes"));
  stop = startSettingsSync(client, sources);
  s.at.versionAway = true;
  await join(client, client, "mine").catch(() => false);
  stop();
  s.at.versionAway = false;
  stop = startSettingsSync(client, sources);
  await vi.advanceTimersByTimeAsync(0);
  expect(s.at.kept.notes.notes_start?.v).toBe("owner");
  expect(pending()).toBeUndefined();
});

it("syncs the rest through a server from before notes", async () => {
  const s = server({ notifications: { shows: { v: "nothing", t: 0 } } }, ["one-setting"]);
  const { client, sources } = s.services;
  setSyncChoice({ ...SYNC_OFF, on: true });
  stop = startSettingsSync(client, sources);
  expect(await join(client, client, "theirs")).toBe(true);
  expect(s.at.prefs.shows).toBe("nothing");
  expect(s.at.sent.map((x) => x.category)).toEqual(["appearance", "notifications"]);
  expect(pending()).toBeUndefined();
});

it("keeps a switch changed back while sync is saving it", async () => {
  const s = server({ notifications: { question: { v: false, t: 5 } } });
  const { client, sources } = s.services;
  const release = Promise.withResolvers<void>(),
    held = Promise.withResolvers<void>();
  s.at.write = () => {
    held.resolve();
    return release.promise;
  };
  setSyncChoice({ ...only("notifications"), joined: true });
  stop = startSettingsSync(client, sources);
  await held.promise;
  const choose = (question: boolean) => changeNotificationSettings(client, (n) => ({ ...n, question }));
  const edits = Promise.all([choose(false), choose(true)]);
  await vi.advanceTimersByTimeAsync(0);
  release.resolve();
  await edits;
  await vi.advanceTimersByTimeAsync(0);
  expect(s.at.prefs.question).toBe(true);
  expect(s.at.kept.notifications.question?.v).toBe(true);
});

it("does not tell a later sign-in what the previous one saved", async () => {
  const s = server({});
  const { client, sources } = s.services;
  setSyncChoice({ ...only("notifications"), joined: true });
  stop = startSettingsSync(client, sources);
  await vi.advanceTimersByTimeAsync(0);
  const reply = Promise.withResolvers<void>();
  s.at.write = () => reply.promise;
  const old = new ShowsSending(client).choose(s.at.prefs, "everything");
  localStorage.setItem("cadenza.signedIn", "next");
  stop();
  stop = startSettingsSync(client, sources);
  await vi.advanceTimersByTimeAsync(0);
  s.at.sent.length = 0;
  reply.resolve();
  await old;
  await vi.advanceTimersByTimeAsync(0);
  expect(s.at.sent).toEqual([]);
});

it.each([true, false])("an answer made offline is for the same account only (same: %s)", async (same) => {
  localStorage.setItem("cadenza.account", "first");
  const s = server({ notes: { notes_start: { v: "owner", t: 0 } } });
  const { client, sources } = s.services;
  notesStartPref.set("level");
  setSyncChoice(only("notes"));
  stop = startSettingsSync(client, sources);
  s.at.offline = true;
  await expect(join(client, client, "theirs")).rejects.toThrow();
  stop();
  if (!same) localStorage.setItem("cadenza.account", "other");
  s.at.offline = false;
  stop = startSettingsSync(client, sources);
  await vi.advanceTimersByTimeAsync(0);
  expect(notesStartPref.get()).toBe(same ? "owner" : "level");
  if (!same) expect(s.at.sent).toEqual([]);
});

it("after a second save fails, focus syncs only the saved switch and never republishes older values", async () => {
  const {
    at,
    services: { client, sources },
  } = server({});
  setSyncChoice({ ...only("notifications"), joined: true });
  stop = startSettingsSync(client, sources);
  await vi.advanceTimersByTimeAsync(0);
  at.sent.length = 0;
  at.write = async () => {
    at.write = () => Promise.reject(new Error("offline"));
  };
  vi.setSystemTime(20_000);
  const first = changeNotificationSettings(client, (n) => ({ ...n, question: false }));
  const second = changeNotificationSettings(client, (n) => ({ ...n, review: false }));
  const results = await Promise.allSettled([first, second]);
  expect(results.map((r) => r.status)).toEqual(["fulfilled", "rejected"]);
  await vi.advanceTimersByTimeAsync(0);
  window.dispatchEvent(new Event("pagehide"));
  await vi.advanceTimersByTimeAsync(0);
  expect(at.prefs.question).toBe(false);
  window.dispatchEvent(new Event("focus"));
  await vi.advanceTimersByTimeAsync(0);
  expect(at.kept.notifications.question?.v).toBe(false);
  expect(at.kept.notifications.review?.v).toBe(true);
  for (const { settings } of at.sent) {
    expect(settings.question?.v).toBe(false);
    expect(settings.review?.v).toBe(true);
    expect(settings.shows?.v).toBe("who");
  }
});
