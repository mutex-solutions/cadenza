/** What holds for every category of settings sync: the first answer, and changes while the source answers. */
import { renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { changeNotificationSettings, choosing, SYNC_OFF, type SyncChoice } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { currentLook, setLook } from "../theme/look.ts";
import { everythingSeenPref, notesStartPref } from "./notePrefs.ts";
import { addCategory, forgetSync, join, setSyncChoice, startSettingsSync, syncThrough, useSyncChoice } from "./settingsSync.ts";
import { enterSource } from "./unsentStore.ts";
import { forgetWords } from "./unsentWords.ts";
import { sendKeptShows, ShowsSending, showsSending } from "./notificationShows.ts";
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
    signIn(person: string | undefined, at?: string) {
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
  ])("is forgotten, and sync is off, when %s signs in to the other source", async (_, person, id) => {
    const s = await answeredOffline(c, 5, OTHER);
    enterSource("other.example", "person", "first-server-id0");
    s.leave();
    s.at.offline = false;
    await s.enter();
    s.sources.signIn(person, id);
    await later();
    expect(c.now(s)).toBe(c.mine);
    expect(s.at.sent).toEqual([]);
    expect(JSON.parse(localStorage.getItem("cadenza.settings-sync")!)).toMatchObject({ on: false, joined: false });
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

it("after a second save fails, focus picks up the saved switch", async () => {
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
  expect(at.sent).toEqual([]);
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

it("a failed preview on a server without numbered choices does not block the next round", async () => {
  const {
    at,
    services: { client, sources },
  } = server({});
  delete at.prefs.shows_rev;
  at.prefs.shows = "everything";
  at.prefs.private_titles = false;
  setSyncChoice({ ...only("notifications"), joined: true });
  stop = startSettingsSync(client, sources);
  await vi.advanceTimersByTimeAsync(0);
  at.sent.length = 0;
  at.write = () => Promise.reject(new Error("offline"));
  await expect(choosePreview(client, "nothing")).rejects.toThrow();
  window.dispatchEvent(new Event("focus"));
  await vi.advanceTimersByTimeAsync(0);
  expect(at.sent.map((s) => s.settings.shows?.v)).toEqual(["everything"]);
});

it("leaving with a choice pending does not send the previous saved choice", async () => {
  const {
    at,
    services: { client, sources },
  } = server({});
  setSyncChoice({ ...only("notifications"), joined: true });
  stop = startSettingsSync(client, sources);
  await vi.advanceTimersByTimeAsync(0);
  at.sent.length = 0;
  await choosing(client, Promise.resolve(at.prefs));
  const latest = Promise.withResolvers<NotificationSettings>();
  void choosing(client, latest.promise);
  window.dispatchEvent(new Event("pagehide"));
  await vi.advanceTimersByTimeAsync(0);
  expect(at.sent).toEqual([]);
  latest.resolve(at.prefs);
  await vi.advanceTimersByTimeAsync(0);
  expect(at.sent).toHaveLength(1);
});

it.each([true, false])("Notes continues while the newest notification choice waits (older reply first: %s)", async (olderFirst) => {
  const {
    at,
    services: { client, sources },
  } = server({});
  setSyncChoice({ ...only("notifications"), categories: ["notifications", "notes"], joined: true });
  stop = startSettingsSync(client, sources);
  await vi.advanceTimersByTimeAsync(0);
  at.sent.length = 0;
  const old = Promise.withResolvers<NotificationSettings>();
  const latest = Promise.withResolvers<NotificationSettings>();
  void choosing(client, old.promise);
  void choosing(client, latest.promise);
  const before = at.prefs;
  if (olderFirst) old.resolve(before);
  window.dispatchEvent(new Event("focus"));
  await vi.advanceTimersByTimeAsync(0);
  expect(at.sent.map((s) => s.category)).toEqual(["notes"]);
  at.prefs = { ...before, shows: "nothing" };
  latest.resolve(at.prefs);
  await vi.advanceTimersByTimeAsync(0);
  expect(at.kept.notifications.shows?.v).toBe("nothing");
  old.resolve(before);
  await vi.advanceTimersByTimeAsync(0);
  expect(at.sent.map((s) => s.category)).toEqual(["notes", "notifications"]);
});

it.each(["focus", "restart", "slow appearance sync"])("retries No names on %s without sending Everything first", async (when) => {
  const {
    at,
    services: { client, sources },
  } = server({});
  const slow = when === "slow appearance sync";
  setSyncChoice({ ...only("notifications"), categories: slow ? ["appearance", "notifications"] : ["notifications"], joined: true });
  stop = startSettingsSync(client, sources);
  const listen = when !== "restart" ? sendKeptShows(client) : undefined;
  await vi.advanceTimersByTimeAsync(0);
  at.sent.length = 0;
  const reply = Promise.withResolvers<void>();
  at.write = () => {
    at.write = () => Promise.reject(new Error("offline"));
    return reply.promise;
  };
  const sending = showsSending(client);
  const more = sending.choose(at.prefs, "everything");
  const less = sending.choose(at.prefs, "nothing");
  await vi.advanceTimersByTimeAsync(0);
  reply.resolve();
  await Promise.all([more, less]);
  await vi.advanceTimersByTimeAsync(0);
  expect(at.prefs.shows).toBe("everything");
  expect(sending.kept()?.shows).toBe("nothing");
  expect(at.sent).toEqual([]);

  await changeNotificationSettings(client, (s) => ({ ...s, review: false }));
  await vi.advanceTimersByTimeAsync(0);
  expect(at.sent).toEqual([]);
  const appearance = Promise.withResolvers<void>();
  if (slow) at.hold.appearance = () => appearance.promise;
  const previews = () => at.sent.filter((s) => s.category === "notifications").map((s) => s.settings.shows?.v);
  const retry = Promise.withResolvers<void>();
  const write = vi.fn(() => retry.promise);
  at.write = write;
  if (when === "restart") {
    stop();
    stop = startSettingsSync(client, sources);
  }
  const off = listen ?? sendKeptShows(client);
  try {
    if (when !== "restart") window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(0);
    expect(write).toHaveBeenCalledOnce();
    expect.soft(previews()).toEqual([]);
    retry.resolve();
    await vi.advanceTimersByTimeAsync(0);
    appearance.resolve();
    await vi.advanceTimersByTimeAsync(0);
    expect(sending.kept()).toBeUndefined();
    expect(at.prefs.shows).toBe("nothing");
    expect(previews()).toEqual(["nothing"]);
    expect(at.kept.notifications.shows?.v).toBe("nothing");
  } finally {
    off();
  }
});

it("a switch saved while No names waits reaches the source without another look at the page", async () => {
  const {
    at,
    services: { client, sources },
  } = server({});
  setSyncChoice({ ...only("notifications"), joined: true });
  stop = startSettingsSync(client, sources);
  const off = sendKeptShows(client);
  await vi.advanceTimersByTimeAsync(0);
  at.sent.length = 0;
  at.write = () => Promise.reject(new Error("offline"));
  await showsSending(client).choose(at.prefs, "nothing");
  await changeNotificationSettings(client, (s) => ({ ...s, review: false }));
  await vi.advanceTimersByTimeAsync(4000);
  expect(at.sent).toEqual([]);
  await vi.advanceTimersByTimeAsync(1000);
  off();
  expect(at.kept.notifications).toMatchObject({ shows: { v: "nothing" }, review: { v: false } });
});

it("no notification round starts while Everything waits behind an older request", async () => {
  const {
    at,
    services: { client, sources },
  } = server({});
  setSyncChoice({ ...only("notifications"), joined: true });
  stop = startSettingsSync(client, sources);
  await vi.advanceTimersByTimeAsync(0);
  at.sent.length = 0;
  const first = Promise.withResolvers<void>();
  const taken = at.prefs;
  at.write = () => first.promise;
  const sending = showsSending(client);
  const picks = (["everything", "nothing", "everything"] as const).map((shows) => sending.choose(taken, shows));
  await vi.advanceTimersByTimeAsync(0);
  expect(at.prefs.shows).toBe("nothing");
  window.dispatchEvent(new Event("focus"));
  window.dispatchEvent(new Event("pagehide"));
  await vi.advanceTimersByTimeAsync(0);
  expect(at.sent).toEqual([]);
  first.resolve();
  await Promise.all(picks);
  await vi.advanceTimersByTimeAsync(0);
  expect(at.prefs.shows).toBe("everything");
  expect(new Set(at.sent.map((s) => s.settings.shows?.v))).toEqual(new Set(["everything"]));
});

describe("a category turned on while an answer waits", () => {
  const notes = { notes_start: { v: "level", t: 5 } };
  const asks = () => renderHook(() => useSyncChoice()).result.current;

  it("passes a category needing no question before asking for the next one", async () => {
    const s = await answeredOffline(CASES[0]!, 5);
    s.at.kept.notes = notes;
    for (const c of ["notifications", "notes"] as const) await expect(addCategory(s.client, s.client, c)).rejects.toThrow();
    s.at.offline = false;
    window.dispatchEvent(new Event("focus"));
    await later();
    expect(asks().later).toEqual(["notifications", "notes"]);
    expect(await addCategory(s.client, s.client, "notifications")).toBe(false);
    expect(asks()).toMatchObject({ later: ["notes"], settled: true });
    expect(await addCategory(s.client, s.client, "notes")).toBe(true);
  });

  it("queues a question even after preparation when the merge still fails", async () => {
    const s = await answeredOffline(CASES[0]!, 5);
    s.at.offline = false;
    s.at.kept.notes = notes;
    s.at.hold.appearance = () => Promise.reject(new Error("away"));
    window.dispatchEvent(new Event("focus"));
    await later();
    await expect(addCategory(s.client, s.client, "notes")).rejects.toThrow();
    expect(asks().later).toEqual(["notes"]);
  });

  it("keeps its question until the source is back, also when the page is loaded again", async () => {
    const s = await answeredOffline(CASES[0]!, 5);
    s.at.kept.notes = notes;
    await expect(addCategory(s.client, s.client, "notes")).rejects.toThrow();
    stop();
    stop = startSettingsSync(s.client, s.sources);
    await later();
    expect(asks()).toMatchObject({ later: ["notes"], settled: false });
    s.at.offline = false;
    window.dispatchEvent(new Event("focus"));
    await later();
    expect(asks()).toMatchObject({ later: ["notes"], settled: true, choice: { categories: ["appearance"] } });
    expect(await addCategory(s.client, s.client, "notes")).toBe(true);
    expect(asks().later).toEqual([]);
    expect(s.at.sent.filter((x) => x.category === "notes")).toEqual([]);
  });

  it("waits with the answer until the same person signs in at the other source, and says so", async () => {
    const s = await answeredOffline(CASES[0]!, 5, OTHER);
    s.at.kept.notes = notes;
    s.leave();
    s.at.offline = false;
    await s.enter();
    // Signed in, but the source didn't say who it is.
    enterSource("other.example", undefined);
    s.sources.signIn(undefined);
    await later();
    expect(asks().unnamed).toBe(true);
    expect(await addCategory(s.client, s.client, "notes")).toBe(false);
    expect(s.at.sent).toEqual([]);
    s.sources.signOut();
    s.sources.signIn("person");
    await later();
    expect(asks()).toMatchObject({ later: ["notes"], settled: true, unnamed: false });
    expect(currentLook().appearance).toBe("auto");
  });

  it("does not give the waiting answer to who is there unnamed, also when its preparation is done", async () => {
    localStorage.setItem("cadenza.account", "first");
    const s = server({ appearance: { appearance: { v: "auto", t: 5 } }, notes });
    const { client } = s.services;
    const sources = otherSource(client);
    setSyncChoice({ ...only("appearance"), through: OTHER });
    sources.signIn("person");
    stop = startSettingsSync(client, sources);
    s.at.hold.appearance = () => Promise.reject(new Error("offline"));
    await expect(join(client, client, "theirs")).rejects.toThrow();
    delete s.at.hold.appearance;
    s.at.sent.length = 0;
    sources.signOut();
    sources.signIn(undefined);
    expect(await addCategory(client, client, "notes")).toBe(false);
    await later();
    expect(s.at.sent).toEqual([]);
    expect(asks()).toMatchObject({ later: ["notes"], unnamed: true });
  });

  it.each(["another account", "someone else at the source", "switching off"])("is forgotten after %s", async (who) => {
    const s = await answeredOffline(CASES[0]!, 5, OTHER);
    await expect(addCategory(s.client, s.client, "notes")).rejects.toThrow();
    s.leave();
    if (who === "another account") forgetSync();
    await s.enter();
    if (who === "switching off") setSyncChoice({ ...only("appearance"), on: false });
    s.sources.signIn(who === "someone else at the source" ? "stranger" : "person");
    await later();
    expect(asks().later).toEqual([]);
    expect(pending()).toBeUndefined();
  });
});

it("takes No names from the source over Everything it only finds on this server, and never sends that", async () => {
  vi.useFakeTimers({ now: 10_000 });
  const { at, services } = server({ notifications: {} });
  const { client, sources } = services;
  setSyncChoice({ ...only("notifications"), joined: true });
  stop = startSettingsSync(client, sources);
  await vi.advanceTimersByTimeAsync(0);
  // A second look, as the page gets the focus again.
  const look = async (now: number) => {
    vi.setSystemTime(now);
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(0);
  };
  await look(11_000);
  at.kept.notifications = { shows: { v: "nothing", t: 20_000 }, private_titles: { v: true, t: 20_000 } };
  at.prefs = { ...at.prefs, shows: "everything", private_titles: false };
  await look(30_000);
  expect(at.prefs).toMatchObject({ shows: "nothing", private_titles: true });
  expect(at.kept.notifications).toMatchObject({ shows: { v: "nothing", t: 20_000 }, private_titles: { v: true, t: 20_000 } });
});

it("keeps No names it only finds on this server when an older Everything reaches the source afterwards", async () => {
  vi.useFakeTimers({ now: 10_000 });
  const { at, services } = server({ notifications: {} });
  setSyncChoice({ ...only("notifications"), joined: true });
  stop = startSettingsSync(services.client, services.sources);
  await vi.advanceTimersByTimeAsync(0);
  const look = async (now: number) => {
    vi.setSystemTime(now);
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(0);
  };
  await look(11_000);
  // Another app of this server, which doesn't sync, shows less.
  at.prefs = { ...at.prefs, shows: "nothing", private_titles: true };
  await look(30_000);
  // Chosen on another device before that, and only now it gets through. The source keeps the newer one.
  const kept = at.kept.notifications;
  for (const [k, v] of Object.entries({ shows: "everything", private_titles: false }))
    if ((kept[k]?.t ?? -1) < 20_000) kept[k] = { v, t: 20_000 };
  await look(40_000);
  expect(at.prefs).toMatchObject({ shows: "nothing", private_titles: true });
  expect(at.kept.notifications).toMatchObject({ shows: { v: "nothing" }, private_titles: { v: true } });
});
