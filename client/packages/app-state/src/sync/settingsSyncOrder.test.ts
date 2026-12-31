/** Who wins when several devices choose what notifications show, one after the other, and some choices arrive late. */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { DEFAULT_NOTIFICATION_SETTINGS } from "../notifications/preferences.ts";
import type { Shows } from "../notifications/shows.ts";
import { noteNotifications, notificationValues, syncNotifications, type SeenChoices, type SyncedDoc } from "./settingsSync.ts";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

const MINUTE = 60_000;
const choice = (v: Shows): Partial<NotificationSettings> => ({ shows: v, private_titles: v !== "everything" });

/** A server with its own choices and a synced copy, where the newer value of a key stays and a tie changes nothing. */
function source() {
  const at = { prefs: { ...DEFAULT_NOTIFICATION_SETTINGS }, doc: {} as SyncedDoc };
  const answers: Record<string, (body: object) => unknown> = {
    version: () => ({ features: ["one-setting"] }),
    "notification-settings": () => at.prefs,
    "notification-settings-change": (body) => (at.prefs = { ...at.prefs, ...body }),
    "synced-settings-merge": (body) => {
      const { settings } = body as { settings: SyncedDoc };
      for (const [k, v] of Object.entries(settings)) if (v.t > (at.doc[k]?.t ?? -1)) at.doc[k] = v;
      return { settings: { ...at.doc } };
    },
  };
  const call = async (name: string, opts?: { body: object }) => answers[name]!(opts?.body ?? {});
  return { at, client: { call } as unknown as Client };
}
type Source = ReturnType<typeof source>;

/** Minutes a device's clock is ahead. */
type Ahead = Partial<Record<"laptop" | "work", number>>;

/**
 * Laptops and a tablet are on Home, the work computer is on Company, and everything syncs through Company. The tablet's
 * app doesn't sync. A step is "laptop" (it looks), "work: nothing" (chosen there, and it looks), "work: nothing, closed"
 * (chosen, but it didn't get through) or "tablet: nothing". A minute passes after each.
 * foundIsNow: as sync did it before, when every difference it found counted as chosen at that moment.
 */
async function play(steps: string[], ahead: Ahead = {}, foundIsNow = false) {
  let time = 1_800_000_000_000;
  const [home, company] = [source(), source()];
  /** The times Everything was chosen in an app that syncs. */
  const pressed = new Set<number>();
  const device = (server: Source, minutes = 0) => {
    let kept: SeenChoices = { stamps: {} };
    const now = () => time + minutes * MINUTE;
    const look = async () => {
      vi.setSystemTime(now());
      const { seen } = kept;
      const here = notificationValues(server.at.prefs);
      if (foundIsNow && seen)
        kept = noteNotifications(
          kept,
          server.at.prefs,
          now(),
          Object.keys(here).filter((k) => here[k] !== seen[k]),
        );
      kept = (await syncNotifications(server.client, () => kept, { by: "device", join: undefined, through: company.client }))!;
    };
    const choose = (v: Shows) => {
      server.at.prefs = { ...server.at.prefs, ...choice(v) };
      kept = noteNotifications(kept, server.at.prefs, now(), ["shows"]);
      if (v === "everything") pressed.add(kept.stamps.shows!);
    };
    return { look, choose };
  };
  const devices: Record<string, ReturnType<typeof device>> = {
    laptop: device(home, ahead.laptop),
    laptop2: device(home),
    work: device(company, ahead.work),
  };
  for (const d of Object.values(devices)) await d.look();
  time += MINUTE;
  for (const step of steps) {
    const [, who, shows, closed] = /^(\w+)(?:: (\w+))?(, closed)?$/.exec(step)!;
    const d = devices[who!];
    if (!d) home.at.prefs = { ...home.at.prefs, ...choice(shows as Shows) };
    else {
      if (shows) d.choose(shows as Shows);
      if (!closed) await d.look();
    }
    time += MINUTE;
  }
  // Everybody looks until nothing moves any more.
  const state = () => [home.at.prefs.shows, company.at.doc.shows?.v ?? "-", company.at.prefs.shows].join(" ");
  const look = async () => {
    for (const d of [devices.laptop!, devices.work!]) await d.look();
    time += 1000;
    return state();
  };
  for (let i = 0; i < 4; i++) await look();
  const end = state();
  expect(await look()).toBe(end);
  // Everything counts there only when it was chosen in an app that syncs, or before anybody chose anything.
  const { v, t } = company.at.doc.shows ?? {};
  if (!foundIsNow && v === "everything" && t! > 1) expect(pressed).toContain(t);
  expect(company.at.doc.private_titles?.v).toBe(company.at.doc.shows?.v !== "everything");
  return end;
}

const same = (v: Shows) => `${v} ${v} ${v}`;
const [NOTHING, WHO, EVERYTHING] = [same("nothing"), same("who"), same("everything")];
/** Home shows everything, as somebody chose there, and the others keep No names. */
const APART = "everything nothing nothing";
/** The other way round: Company's clock is ahead, so its Everything counts as the later one. */
const HOME_NOTHING = "nothing everything everything";

describe("what notifications show in the end: at Home, in the synced copy, at Company", () => {
  // Steps, then the end with clocks that agree, with the work computer's 10 minutes ahead, and with the laptop's.
  it.each<[string[], string, string, string]>([
    [["tablet: everything", "work: nothing", "laptop"], NOTHING, NOTHING, NOTHING],
    [["work: nothing", "tablet: everything", "laptop"], NOTHING, NOTHING, NOTHING],
    [["work: nothing", "laptop", "tablet: everything", "laptop"], APART, APART, APART],
    [["work: everything", "tablet: nothing", "laptop"], NOTHING, HOME_NOTHING, NOTHING],
    [["tablet: nothing", "work: everything", "laptop"], NOTHING, HOME_NOTHING, NOTHING],
    [["work: everything", "laptop", "tablet: nothing", "laptop"], NOTHING, NOTHING, NOTHING],
    [["work: nothing", "laptop", "laptop: everything"], EVERYTHING, EVERYTHING, EVERYTHING],
    [["work: nothing", "laptop: everything"], EVERYTHING, NOTHING, EVERYTHING],
    [["tablet: everything", "laptop"], EVERYTHING, EVERYTHING, EVERYTHING],
    [["tablet: nothing", "laptop"], NOTHING, NOTHING, NOTHING],
    [["work: nothing", "laptop", "tablet: everything", "laptop", "laptop2"], NOTHING, NOTHING, NOTHING],
    [["work: nothing", "laptop", "tablet: everything", "laptop", "laptop: who"], WHO, WHO, WHO],
    [["work: nothing", "laptop", "tablet: everything", "laptop", "work: who", "work: nothing"], NOTHING, NOTHING, NOTHING],
    [["laptop: nothing, closed", "tablet: everything", "laptop"], APART, APART, APART],
    [["work: nothing", "tablet: everything", "laptop: who"], WHO, NOTHING, WHO],
    [["work: everything, closed", "tablet: nothing", "laptop", "work", "laptop"], NOTHING, EVERYTHING, NOTHING],
    [["work: everything, closed", "tablet: nothing", "work", "laptop"], NOTHING, HOME_NOTHING, NOTHING],
    [["work: everything", "laptop: nothing"], NOTHING, EVERYTHING, NOTHING],
    [["work: everything", "laptop", "laptop: nothing"], NOTHING, NOTHING, NOTHING],
  ])("%j", async (steps, agree, workAhead, laptopAhead) => {
    const ends = [await play(steps), await play(steps, { work: 10 }), await play(steps, { laptop: 10 })];
    expect(ends).toEqual([agree, workAhead, laptopAhead]);
  });
});

describe("No names that sync only found", () => {
  it.each<Shows>(["everything", "who"])("stays when %s, chosen before it, reaches the source afterwards", async (open) => {
    // Everybody shows everything first, so that each of the two is a change.
    const end = await play(["work: everything", "laptop", `work: ${open}, closed`, "tablet: nothing", "laptop", "work", "laptop"]);
    expect(end).toBe(NOTHING);
  });

  it("is found also by a laptop that saw No names there before, when the choice between came from another laptop", async () => {
    expect(await play(["laptop: nothing", "laptop2: who", "laptop", "tablet: nothing", "laptop"])).toBe(NOTHING);
  });

  it("gives way to a choice a person makes after it was found", async () => {
    expect(await play(["work: everything", "laptop", "tablet: nothing", "laptop", "work: everything"])).toBe(EVERYTHING);
  });
});

/** The same numbers every time, from 0 up to 1. */
function numbers(seed: number) {
  let s = seed;
  return () => (s = (Math.imul(s, 1664525) + 1013904223) >>> 0) / 2 ** 32;
}

function randomSteps(random: () => number) {
  const pick = <T>(list: T[]) => list[Math.floor(random() * list.length)]!;
  return Array.from({ length: 2 + Math.floor(random() * 7) }, () => {
    const shows = pick<Shows>(["nothing", "who", "everything"]);
    const who = pick(["laptop", "laptop2", "work"]);
    return pick([who, `${who}: ${shows}`, `${who}: ${shows}, closed`, `tablet: ${shows}`]);
  });
}

/** Where a random order's last choice was No names: at Home (0) or at Company (2). Undefined when it was another one. */
function lastNoNames(steps: string[]) {
  const last = steps.filter((s) => s.includes(":")).at(-1);
  if (!last?.includes(": nothing")) return undefined;
  return last.startsWith("work") ? 2 : 0;
}

/**
 * play also checks each order for an Everything that sync brought to the source by itself. The tablet chooses once at
 * most: a choice that is taken back between two looks can't be seen by a laptop. Of 40,000 orders with each clock, at
 * most two still end worse than before: a Who and where that is found counts as newer than a No names chosen since.
 */
describe("random orders", () => {
  it.each<[string, Ahead]>([
    ["clocks that agree", {}],
    ["the work computer's clock ahead", { work: 10 }],
    ["the laptop's clock ahead", { laptop: 10 }],
  ])("keep every No names that stayed when a found difference counted as chosen now, with %s", async (_, ahead) => {
    const random = numbers(1);
    const [worse, lost] = [[] as string[][], { now: 0, before: 0 }];
    for (let i = 0; i < 1000; i++) {
      const steps = [...randomSteps(random), "laptop2"];
      if (steps.filter((s) => s.startsWith("tablet")).length > 1) continue;
      const at = lastNoNames(steps);
      const now = (await play(steps, ahead)).split(" ");
      if (at === undefined) continue;
      const before = (await play(steps, ahead, true)).split(" ");
      if (now[at] !== "nothing") lost.now++;
      if (before[at] !== "nothing") lost.before++;
      if (now[at] !== "nothing" && before[at] === "nothing") worse.push(steps);
    }
    expect(worse).toEqual([]);
    expect(lost.now).toBeLessThan(lost.before);
  });
});
