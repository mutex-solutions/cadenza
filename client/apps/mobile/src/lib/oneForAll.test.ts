import { describe, expect, it } from "vitest";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { carriers, inOneZone, shownFor, stepped, typedTime, varying } from "./oneForAll";

const NOW = new Date("2026-12-28T00:00:00Z");
const quiet = (start: string, end: string, on = true, tz = "Asia/Ho_Chi_Minh") => ({ on, start, end, tz });
const HANOI = "Asia/Ho_Chi_Minh";

describe("quiet hours of several sources beside each other", () => {
  it("are as each server says them while they count in one time zone", () => {
    const all = [quiet("22:00", "07:00", true, "Europe/Berlin"), quiet("20:00", "06:00", false)];
    expect(inOneZone(all, HANOI, NOW)).toEqual(all);
  });

  it("are all in the phone's when they count in several", () => {
    // 22:00–07:00 in Berlin is 04:00–13:00 in Hanoi.
    expect(inOneZone([quiet("22:00", "07:00"), quiet("22:00", "07:00", true, "Europe/Berlin")], HANOI, NOW)).toEqual([
      quiet("22:00", "07:00"),
      quiet("04:00", "13:00"),
    ]);
    const unknown = quiet("22:00", "07:00", true, "Mars/Olympus");
    expect(inOneZone([quiet("22:00", "07:00"), unknown], HANOI, NOW)[1]).toEqual(unknown);
  });
});

const settings = (o: Partial<NotificationSettings>): NotificationSettings => ({
  question: true,
  review: true,
  request: true,
  publish: true,
  shows: "who",
  private_titles: true,
  quiet: quiet("22:00", "07:00", false),
  ...o,
});

describe("what one page shows for sources that differ", () => {
  it("is on when any source sends that kind, and the most any of them shows", () => {
    const all = shownFor([
      settings({ question: false, publish: false, shows: "nothing" }),
      settings({ question: false, shows: "everything", private_titles: false }),
    ]);
    expect(all).toMatchObject({ question: false, publish: true, shows: "everything" });
    expect(shownFor([settings({ shows: undefined }), settings({})]).shows).toBe("who");
    expect(shownFor([settings({ shows: undefined })]).shows).toBeUndefined();
  });

  it("shows the first quiet hours that are on, never a longer time made of several", () => {
    const all = shownFor([
      settings({ quiet: quiet("20:00", "05:00", false) }),
      settings({ quiet: quiet("22:00", "07:00") }),
      settings({ quiet: quiet("12:00", "13:00") }),
    ]);
    expect(all.quiet).toEqual(quiet("22:00", "07:00"));
  });

  it("knows what differs; times of quiet hours that are off don't", () => {
    const off = settings({ quiet: quiet("20:00", "05:00", false) });
    expect([...varying([settings({}), off])]).toEqual([]);
    expect([...varying([])]).toEqual([]);
    expect([...varying([settings({}), settings({ review: false, shows: "nothing", quiet: quiet("22:00", "07:00") })])]).toEqual([
      "review",
      "shows",
      "quiet",
    ]);
  });

  it("names everyone who carries the names, and the phone's own store", () => {
    const relay = { providers: ["relay"], relay_url: "https://push.mutex.solutions" };
    expect(carriers([relay], "android")).toBe("our relay and Google");
    expect(carriers([null], "ios")).toBe("our relay and Apple");
    expect(carriers([relay, { providers: ["expo"] }], "android")).toBe("our relay, Expo and Google");
    expect(carriers([{ providers: ["fcm"] }], "android")).toBe("Google");
    expect(carriers([{ providers: ["webpush"] }, undefined], "android")).toBe("");
  });
});

describe("times", () => {
  it("reads what people type and steps past midnight", () => {
    expect(["2215", "7:00", "22:15", "6:4"].map(typedTime)).toEqual(["22:15", "07:00", "22:15", "6:4"]);
    expect([stepped("23:45", 30), stepped("00:00", -30)]).toEqual(["00:15", "23:30"]);
  });
});
