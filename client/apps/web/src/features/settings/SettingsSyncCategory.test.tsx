/** One category turned back on, while the others sync. */
import { act, fireEvent, renderHook, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { SYNC_OFF } from "@cadenza/app-state";
import { notesStartPref } from "../../app/notePrefs.ts";
import { useSyncChoice, forgetSync, join, setSyncChoice, startSettingsSync } from "../../app/settingsSync.ts";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { setLook } from "../../theme/look.ts";
import { SettingsSyncSection } from "./SettingsSyncSection.tsx";

const LOOK = "/api/v1/settings-sync/appearance";
const NOTES = "/api/v1/settings-sync/notes";
let stop: () => void;
beforeEach(() => vi.useFakeTimers({ now: 10_000 }));
afterEach(() => {
  stop();
  forgetSync();
  setLook({ appearance: "auto" });
  notesStartPref.set("owner");
  localStorage.clear();
  vi.useRealTimers();
});

/** Appearance syncs, Notes is off here, and the source has another choice of how notes start. */
async function show(level = "level") {
  const notes = { notes_start: { v: level, t: 5 } };
  const merge = vi.fn(() => ({ body: { settings: notes } }) as { status?: number; body: unknown });
  const read = vi.fn(() => ({ body: { settings: notes } }) as { status?: number; body: unknown });
  const look = vi.fn(() => ({ body: { settings: {} } }) as { status?: number; body: unknown });
  const { services, f } = makeServices({
    "GET /api/v1/version": () => ({ body: { server: "0.3.27", features: ["notes"] } }),
    [`GET ${LOOK}`]: look,
    [`POST ${LOOK}`]: () => ({ body: { settings: {} } }),
    [`GET ${NOTES}`]: read,
    [`POST ${NOTES}`]: merge,
  });
  setSyncChoice({ ...SYNC_OFF, on: true, joined: true, categories: ["appearance"] });
  stop = startSettingsSync(services.client, services.sources);
  const say = vi.fn();
  renderWith(<SettingsSyncSection say={say} />, services);
  await act(() => vi.advanceTimersByTimeAsync(0));
  return { f, merge, read, say, look, client: services.client };
}
const on = (name: string) => screen.getByRole("switch", { name }).getAttribute("aria-checked");
const press = (node: HTMLElement) =>
  act(async () => {
    fireEvent.click(node);
    await vi.advanceTimersByTimeAsync(0);
  });
const pressNotes = () => press(screen.getByRole("switch", { name: "Notes" }));
const button = (name: string) => screen.getByRole("button", { name });

/** Whether a look chosen now reaches the source. */
async function stillSyncs(f: Awaited<ReturnType<typeof show>>["f"]) {
  const before = f.of("POST", LOOK).length;
  setLook({ appearance: "dark" });
  await act(() => vi.advanceTimersByTimeAsync(1500));
  return f.of("POST", LOOK).length > before;
}

it("closing the question leaves that category off and the others syncing", async () => {
  const { f } = await show();
  await pressNotes();
  // The others sync also while the question is open.
  expect(await stillSyncs(f)).toBe(true);
  await press(button("Close"));
  expect([on("Sync this browser's settings"), on("Appearance"), on("Notes")]).toEqual(["true", "true", "false"]);
  setLook({ appearance: "auto" });
  expect(await stillSyncs(f)).toBe(true);
  expect(f.of("POST", NOTES)).toHaveLength(0);
});

it("a source that is away leaves everything as it was, and says so", async () => {
  const { f, read } = await show();
  read.mockImplementationOnce(() => ({ status: 500, body: { error: { kind: "internal", message: "away" } } }));
  await pressNotes();
  expect(screen.getByRole("alert").textContent).toBeTruthy();
  expect([on("Sync this browser's settings"), on("Notes")]).toEqual(["true", "false"]);
  expect(await stillSyncs(f)).toBe(true);
});

it("closing after an answer that did not get through leaves the others syncing", async () => {
  const { f, merge } = await show();
  await pressNotes();
  merge.mockImplementationOnce(() => ({ status: 500, body: { error: { kind: "internal", message: "away" } } }));
  await press(button("Use synced settings"));
  expect(screen.getByRole("alert").textContent).toBeTruthy();
  await press(button("Close"));
  expect([on("Sync this browser's settings"), on("Notes")]).toEqual(["true", "false"]);
  expect(await stillSyncs(f)).toBe(true);
  expect(notesStartPref.get()).toBe("owner");
});

it.each([
  ["Use synced settings", "level"],
  ["Use this browser's", "owner"],
])("%s answers for that category", async (answer, start) => {
  const { f, merge, say } = await show();
  if (start === "owner") merge.mockImplementation(() => ({ body: { settings: {} } }));
  await pressNotes();
  await press(button(answer));
  expect(notesStartPref.get()).toBe(start);
  expect([on("Appearance"), on("Notes")]).toEqual(["true", "true"]);
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(say).toHaveBeenCalledTimes(1);
  expect(await stillSyncs(f)).toBe(true);
});

it("turns it on without a question when the source has the same", async () => {
  const { f } = await show("owner");
  await pressNotes();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(on("Notes")).toBe("true");
  expect(f.of("POST", NOTES)).toHaveLength(1);
});

it("stays chosen while this browser is signed out of the source", async () => {
  await show();
  act(() => setSyncChoice({ ...SYNC_OFF, on: true, joined: true, through: "https://work.example", categories: ["appearance"] }));
  await pressNotes();
  expect([on("Sync this browser's settings"), on("Notes")]).toEqual(["true", "true"]);
  expect(screen.queryByRole("dialog")).toBeNull();
});

const away = () => ({ status: 500, body: { error: { kind: "internal", message: "away" } } });

/** An answer for Appearance waits because its source was away as it was given, and the page has been loaded again. */
async function answerWaits() {
  const s = await show();
  s.look.mockImplementation(away);
  await act(() => join(s.client, s.client, "theirs").catch(() => undefined));
  return s;
}

it("asks for a category once the waiting answer is settled", async () => {
  const { f, look } = await answerWaits();
  await pressNotes();
  expect(on("Notes")).toBe("true");
  expect(screen.queryByRole("dialog")).toBeNull();
  look.mockImplementation(() => ({ body: { settings: {} } }));
  await act(async () => {
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(0);
  });
  expect(screen.getByRole("dialog", { name: "Which settings?" })).toBeTruthy();
  expect(f.of("POST", NOTES)).toHaveLength(0);
  await press(button("Use synced settings"));
  expect(notesStartPref.get()).toBe("level");
  expect([on("Notes"), screen.queryByRole("dialog")]).toEqual(["true", null]);
});

it("asks nothing for a category turned off again while the answer waited", async () => {
  const { look } = await answerWaits();
  await pressNotes();
  await pressNotes();
  expect(on("Notes")).toBe("false");
  look.mockImplementation(() => ({ body: { settings: {} } }));
  await act(async () => {
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(0);
  });
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("queues Notes when signed out while the Appearance answer waits", async () => {
  const { client, look } = await show();
  look.mockImplementation(away);
  const state = renderHook(useSyncChoice);
  await act(() => join(client, client, "theirs", undefined, undefined, "https://work.example").catch(() => undefined));
  await pressNotes();
  expect(state.result.current.later).toEqual(["notes"]);
});
