import { beforeEach, expect, it, vi } from "vitest";

/** The module as a page load finds it, with what this browser kept. */
async function load(kept: Record<string, string>) {
  localStorage.clear();
  for (const [k, v] of Object.entries(kept)) localStorage.setItem(k, v);
  vi.resetModules();
  return import("./notePrefs.ts");
}
const STAMPS = "cadenza.settings-sync.notes";
const START = "cadenza.notes.start";
beforeEach(() => localStorage.clear());

it("starts new notes as Only you for whoever never chose", async () => {
  for (const kept of [{}, { [STAMPS]: "{}" }, { [STAMPS]: '{"notes_start":0}' }, { [STAMPS]: "not json" }]) {
    const { notesStartPref, newNoteAudience } = await load(kept as unknown as Record<string, string>);
    expect(notesStartPref.get()).toBe("owner");
    expect(newNoteAudience()).toEqual({ rule: "owner", hidden: true });
  }
});

it("keeps what somebody chose before, here or on another device", async () => {
  expect((await load({ [START]: "owner" })).notesStartPref.get()).toBe("owner");
  for (const kept of [{ [START]: "level" }, { [STAMPS]: '{"notes_start":5}' }]) {
    const { notesStartPref, newNoteAudience } = await load(kept as unknown as Record<string, string>);
    expect(notesStartPref.get()).toBe("level");
    expect(newNoteAudience()).toEqual({ rule: "follow", hidden: false });
  }
});

it("writes a synced choice of the default down, so that its stamp alone is not taken for the old default", async () => {
  const { keepNotesStart } = await load({});
  keepNotesStart({ notes_start: 0 });
  expect(localStorage.getItem(START)).toBeNull();
  keepNotesStart({ notes_start: 7 });
  expect(localStorage.getItem(START)).toBe("owner");
});
