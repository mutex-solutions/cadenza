import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import {
  asksWhose,
  isRemoved,
  joinStamps,
  knowSources,
  newerStamps,
  notificationValues,
  parseSyncChoice,
  sourceEntries,
  stampChanges,
  stampOwnChanges,
  syncCategory,
  syncNotifications,
  withNotifications,
} from "./settingsSync.ts";
import { markRemovedElsewhere, renameSource } from "../sources/sources.ts";
import { DEFAULT_NOTIFICATION_SETTINGS } from "../notifications/preferences.ts";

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
    const out = await syncCategory(
      { call } as unknown as Client,
      "appearance",
      { theme: "dark", font: "geist" },
      { theme: 10, font: 9 },
      "web",
    );
    expect(out.apply).toEqual({ theme: "light" });
    expect(out.stamps).toEqual({ theme: 20, font: 9 });
  });

  it("takes synced defaults at time zero only when chosen", async () => {
    const call = vi.fn().mockResolvedValue({ settings: { appearance: { v: "auto", t: 0 } } });
    const client = { call } as unknown as Client;
    const local = { appearance: "dark" };
    expect((await syncCategory(client, "appearance", local, { appearance: 0 }, "browser")).apply).toEqual({});
    expect((await syncCategory(client, "appearance", local, { appearance: 0 }, "browser", "theirs")).apply).toEqual({ appearance: "auto" });
  });

  it("sends local values with their stamps, never-stamped ones as 0, and applies the answer", async () => {
    const call = vi.fn().mockResolvedValue({ settings: { theme: { v: "light", t: 7, by: "laptop" }, size: { v: "m", t: 0 } } });
    const client = { call } as unknown as Client;
    const out = await syncCategory(client, "appearance", { theme: "dark", size: "m" }, { theme: 3 }, "phone");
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
    await syncNotifications({ call } as unknown as Client, { stamps: {}, seen }, "phone", 60);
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

  it("stamps a choice changed since the last sync and saves what's newer on the sync source", async () => {
    const call = vi.fn(async (name: string, opts?: { body?: unknown }) => {
      if (name === "version") return { server: "0.3.3" };
      if (name === "notification-settings") return { ...prefs, publish: false };
      if (name === "synced-settings-merge") return { settings: { review: { v: false, t: 50 } } };
      return opts?.body;
    });
    const out = await syncNotifications(
      { call } as unknown as Client,
      { stamps: { review: 10 }, seen: { ...notificationValues(prefs) } },
      "phone",
      40,
    );
    const sent = (call.mock.calls[1]?.[1] as { body: { settings: Record<string, { t: number }> } }).body.settings;
    expect(sent.publish?.t).toBe(40);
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
    await syncNotifications({ call: home } as unknown as Client, { stamps: {} }, "browser", 1, { call: through } as unknown as Client);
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
    await syncNotifications({ call } as unknown as Client, { stamps: {} }, "phone", 1);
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
    const first = await syncNotifications(client, { stamps: { publish: 10 }, seen: notificationValues(prefs) }, "phone", 60);
    expect(home).toMatchObject({ publish: false, review: false });
    await syncNotifications(client, first, "phone", 70);
    expect(doc.publish).toMatchObject({ v: false, t: 70 });
  });

  it("saves nothing when the sync source has nothing newer", async () => {
    const call = vi.fn(async (name: string) => (name === "notification-settings" ? prefs : { settings: {} }));
    await syncNotifications({ call } as unknown as Client, { stamps: {} }, "browser", 1);
    expect(call).not.toHaveBeenCalledWith("notification-settings-set", expect.anything());
  });
});
