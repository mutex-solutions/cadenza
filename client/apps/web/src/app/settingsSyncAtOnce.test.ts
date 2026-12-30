/** The server keeps the choices about notifications, so settings sync has to hear of each one made here. */
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { changeNotificationSettings, SYNC_OFF } from "@cadenza/app-state";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { forgetSync, setSyncChoice, startSettingsSync } from "./settingsSync.ts";
import { makeServices } from "./test/helpers.tsx";

const MERGE = "/api/v1/settings-sync/notifications";
let stop: () => void;
beforeEach(() => vi.useFakeTimers({ now: 10_000 }));
afterEach(() => {
  stop();
  forgetSync();
  localStorage.clear();
  vi.useRealTimers();
});

/** A browser that synced its notification choices a moment ago. held: what later merges wait for. */
async function synced(on = true) {
  let prefs = { question: true, review: true, request: true, publish: true, private_titles: true } as NotificationSettings;
  prefs.quiet = { on: false, start: "22:00", end: "07:00", tz: "UTC" };
  const at = { held: Promise.resolve() };
  const { services, f } = makeServices({
    "GET /api/v1/version": () => ({ body: { server: "0.3.27", features: ["one-setting"] } }),
    "GET /api/v1/notifications/settings": () => ({ body: prefs }),
    "POST /api/v1/notifications/settings/change": ({ body }) => ({ body: (prefs = { ...prefs, ...(body as object) }) }),
    [`POST ${MERGE}`]: async () => {
      await at.held;
      return { body: { settings: {} } };
    },
  });
  setSyncChoice({ ...SYNC_OFF, on: true, joined: true, categories: ["notifications"] });
  stop = startSettingsSync(services.client, services.sources);
  await vi.advanceTimersByTimeAsync(0);
  if (!on) setSyncChoice({ ...SYNC_OFF, categories: ["notifications"] });
  f.calls.length = 0;
  vi.setSystemTime(20_000);
  const sent = () => f.of("POST", MERGE).map((c) => (c.body as { settings: Record<string, { v: unknown; t: number }> }).settings.question);
  const choose = () => changeNotificationSettings(services.client, (s) => ({ ...s, question: false }));
  return { at, sent, choose, leave: () => window.dispatchEvent(new Event("pagehide")) };
}

it("sends a choice at once, without the tab getting the focus again", async () => {
  const { sent, choose } = await synced();
  await choose();
  await vi.advanceTimersByTimeAsync(0);
  expect(sent()).toMatchObject([{ v: false, t: 20_000 }]);
});

it("sends it once more by itself when the page goes before the source has it, and not after", async () => {
  const { at, sent, choose, leave } = await synced();
  let answer = () => {};
  at.held = new Promise<void>((r) => (answer = r));
  await choose();
  await vi.advanceTimersByTimeAsync(0);
  expect(sent()).toHaveLength(1);
  leave();
  await vi.advanceTimersByTimeAsync(0);
  expect(sent()).toHaveLength(2);
  expect(sent()[1]).toMatchObject({ v: false, t: 20_000 });
  answer();
  await vi.advanceTimersByTimeAsync(0);
  const before = sent().length;
  leave();
  await vi.advanceTimersByTimeAsync(0);
  expect(sent()).toHaveLength(before);
});

it("sends nothing while sync is off, and dates the choice for later", async () => {
  const { sent, choose, leave } = await synced(false);
  await choose();
  leave();
  await vi.advanceTimersByTimeAsync(3000);
  expect(sent()).toEqual([]);
  expect(JSON.parse(localStorage.getItem("cadenza.settings-sync.notifications") ?? "{}")).toMatchObject({ question: 20_000 });
});
