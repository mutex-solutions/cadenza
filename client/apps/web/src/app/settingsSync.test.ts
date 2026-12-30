/** The first answer can still be on its way when the browser's choices change. */
import { afterEach, expect, it, vi } from "vitest";
import { SYNC_OFF, type SyncChoice } from "@cadenza/app-state";
import { currentLook, setLook } from "../theme/look.ts";
import { textSizePref } from "./prefs.ts";
import { forgetSync, join, setSyncChoice, startSettingsSync, syncThrough } from "./settingsSync.ts";
import { makeServices } from "./test/helpers.tsx";

const starting: SyncChoice = { ...SYNC_OFF, on: true, categories: ["appearance"] };
const last = () => localStorage.getItem("cadenza.settings-sync.last");
let stop: () => void;
afterEach(() => {
  stop();
  forgetSync();
  setLook({ appearance: "auto" });
  textSizePref.set("m");
  vi.useRealTimers();
});

async function held(holdRead = false) {
  vi.useFakeTimers({ now: 10000 });
  setSyncChoice(starting);
  setLook({ appearance: "light" });
  const entered = Promise.withResolvers<void>();
  const reply = Promise.withResolvers<void>();
  const settings = { appearance: { v: "auto", t: 0 }, textSize: { v: "l", t: 0 } };
  const sent: unknown[] = [];
  async function wait() {
    entered.resolve();
    await reply.promise;
  }
  const { services } = makeServices({
    "GET /api/v1/settings-sync/appearance": async () => {
      if (holdRead) await wait();
      return { body: { settings } };
    },
    "POST /api/v1/settings-sync/appearance": async ({ body }) => {
      sent.push((body as { settings: typeof settings }).settings.appearance);
      if (!holdRead && sent.length === 1) await wait();
      return { body: { settings } };
    },
  });
  const { client, sources } = services;
  stop = startSettingsSync(client, sources);
  const answer = () => join(client, client, "theirs");
  const done = answer();
  await entered.promise;
  vi.setSystemTime(11600);
  return { reply, done, sent, answer, client };
}

it("keeps the newer colour and its stamp but imports an untouched text size", async () => {
  const { reply, done, sent } = await held();
  setLook({ appearance: "dark" });
  reply.resolve();
  await done;
  expect(currentLook().appearance).toBe("dark");
  expect(textSizePref.get()).toBe("l");
  await vi.advanceTimersByTimeAsync(1500);
  expect(sent[1]).toMatchObject({ v: "dark", t: 11600 });
});

it.each([
  ["Close", () => setSyncChoice({ ...starting, on: false })],
  ["switching off", () => setSyncChoice({ ...starting, joined: true, on: false })],
  ["another source", () => syncThrough("https://other.example")],
  ["another owner", forgetSync],
  ["unmount", () => stop()],
] as const)("ignores the first reply after %s", async (_, cancel) => {
  const { reply, done } = await held();
  cancel();
  reply.resolve();
  await done;
  expect(last()).toBeNull();
  expect(currentLook().appearance).toBe("light");
  expect(textSizePref.get()).toBe("m");
});

it("closing while reading the source does not start a merge", async () => {
  const { reply, done, sent } = await held(true);
  setSyncChoice({ ...starting, on: false });
  reply.resolve();
  await done;
  expect(sent).toEqual([]);
  expect(last()).toBeNull();
});

it.each(["focus", "another answer"])("keeps the first answer through failure and %s until success", async (retry) => {
  const { reply, done, answer } = await held();
  reply.reject(new Error("offline"));
  await expect(done).rejects.toThrow();
  expect(last()).toBeNull();
  if (retry === "focus") {
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(0);
  } else await answer();
  expect(currentLook().appearance).toBe("auto");
  expect(last()).toBe("11600");
});

it("keeps edits made while reading the first stamps", async () => {
  const { reply, done, sent } = await held(true);
  setLook({ appearance: "dark" });
  reply.resolve();
  await done;
  expect(sent[0]).toMatchObject({ v: "dark", t: 11600 });
});

it("a new answer replaces the failed one before focus can retry it", async () => {
  const { reply, done, sent, client } = await held();
  reply.reject(new Error("offline"));
  await expect(done).rejects.toThrow();
  const mine = join(client, client, "mine");
  window.dispatchEvent(new Event("focus"));
  await mine;
  expect(sent).toHaveLength(2);
  expect(sent[1]).toMatchObject({ v: "light", t: 11600 });
  expect(currentLook().appearance).toBe("light");
});
