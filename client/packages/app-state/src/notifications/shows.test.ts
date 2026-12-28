import { describe, expect, it } from "vitest";
import type { PushConfig } from "@cadenza/app-transport/api";
import { DEFAULT_NOTIFICATION_SETTINGS as D, settingsToast } from "./preferences.ts";
import { relayNotification } from "./relay.ts";
import { showsChoices, showsNow, showsReaders, showsWaits, withShows } from "./shows.ts";

const older = { ...D };
delete older.shows;

describe("what a notification shows", () => {
  it("is who and where until somebody chooses, and says nothing personal in the words a phone really gets", () => {
    expect(showsNow(D)).toBe("who");
    const [nothing] = showsChoices(D);
    expect(relayNotification({ kind: "question" })).toMatchObject(nothing!.example);
    expect(showsChoices(D).map((c) => c.label)).toEqual(["Nothing personal", "Who and where", "Everything"]);
  });

  it("says a choice in both forms, so an older app reads it too", () => {
    expect(withShows(D, "who")).toEqual({ ...D, shows: "who", private_titles: true });
    expect(withShows(D, "everything")).toEqual({ ...D, shows: "everything", private_titles: false });
  });

  it("offers an older server only the two it knows, in its own words", () => {
    expect(showsChoices(older).map((c) => c.value)).toEqual(["nothing", "everything"]);
    expect(showsChoices(older)[1]?.example.body).toBe("Has a question for you.");
    expect(withShows(older, "everything")).toEqual({ ...older, private_titles: false });
    expect(showsNow({ ...older, private_titles: false })).toBe("everything");
  });

  it("names who can read it on the way, once the server has said how it sends", () => {
    const official: PushConfig = { providers: ["relay", "webpush"], relay_url: "https://push.mutex.solutions/" };
    for (const push of [null, official])
      expect(showsReaders(push)).toBe("Our relay and Apple or Google can read what a notification shows.");
    expect(showsReaders({ ...official, relay_url: "https://push.example.com" })).toMatch(/^This server's relay and Apple or Google can/);
    expect(showsReaders({ providers: ["expo", "fcm"] })).toMatch(/^Expo and Apple or Google can/);
    expect(showsReaders({ providers: ["fcm", "webpush"] })).toMatch(/^Google can/);
    expect(showsReaders({ providers: ["webpush"] })).toBe("");
    expect(showsReaders(undefined)).toBe("");
  });

  it("can't show more before the app knows who reads it, but can always show nothing", () => {
    expect([showsWaits("who", undefined), showsWaits("everything", undefined), showsWaits("nothing", undefined)]).toEqual([
      true,
      true,
      false,
    ]);
    expect(showsWaits("everything", null)).toBe(false);
  });

  it("says what changed", () => {
    expect(settingsToast(withShows(D, "nothing"), D)).toBe("Notifications show who and where");
    expect(settingsToast(withShows(D, "who"), withShows(D, "everything"))).toBe("Notifications show everything");
    expect(settingsToast({ ...older, private_titles: false }, older)).toBe("Notifications show nothing personal");
  });
});
