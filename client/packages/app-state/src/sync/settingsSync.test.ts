import { afterEach, describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import {
  asksWhose,
  isRemoved,
  joinStamps,
  knowSources,
  newerStamps,
  noteNotifications,
  notificationValues,
  parseSyncChoice,
  sourceEntries,
  stampChanges,
  stampOwnChanges,
  syncCategory,
  syncNotifications,
  toSynced,
  withNotifications,
  type SeenChoices,
  type Stamps,
  type SyncedDoc,
  type Values,
} from "./settingsSync.ts";
import { choosing, onSettingsSaved } from "../notifications/choices.ts";
import { markRemovedElsewhere, renameSource } from "../sources/sources.ts";
import { DEFAULT_NOTIFICATION_SETTINGS } from "../notifications/preferences.ts";

afterEach(() => void vi.useRealTimers());

/** One round of a category in which nothing changes here meanwhile. */
const round = async (client: Client, category: "appearance", local: Values, stamps: Stamps, by: string, join?: "theirs") =>
  (await syncCategory(client, category, { local, stamps, by, join, latest: () => stamps }))!;

/** One round of the notification choices at a time, with what the client keeps. */
async function syncPrefs(client: Client, kept: SeenChoices, by: string, now: number, through = client) {
  vi.setSystemTime(now);
  return (await syncNotifications(client, () => kept, { by, join: undefined, through }))!;
}

describe("settings sync", () => {
  it("stamps only the keys that changed", () => {
    expect(stampChanges({ theme: "dark", font: "geist" }, { theme: "light", font: "geist" }, { font: 3 }, 10)).toEqual({
      font: 3,
      theme: 10,
    });
  });

  it("tells what sync set here from what the person changed meanwhile", () => {
    const bySync = { theme: "light", size: "l" };
    const before = { theme: "dark", font: "geist", size: "m" };
    expect(stampOwnChanges(before, { theme: "light", font: "plex", size: "s" }, {}, bySync, 10)).toEqual({ font: 10, size: 10 });
    // Told once: the same value chosen later is the person's.
    expect(stampOwnChanges({ theme: "dark" }, { theme: "light" }, {}, bySync, 20)).toEqual({ theme: 20 });
  });

  it("keeps a choice made during a round of sync the newest, whatever the other device's clock says", () => {
    expect(newerStamps({ a: 1, b: 1 }, { a: 5, b: 1, c: 0 }, { a: 90, b: 7 })).toEqual({ a: 91, b: 7, c: 0 });
  });

  it("makes no removal new when sync is joined again", () => {
    const local = { work: { removed: true }, home: { url: "https://home", name: "Home" } };
    expect(joinStamps("mine", local, {}, { work: 4, home: 4 }, 10)).toEqual({ work: 4, home: 10 });
  });

  it("stamps a change later than the value it replaces, whatever the clock says", () => {
    expect(stampChanges({ theme: "dark" }, { theme: "light" }, { theme: 10 }, 10)).toEqual({ theme: 11 });
    expect(stampChanges({ theme: "dark" }, { theme: "light" }, { theme: 50 }, 10)).toEqual({ theme: 51 });
  });

  it("applies only values newer than this client's", async () => {
    const call = vi.fn().mockResolvedValue({ settings: { theme: { v: "light", t: 20 }, font: { v: "mono", t: 5 } } });
    const out = await round({ call } as unknown as Client, "appearance", { theme: "dark", font: "geist" }, { theme: 10, font: 9 }, "web");
    expect(out.apply).toEqual({ theme: "light" });
    expect(out.stamps).toEqual({ theme: 20, font: 9 });
  });

  it("takes synced defaults at time zero only when chosen", async () => {
    const call = vi.fn().mockResolvedValue({ settings: { appearance: { v: "auto", t: 0 } } });
    const client = { call } as unknown as Client;
    const local = { appearance: "dark" };
    expect((await round(client, "appearance", local, { appearance: 0 }, "browser")).apply).toEqual({});
    expect((await round(client, "appearance", local, { appearance: 0 }, "browser", "theirs")).apply).toEqual({ appearance: "auto" });
  });

  it("sends local values with their stamps, never-stamped ones as 0, and applies the answer", async () => {
    const call = vi.fn().mockResolvedValue({ settings: { theme: { v: "light", t: 7, by: "laptop" }, size: { v: "m", t: 0 } } });
    const client = { call } as unknown as Client;
    const out = await round(client, "appearance", { theme: "dark", size: "m" }, { theme: 3 }, "phone");
    expect(call).toHaveBeenCalledWith("synced-settings-merge", {
      params: { category: "appearance" },
      body: { settings: { theme: { v: "dark", t: 3, by: "phone" }, size: { v: "m", t: 0, by: "phone" } } },
    });
    expect(out.apply).toEqual({ theme: "light" });
  });

  it("reads a stored choice, falling back to off", () => {
    expect(parseSyncChoice(null).on).toBe(false);
    expect(parseSyncChoice("{bad").on).toBe(false);
    expect(parseSyncChoice(JSON.stringify({ on: true, through: "https://h", categories: ["appearance", "tokens"] }))).toEqual({
      on: true,
      through: "https://h",
      categories: ["appearance"],
      joined: true,
    });
    expect(parseSyncChoice(JSON.stringify({ on: true, through: "", joined: false })).joined).toBe(false);
  });

  it("asks the first time when the source already holds a setting kept here, the same or not", () => {
    expect(asksWhose(true, { theme: "dark" }, {})).toBe(false);
    expect(asksWhose(true, { theme: "dark" }, { font: { v: "mono", t: 4 } })).toBe(false);
    expect(asksWhose(true, { theme: "dark" }, { theme: { v: "dark", t: 4 } })).toBe(true);
    expect(asksWhose(true, { theme: "dark" }, { theme: { v: "light", t: 4 } })).toBe(true);
  });

  it("asks a device that has answered before only when a setting differs", () => {
    expect(asksWhose(false, { theme: "dark" }, { theme: { v: "dark", t: 4 } })).toBe(false);
    expect(asksWhose(false, { theme: "dark" }, { theme: { v: "light", t: 4 } })).toBe(true);
  });

  it("joins by letting the source win or by making this device's settings the newest", () => {
    const remote = { theme: { v: "light", t: 4 } };
    expect(joinStamps("theirs", { theme: "dark", font: "geist" }, remote, { theme: 9, font: 2 }, 50)).toEqual({ theme: 0, font: 2 });
    expect(joinStamps("mine", { theme: "dark", font: "geist" }, remote, { theme: 9 }, 50)).toEqual({ theme: 50, font: 50 });
  });

  it("takes what notifications show as one choice from a source that knows one of its names", () => {
    const local = { shows: "everything", private_titles: false, question: true };
    const stamps = joinStamps("theirs", local, { private_titles: { v: true, t: 4 } }, { shows: 9, private_titles: 9, question: 2 }, 50);
    expect(stamps).toEqual({ shows: 0, private_titles: 0, question: 2 });
    expect(Object.keys(toSynced(local, stamps, "browser", "theirs"))).toEqual(["question"]);
    expect(Object.keys(toSynced(local, { ...stamps, shows: 60, private_titles: 60 }, "browser", "theirs"))).toHaveLength(3);
  });

  it("lists sources one key each, and a stamped source no longer listed as removed", () => {
    const list = [{ id: "home:7380", url: "http://home:7380", name: "Home" }];
    const stamps = knowSources(list, { "acme.example": 12 });
    expect(stamps).toEqual({ "acme.example": 12, "home:7380": 0 });
    const v = sourceEntries(list, stamps);
    expect(v).toEqual({ "home:7380": { url: "http://home:7380", name: "Home" }, "acme.example": { removed: true } });
    expect(isRemoved(v["acme.example"])).toBe(true);
    expect(isRemoved(v["home:7380"])).toBe(false);
    // Removing Home here changes its value, so stamping marks the removal as the newest.
    expect(stampChanges(v, sourceEntries([], stamps), stamps, 99)["home:7380"]).toBe(99);
  });

  it("sends a server that moved as it was added, so that other devices keep it", () => {
    const moved = { id: "old.example", url: "https://new.example", addedAs: "https://old.example", name: "Old", addedAt: 1 };
    expect(sourceEntries([moved], {})).toEqual({ "old.example": { url: "https://old.example", name: "Old" } });
  });

  it("sends a source kept here after a removal as removed, also when it changes here", () => {
    const list = markRemovedElsewhere(
      [{ id: "acme.example", url: "https://acme.example", name: "Acme", addedAt: 1 }],
      "acme.example",
      true,
    );
    const was = sourceEntries(list, { "acme.example": 7 });
    expect(was).toEqual({ "acme.example": { removed: true } });
    const renamed = sourceEntries(renameSource(list, "acme.example", "Work"), { "acme.example": 7 });
    expect(stampChanges(was, renamed, { "acme.example": 7 }, 99)).toEqual({ "acme.example": 7 });
    const back = sourceEntries(markRemovedElsewhere(list, "acme.example", false), { "acme.example": 7 });
    expect(back).toEqual({ "acme.example": { url: "https://acme.example", name: "Acme" } });
  });

  it("never sends a sign-in with a source", () => {
    const v = sourceEntries([{ id: "h", url: "https://h", name: "H", token: "secret" } as never], {});
    expect(JSON.stringify(v)).not.toContain("secret");
  });

  it("syncs each notification choice as its own key and applies only well-formed values", () => {
    const s = DEFAULT_NOTIFICATION_SETTINGS;
    expect(Object.keys(notificationValues(s)).sort()).toEqual([
      "private_titles",
      "publish",
      "question",
      "quiet",
      "request",
      "review",
      "shows",
    ]);
    const next = withNotifications(s, { question: !s.question, review: "yes", quiet: { on: true, start: "22:00", end: "07:00" } });
    expect(next.question).toBe(!s.question);
    expect(next.review).toBe(s.review);
    expect(next.quiet).toEqual({ on: true, start: "22:00", end: "07:00", tz: s.quiet.tz });
    expect(withNotifications(s, { quiet: { on: "x" } }).quiet).toEqual(s.quiet);
  });
});

describe("what a notification shows, synced", () => {
  const D = DEFAULT_NOTIFICATION_SETTINGS;
  const nothing = { ...D, shows: "nothing" };
  const everything = { ...D, shows: "everything", private_titles: false };
  const older = { ...D };
  delete older.shows;

  it("carries the choice, and an older app's switch where it was changed last", () => {
    expect(withNotifications(nothing, { shows: "who" })).toEqual(D);
    expect(withNotifications(D, { shows: "nothing" })).toEqual(nothing);
    expect(withNotifications(D, { shows: "everything", private_titles: false })).toEqual(everything);
    expect(withNotifications(D, { private_titles: false })).toEqual(everything);
    expect(withNotifications(everything, { private_titles: true })).toEqual(nothing);
    // A device that just joined gets both: they disagree only when an older app was last.
    expect(withNotifications(nothing, { shows: "who", private_titles: false })).toEqual(everything);
    expect(withNotifications(D, { shows: "loud" })).toEqual(D);
  });

  it("gives an older server what it can keep", () => {
    expect(withNotifications({ ...older, private_titles: false }, { shows: "who", private_titles: true })).toEqual(older);
    expect(withNotifications(older, { shows: "everything", private_titles: false })).toEqual({ ...older, private_titles: false });
    expect(notificationValues(older)).not.toHaveProperty("shows");
  });

  it("the default after an update doesn't undo what another device chose", async () => {
    let home: typeof D = D;
    const call = vi.fn(async (name: string, opts?: { body: object }) => {
      if (name === "version") return { features: ["one-setting"] };
      if (name === "notification-settings") return home;
      if (name === "notification-settings-change") return (home = { ...home, ...opts!.body });
      const sent = (opts!.body as { settings: Record<string, { t: number }> }).settings;
      return { settings: { shows: sent.shows!.t > 50 ? sent.shows : { v: "nothing", t: 50 } } };
    });
    const { shows: _, ...seen } = notificationValues(D);
    await syncPrefs({ call } as unknown as Client, { stamps: {}, seen }, "phone", 60);
    expect(home.shows).toBe("nothing");
  });
});

describe("notification sync", () => {
  const prefs = {
    question: true,
    review: true,
    request: true,
    publish: true,
    private_titles: true,
    quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
  };

  it("sends a choice changed since the last sync as just newer than the one before, and saves what's newer on the sync source", async () => {
    const call = vi.fn(async (name: string, opts?: { body?: unknown }) => {
      if (name === "version") return { server: "0.3.3" };
      if (name === "notification-settings") return { ...prefs, publish: false };
      if (name === "synced-settings-merge") return { settings: { review: { v: false, t: 50 } } };
      return opts?.body;
    });
    const out = await syncPrefs(
      { call } as unknown as Client,
      { stamps: { review: 10 }, seen: { ...notificationValues(prefs) } },
      "phone",
      40,
    );
    const sent = (call.mock.calls[1]?.[1] as { body: { settings: Record<string, { t: number }> } }).body.settings;
    expect(sent.publish?.t).toBe(1);
    expect(sent.question?.t).toBe(0);
    expect(call).toHaveBeenCalledWith("notification-settings-set", { body: { ...prefs, publish: false, review: false } });
    expect(out.seen).toMatchObject({ publish: false, review: false });
    expect(out.stamps.review).toBe(50);
  });

  it("keeps the choices on the client's own server and the synced copy on the source synced through", async () => {
    const home = vi.fn(async (name: string, opts?: { body?: unknown }) =>
      name === "version" ? { server: "0.3.3" } : name === "notification-settings" ? prefs : opts?.body,
    );
    const through = vi.fn(async () => ({ settings: { review: { v: false, t: 50 } } }));
    await syncPrefs({ call: home } as unknown as Client, { stamps: {} }, "browser", 1, { call: through } as unknown as Client);
    expect(through).toHaveBeenCalledTimes(1);
    expect(through).toHaveBeenCalledWith("synced-settings-merge", expect.objectContaining({ params: { category: "notifications" } }));
    expect(home).toHaveBeenCalledWith("notification-settings-set", { body: { ...prefs, review: false } });
    expect(home).not.toHaveBeenCalledWith("synced-settings-merge", expect.anything());
  });

  it("saves only the newer choices on a server that takes one at a time", async () => {
    const call = vi.fn(async (name: string) => {
      if (name === "version") return { features: ["one-setting"] };
      return name === "synced-settings-merge" ? { settings: { review: { v: false, t: 50 } } } : prefs;
    });
    await syncPrefs({ call } as unknown as Client, { stamps: {} }, "phone", 1);
    expect(call).toHaveBeenLastCalledWith("notification-settings-change", { body: { review: false } });
  });

  it("passes on a choice another device changed while a synced one was being saved", async () => {
    let home = prefs;
    const doc: Record<string, { v: unknown; t: number }> = { publish: { v: true, t: 10 }, review: { v: false, t: 50 } };
    const call = async (name: string, opts?: { body: object }) => {
      if (name === "version") return { features: ["one-setting"] };
      if (name === "notification-settings") return home;
      if (name === "notification-settings-change") return (home = { ...home, publish: false, ...opts!.body }); // publish: another device
      for (const [k, sent] of Object.entries((opts!.body as { settings: typeof doc }).settings))
        if (sent.t > (doc[k]?.t ?? -1)) doc[k] = sent;
      return { settings: doc };
    };
    const client = { call } as unknown as Client;
    const first = await syncPrefs(client, { stamps: { publish: 10 }, seen: notificationValues(prefs) }, "phone", 60);
    expect(home).toMatchObject({ publish: false, review: false });
    await syncPrefs(client, first, "phone", 70);
    expect(doc.publish).toMatchObject({ v: false, t: 11 });
  });

  it("saves nothing when the sync source has nothing newer", async () => {
    const call = vi.fn(async (name: string) => (name === "notification-settings" ? prefs : { settings: {} }));
    await syncPrefs({ call } as unknown as Client, { stamps: {} }, "browser", 1);
    expect(call).not.toHaveBeenCalledWith("notification-settings-set", expect.anything());
  });

  /** One server that keeps the choices, and whose synced copy says `doc`; asked runs before the first answer comes back. */
  function server(doc: Record<string, { v: unknown; t: number }>, asked: () => unknown = () => undefined) {
    const at = { prefs: { ...DEFAULT_NOTIFICATION_SETTINGS }, sent: [] as object[] };
    const call = vi.fn(async (name: string, opts?: { body: object }) => {
      if (name === "version") return { features: ["one-setting"] };
      if (name === "notification-settings") return at.prefs;
      if (name === "notification-settings-change") return (at.prefs = { ...at.prefs, ...opts!.body });
      at.sent.push((opts!.body as { settings: object }).settings);
      if (at.sent.length === 1) await asked();
      return { settings: doc };
    });
    return { at, client: { call } as unknown as Client };
  }
  const seen = notificationValues(DEFAULT_NOTIFICATION_SETTINGS);

  it("takes the synced defaults the first time when they were chosen", async () => {
    const { at, client } = server({ question: { v: true, t: 0 } });
    at.prefs.question = false;
    await syncNotifications(client, () => ({ stamps: { question: 0 } }), { by: "phone", join: undefined });
    expect(at.prefs.question).toBe(false);
    await syncNotifications(client, () => ({ stamps: { question: 0 } }), { by: "phone", join: "theirs" });
    expect(at.prefs.question).toBe(true);
  });

  it("keeps a choice made while the source answered, and takes the others", async () => {
    vi.setSystemTime(100);
    const kept: SeenChoices = { stamps: {}, seen };
    const { at, client } = server({ question: { v: false, t: 50 }, publish: { v: false, t: 50 }, review: { v: false, t: 50 } }, () => {
      at.prefs = { ...at.prefs, publish: false };
      at.prefs = { ...at.prefs, publish: true, request: false };
    });
    at.prefs.review = false;
    const out = (await syncNotifications(client, () => kept, { by: "phone", join: undefined }))!;
    expect(at.prefs).toMatchObject({ question: false, request: false, review: false });
    expect(out.stamps).toMatchObject({ question: 50, request: 100, review: 50 });
    await syncNotifications(client, () => out, { by: "phone", join: undefined });
    expect(at.sent[1]).toMatchObject({ request: { v: false, t: 100 } });
  });

  it("never shows more than was chosen meanwhile, also under the name older apps know", async () => {
    vi.setSystemTime(100);
    const doc = { shows: { v: "everything", t: 50 }, private_titles: { v: false, t: 50 } };
    const { at, client } = server(doc, () => (at.prefs = { ...at.prefs, shows: "nothing" }));
    const out = (await syncNotifications(client, () => ({ stamps: {}, seen }), { by: "phone", join: undefined }))!;
    expect(at.prefs).toMatchObject({ shows: "nothing", private_titles: true });
    // Both go together: a source with only one of them new would say that an older app shows everything.
    await syncNotifications(client, () => out, { by: "phone", join: undefined });
    expect(at.sent[1]).toMatchObject({ shows: { v: "nothing", t: 100 }, private_titles: { v: true, t: 100 } });
  });

  it("waits for a choice that is still on its way before it saves", async () => {
    vi.setSystemTime(100);
    let press = () => {};
    const pressed = new Promise<void>((r) => (press = r));
    const { at, client } = server({ question: { v: false, t: 50 }, shows: { v: "nothing", t: 50 } }, () => {
      const saving = pressed.then(() => (at.prefs = { ...at.prefs, shows: "everything", private_titles: false }));
      void choosing(client, saving, undefined, () => ["shows"]);
    });
    let kept: SeenChoices = { stamps: {}, seen };
    // As both apps do: a choice made here is noted with its time.
    onSettingsSaved(client, (saved, bySync, fields) => void (bySync || (kept = noteNotifications(kept, saved, 100, fields))));
    const syncing = syncNotifications(client, () => kept, { by: "phone", join: undefined });
    await vi.waitFor(() => expect(at.sent).toHaveLength(1));
    press();
    await syncing;
    expect(at.prefs).toMatchObject({ shows: "everything", question: false });
  });

  it("saves nothing for somebody who left while the source answered", async () => {
    let kept: SeenChoices | undefined = { stamps: {}, seen };
    const { at, client } = server({ question: { v: false, t: 50 } }, () => (kept = undefined));
    expect(await syncNotifications(client, () => kept, { by: "phone", join: undefined })).toBeUndefined();
    expect(at.prefs.question).toBe(true);
  });

  it("notes the time of a choice when it is saved, but not before the first sync", () => {
    const saved = { ...DEFAULT_NOTIFICATION_SETTINGS, publish: false };
    expect(noteNotifications({ stamps: { question: 0 }, seen }, saved, 9, ["publish"])).toEqual({
      stamps: { question: 0, publish: 9 },
      seen: notificationValues(saved),
    });
    // Without the fields that were pressed nobody knows when.
    expect(noteNotifications({ stamps: { question: 0 }, seen }, saved, 9).stamps).toEqual({ question: 0, publish: 1 });
    expect(noteNotifications({ stamps: {} }, saved, 9)).toEqual({ stamps: {} });
  });
});

describe("a difference nobody saw being made, between three devices", () => {
  const who = DEFAULT_NOTIFICATION_SETTINGS;
  const shows = (s: NotificationSettings, v: "nothing" | "who" | "everything") => ({ ...s, shows: v, private_titles: v !== "everything" });
  const [laptopSynced, later, muchLater] = [1_000_000, 2_000_000, 3_000_000];

  /** A server with its own choices and a synced copy, where the newer value of a key stays and a tie changes nothing. */
  function source() {
    const at = { prefs: { ...who }, doc: {} as SyncedDoc, answered: () => {} };
    const call = async (name: string, opts?: { body: object }) => {
      if (name === "version") return { features: ["one-setting"] };
      if (name === "notification-settings") return at.prefs;
      if (name === "notification-settings-change") return (at.prefs = { ...at.prefs, ...opts!.body });
      for (const [k, v] of Object.entries((opts!.body as { settings: SyncedDoc }).settings)) if (v.t > (at.doc[k]?.t ?? -1)) at.doc[k] = v;
      const settings = { ...at.doc };
      at.answered();
      return { settings };
    };
    return { at, client: { call } as unknown as Client };
  }
  /** A device of `home` that syncs through `through`. */
  function device(home: ReturnType<typeof source>, through: ReturnType<typeof source>) {
    let kept: SeenChoices = { stamps: {} };
    const sync = async (now: number) => void (kept = await syncPrefs(home.client, kept, "device", now, through.client));
    const choose = (change: Partial<NotificationSettings>, now: number) => {
      home.at.prefs = { ...home.at.prefs, ...change };
      kept = noteNotifications(kept, home.at.prefs, now, Object.keys(change));
    };
    return { sync, choose, kept: () => kept };
  }
  const set = (v: "nothing" | "who" | "everything") => {
    const { shows: s, private_titles } = shows(who, v);
    return { shows: s, private_titles } as Partial<NotificationSettings>;
  };
  /** The laptop is on Home, the work computer has a server of its own; both sync through Company. The tablet only uses Home. */
  async function three() {
    const [home, work, company] = [source(), source(), source()];
    const [laptop, office] = [device(home, company), device(work, company)];
    await laptop.sync(laptopSynced);
    await office.sync(laptopSynced);
    const shown = () => [home.at.prefs.shows, company.at.doc.shows?.v ?? "who", work.at.prefs.shows];
    const together = () => expect(company.at.doc.private_titles?.v).toBe(company.at.doc.shows?.v !== "everything");
    return { home, work, company, laptop, office, shown, together };
  }

  it.each(["before", "after"])("No names stays when Everything was chosen %s it on a server the laptop finds later", async (order) => {
    const { home, laptop, office, shown, together } = await three();
    const tablet = () => void (home.at.prefs = { ...home.at.prefs, ...set("everything") });
    if (order === "before") tablet();
    office.choose(set("nothing"), later);
    await office.sync(later);
    if (order === "after") tablet();
    await laptop.sync(muchLater);
    await office.sync(muchLater);
    expect(shown()).toEqual(["nothing", "nothing", "nothing"]);
    together();
  });

  it("No names stays also from a clock that is minutes behind", async () => {
    const { home, laptop, office, shown, together } = await three();
    home.at.prefs = { ...home.at.prefs, ...set("everything") };
    office.choose(set("nothing"), laptopSynced - 300_000);
    await office.sync(laptopSynced - 300_000);
    await laptop.sync(muchLater);
    await office.sync(laptopSynced);
    expect(shown()).toEqual(["nothing", "nothing", "nothing"]);
    together();
  });

  it("No names that the laptop saw before stays on the source, however often the laptop looks", async () => {
    const { home, work, company, laptop, office, together } = await three();
    office.choose(set("nothing"), later);
    await office.sync(later);
    await laptop.sync(later);
    expect(home.at.prefs.shows).toBe("nothing");
    home.at.prefs = { ...home.at.prefs, ...set("everything") };
    for (const t of [1, 2, 3]) await laptop.sync(muchLater + t);
    await office.sync(muchLater + 9);
    expect([company.at.doc.shows?.v, work.at.prefs.shows]).toEqual(["nothing", "nothing"]);
    together();
  });

  it("a newer Everything that a person chose wins over No names", async () => {
    const { laptop, office, shown, together } = await three();
    office.choose(set("nothing"), later);
    await office.sync(later);
    await laptop.sync(later);
    laptop.choose(set("everything"), muchLater);
    await laptop.sync(muchLater);
    await office.sync(muchLater);
    expect(shown()).toEqual(["everything", "everything", "everything"]);
    together();
  });

  it("No names found on a server stays there, and goes everywhere instead of an Everything chosen before it was found", async () => {
    const { home, laptop, office, shown, together } = await three();
    office.choose(set("everything"), later);
    await office.sync(later);
    home.at.prefs = { ...home.at.prefs, ...set("nothing"), question: false };
    for (const t of [1, 2]) await laptop.sync(muchLater + t);
    await office.sync(muchLater + 3);
    expect(shown()).toEqual(["nothing", "nothing", "nothing"]);
    together();
    // The next choice a person makes is everybody's again.
    office.choose(set("who"), muchLater + 4);
    await office.sync(muchLater + 4);
    await laptop.sync(muchLater + 5);
    expect(shown()).toEqual(["who", "who", "who"]);
  });

  it("a real No names that has not reached the source yet goes there, not the Everything found over it", async () => {
    const { home, work, company, laptop, office, together } = await three();
    laptop.choose(set("nothing"), later);
    home.at.prefs = { ...home.at.prefs, ...set("everything") };
    await laptop.sync(muchLater);
    await office.sync(muchLater);
    expect([company.at.doc.shows?.v, work.at.prefs.shows]).toEqual(["nothing", "nothing"]);
    together();
  });

  it("a laptop that never synced brings no time of its own", async () => {
    const [home, company] = [source(), source()];
    company.at.doc = { shows: { v: "nothing", t: 1 }, private_titles: { v: true, t: 1 } };
    home.at.prefs = { ...home.at.prefs, ...set("everything") };
    await device(home, company).sync(muchLater);
    expect([home.at.prefs.shows, company.at.doc.shows?.v]).toEqual(["nothing", "nothing"]);
  });

  it("Everything found while the source answers does not win over No names either", async () => {
    const { home, work, company, laptop, office, together } = await three();
    office.choose(set("nothing"), later);
    await office.sync(later);
    company.at.answered = () => void (home.at.prefs = { ...home.at.prefs, ...set("everything") });
    await laptop.sync(muchLater);
    company.at.answered = () => {};
    await laptop.sync(muchLater + 1);
    await office.sync(muchLater + 2);
    expect([company.at.doc.shows?.v, work.at.prefs.shows]).toEqual(["nothing", "nothing"]);
    together();
  });

  it("another setting found different gives way to a choice made since the last sync, and goes on when there is none", async () => {
    const { home, work, laptop, office } = await three();
    office.choose({ question: false }, later);
    office.choose({ question: true }, later);
    await office.sync(later);
    home.at.prefs = { ...home.at.prefs, question: false, publish: false };
    await laptop.sync(muchLater);
    await office.sync(muchLater);
    expect([home.at.prefs.question, work.at.prefs.question]).toEqual([true, true]);
    expect([home.at.prefs.publish, work.at.prefs.publish]).toEqual([false, false]);
  });
});
