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

it("Settings → Notes: a new note is Only you until you choose that agents see the title", () => {
  render(<NotesSection />);
  expect(screen.getByText("New notes")).toBeTruthy();
  const [only, title] = [screen.getByRole("radio", { name: /^Only you/ }), screen.getByRole("radio", { name: /^Agents see the title/ })];
  // The person, and the person with an agent.
  expect(only.querySelector("path")?.getAttribute("d")).toContain("M4 21a8");
  expect(title.querySelector("path")?.getAttribute("d")).toContain("M1.25 20");
  expect(only.getAttribute("aria-checked")).toBe("true");
  fireEvent.click(title);
  expect(notesStartPref.get()).toBe("level");
  expect(title.getAttribute("aria-checked")).toBe("true");
  fireEvent.click(only);
  expect(notesStartPref.get()).toBe("owner");
});
