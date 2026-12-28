import { describe, expect, it } from "vitest";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { carriers, oneQuiet, shownFor, stepped, typedTime } from "./oneForAll";

const NOW = new Date("2026-12-28T00:00:00Z");
const quiet = (start: string, end: string, on = true, tz = "Asia/Ho_Chi_Minh") => ({ on, start, end, tz });
const one = (...all: ReturnType<typeof quiet>[]) => {
  const [first, ...rest] = all;
  const q = oneQuiet([first!, ...rest], "Asia/Ho_Chi_Minh", NOW);
  return q.on ? `${q.start}–${q.end}` : "off";
};

describe("one set of quiet hours for all sources", () => {
  it.each([
    ["one source keeps its own", [quiet("22:00", "07:00")], "22:00–07:00"],
    ["the same everywhere stays", [quiet("22:00", "07:00"), quiet("22:00", "07:00")], "22:00–07:00"],
    ["on at one makes it quiet at all", [quiet("22:00", "07:00", false), quiet("23:15", "06:30")], "23:15–06:30"],
    ["the first start and the last end", [quiet("22:00", "07:00"), quiet("23:00", "08:00")], "22:00–08:00"],
    ["one inside the other", [quiet("23:00", "05:00"), quiet("21:00", "09:00")], "21:00–09:00"],
    ["night and noon: the shorter way round", [quiet("22:00", "07:00"), quiet("12:00", "13:00")], "22:00–13:00"],
    ["both halves of the day: all but a minute", [quiet("00:00", "12:00"), quiet("12:00", "00:00")], "00:00–23:59"],
    ["off everywhere stays off", [quiet("22:00", "07:00", false), quiet("20:00", "06:00", false)], "off"],
  ])("%s", (_, all, want) => expect(one(...all)).toBe(want));

  it("wakes nobody: every minute that was quiet anywhere stays quiet", () => {
    const minute = (t: string) => Number(t.slice(0, 2)) * 60 + Number(t.slice(3));
    const holds = (q: { start: string; end: string }, m: number) =>
      (m - minute(q.start) + 1440) % 1440 < (minute(q.end) - minute(q.start) + 1440) % 1440;
    const times = ["00:00", "05:30", "07:00", "12:00", "18:45", "23:00"];
    for (const a of times)
      for (const b of times)
        for (const c of times)
          for (const d of times) {
            if (a === b || c === d) continue;
            const all = [quiet(a, b), quiet(c, d)] as const;
            const q = oneQuiet([...all], "Asia/Ho_Chi_Minh", NOW);
            for (let m = 0; m < 1440; m += 15)
              if (all.some((x) => holds(x, m)) && !(m === 1425 && q.end === "23:59"))
                expect([a, b, c, d, m, holds(q, m)]).toEqual([a, b, c, d, m, true]);
          }
  });

  it("counts sources in other time zones in the phone's", () => {
    // 22:00–07:00 in Berlin is 04:00–13:00 in Hanoi.
    expect(oneQuiet([quiet("22:00", "07:00"), quiet("22:00", "07:00", true, "Europe/Berlin")], "Asia/Ho_Chi_Minh", NOW)).toEqual(
      quiet("22:00", "13:00"),
    );
    expect(oneQuiet([quiet("22:00", "07:00", true, "Europe/Berlin")], "Asia/Ho_Chi_Minh", NOW).tz).toBe("Europe/Berlin");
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
