import { describe, expect, it } from "vitest";
import { isCharacterKey, matches, parseCombo, type KeyEventLike } from "./combo.ts";
import { helpRows, KEY_LIST } from "./list.ts";
import { actionsFor } from "./registry.ts";

const ev = (key: string, mods: Partial<Omit<KeyEventLike, "key">> = {}): KeyEventLike => ({
  key,
  ctrlKey: false,
  metaKey: false,
  shiftKey: false,
  altKey: false,
  ...mods,
});
const free = { singleKeys: true, typing: false };

describe("combos", () => {
  it.each([
    ["j", { key: "j", ctrl: false, shift: false, alt: false }],
    ["shift L", { key: "l", ctrl: false, shift: true, alt: false }],
    ["ctrl K", { key: "k", ctrl: true, shift: false, alt: false }],
    ["ctrl enter", { key: "Enter", ctrl: true, shift: false, alt: false }],
    ["esc", { key: "Escape", ctrl: false, shift: false, alt: false }],
    ["↓", { key: "ArrowDown", ctrl: false, shift: false, alt: false }],
    ["pgdn", { key: "PageDown", ctrl: false, shift: false, alt: false }],
  ])("parses %s", (text, want) => {
    expect(parseCombo(text)).toEqual(want);
  });

  it("matches ctrl and Cmd alike, and shift only when asked", () => {
    expect(matches(ev("k", { ctrlKey: true }), parseCombo("ctrl K"))).toBe(true);
    expect(matches(ev("k", { metaKey: true }), parseCombo("ctrl K"))).toBe(true);
    expect(matches(ev("k"), parseCombo("ctrl K"))).toBe(false);
    expect(matches(ev("L", { shiftKey: true }), parseCombo("shift L"))).toBe(true);
    expect(matches(ev("l"), parseCombo("shift L"))).toBe(false);
    expect(matches(ev("L", { shiftKey: true }), parseCombo("l"))).toBe(false);
    // ? and * need shift on most keyboards; the combo doesn't say so.
    expect(matches(ev("?", { shiftKey: true }), parseCombo("?"))).toBe(true);
  });

  it("knows character keys", () => {
    expect(isCharacterKey(parseCombo("j"))).toBe(true);
    expect(isCharacterKey(parseCombo("shift L"))).toBe(true);
    expect(isCharacterKey(parseCombo("ctrl K"))).toBe(false);
    expect(isCharacterKey(parseCombo("esc"))).toBe(false);
    expect(isCharacterKey(parseCombo("space"))).toBe(false);
  });
});

describe("actionsFor", () => {
  it("finds every action of a key, in list order", () => {
    expect(actionsFor(ev("j"), free)).toEqual(["list-next", "artifact-next"]);
    expect(actionsFor(ev("/"), free)).toEqual(["search"]);
    expect(actionsFor(ev("k", { ctrlKey: true }), free)).toEqual(["search"]);
    expect(actionsFor(ev("7"), free)).toEqual(["pick"]);
    expect(actionsFor(ev("x"), free)).toEqual(["export"]);
  });

  it("turns character keys off with the single-key switch, keeping the rest", () => {
    const off = { singleKeys: false, typing: false };
    expect(actionsFor(ev("j"), off)).toEqual([]);
    expect(actionsFor(ev("ArrowDown"), off)).toEqual(["list-next"]);
    expect(actionsFor(ev("k", { ctrlKey: true }), off)).toEqual(["search"]);
  });

  it("leaves typing alone in a text field", () => {
    const typing = { singleKeys: true, typing: true };
    expect(actionsFor(ev("j"), typing)).toEqual([]);
    expect(actionsFor(ev("ArrowDown"), typing)).toEqual([]);
    expect(actionsFor(ev("z", { ctrlKey: true }), typing)).toEqual([]);
    expect(actionsFor(ev("Escape"), typing)).toEqual(["back"]);
    expect(actionsFor(ev("k", { ctrlKey: true }), typing)).toEqual(["search"]);
    expect(actionsFor(ev("Enter", { ctrlKey: true }), typing)).toEqual(["send-note"]);
  });
});

describe("the ? list", () => {
  it("lists each group once, rows in order, shared rows once", () => {
    const rows = helpRows();
    expect(rows.map((g) => g.group)).toEqual(["Anywhere", "Library", "Reading", "When an agent asks"]);
    const lib = rows.find((g) => g.group === "Library")!.rows;
    expect(lib[0]).toEqual({ group: "Library", keys: ["↑", "↓"], label: "Move in the list (also j k)" });
    expect(lib.filter((r) => r.label === "First or last")).toHaveLength(1);
  });

  it("has unique ids", () => {
    const ids = KEY_LIST.map((k) => k.id);
    expect(new Set(ids).size).toBe(ids.length);
  });
});
