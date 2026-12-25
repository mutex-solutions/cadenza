import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { notesStartPref, notesVimPref } from "../../../app/notePrefs.ts";
import { singleKeysPref } from "../../../app/prefs.ts";
import { KeyboardSection } from "../KeyboardSection.tsx";
import { NotesSection } from "../NotesSection.tsx";

afterEach(() => {
  singleKeysPref.set(true);
  notesVimPref.set(false);
  notesStartPref.set("level");
});

describe("Settings → Keyboard", () => {
  it("turns single-key shortcuts off and on", () => {
    render(<KeyboardSection />);
    const sw = screen.getByRole("switch", { name: "Single-key shortcuts" });
    expect(sw.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(sw);
    expect(singleKeysPref.get()).toBe(false);
    expect(sw.getAttribute("aria-checked")).toBe("false");
    expect(screen.getByRole("button", { name: "All keys" })).toBeTruthy();
  });
});

it("Settings → Keyboard turns Vim keys in the editor on, off by default", () => {
  render(<KeyboardSection />);
  const sw = screen.getByRole("switch", { name: "Vim keys in the editor" });
  expect(sw.getAttribute("aria-checked")).toBe("false");
  fireEvent.click(sw);
  expect(notesVimPref.get()).toBe(true);
  expect(localStorage.getItem("cadenza.notes.vim")).toBe("1");
});

it("Settings → Notes chooses how new notes start: Follow my access level, or Only you", () => {
  render(<NotesSection />);
  expect(screen.getByText("New notes start as")).toBeTruthy();
  expect(screen.getByRole("radio", { name: "Follow my access level" }).getAttribute("aria-checked")).toBe("true");
  fireEvent.click(screen.getByRole("radio", { name: "Only you" }));
  expect(notesStartPref.get()).toBe("owner");
  expect(screen.getByRole("radio", { name: "Only you" }).getAttribute("aria-checked")).toBe("true");
});
