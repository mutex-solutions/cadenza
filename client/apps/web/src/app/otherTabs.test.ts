// An open tab follows the settings another tab chose.
import type { Client } from "@cadenza/app-transport";
import { beforeEach, expect, it, vi } from "vitest";
import { currentLook, setLook } from "../theme/look.ts";
import { notesStartPref } from "./notePrefs.ts";
import { textSizePref } from "./prefs.ts";
import { setSyncChoice, startSettingsSync } from "./settingsSync.ts";

/** Writes as another tab does: the stored value changes, and this tab gets the browser's storage event. */
function fromAnotherTab(key: string, value: string): void {
  const oldValue = localStorage.getItem(key);
  localStorage.setItem(key, value);
  window.dispatchEvent(new StorageEvent("storage", { key, oldValue, newValue: value, storageArea: localStorage }));
}

beforeEach(() => {
  notesStartPref.set("level");
  setLook({ appearance: "auto" });
});

it("starts a new note as Only you once another tab chose that", () => {
  fromAnotherTab(notesStartPref.key, "owner");
  expect(notesStartPref.get()).toBe("owner");
});

it("keeps the appearance another tab chose when this tab changes the font", () => {
  fromAnotherTab("cadenza.look", JSON.stringify({ ...currentLook(), appearance: "dark" }));
  setLook({ font: currentLook().font });
  expect((JSON.parse(localStorage.getItem("cadenza.look") ?? "{}") as { appearance?: string }).appearance).toBe("dark");
});

it("sends no settings after another tab turned settings sync off", async () => {
  setSyncChoice({ on: true, joined: true, through: "", categories: ["appearance"] });
  fromAnotherTab("cadenza.settings-sync", JSON.stringify({ on: false, joined: false, through: "", categories: ["appearance"] }));
  const call = vi.fn(() => Promise.resolve({ settings: {} }));
  const stop = startSettingsSync({ call } as unknown as Client, {
    subscribe: () => () => undefined,
    getState: () => ({ sources: [] }),
    scope: () => undefined,
  });
  for (let i = 0; i < 5; i++) await Promise.resolve();
  stop();
  expect(call).not.toHaveBeenCalled();
});

it("applies text size to the page and restores the default on removal", () => {
  fromAnotherTab(textSizePref.key, "l");
  expect(document.documentElement.dataset.textSize).toBe("l");
  localStorage.removeItem(textSizePref.key);
  window.dispatchEvent(new StorageEvent("storage", { key: textSizePref.key, storageArea: localStorage }));
  expect(document.documentElement.dataset.textSize).toBeUndefined();
});

it("takes over note settings without dating them as new local edits", () => {
  setSyncChoice({ on: false, joined: false, through: "", categories: ["notes"] });
  const key = "cadenza.settings-sync.notes";
  const stop = startSettingsSync({} as Client, {
    subscribe: () => () => undefined,
    getState: () => ({ sources: [] }),
    scope: () => undefined,
  });
  try {
    localStorage.setItem(key, '{"notes_start":42}');
    fromAnotherTab(notesStartPref.key, "owner");
    expect(notesStartPref.get()).toBe("owner");
    expect(localStorage.getItem(key)).toBe('{"notes_start":42}');
  } finally {
    stop();
  }
});
