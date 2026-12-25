import { describe, expect, it } from "vitest";
import { isCharacterKey, isVimKey, matches, parseCombo, parseSequence, showKeys, type KeyEventLike } from "./combo.ts";
import { KEYS } from "./list.ts";
import { actionsFor, createMatcher, SEQUENCE_WAIT } from "./registry.ts";
import { commands, helpOf, helpRows, WORDS, type KeyWords } from "./sheet.ts";

const ev = (key: string, mods: Partial<Omit<KeyEventLike, "key">> = {}): KeyEventLike => ({
  key,
  ctrlKey: false,
  metaKey: false,
  shiftKey: false,
  altKey: false,
  ...mods,
});
const free = { singleKeys: true, typing: false };
const off = { singleKeys: false, typing: false };
const typing = { singleKeys: true, typing: true };
const plain = { ctrl: false, control: false, shift: false, alt: false };

describe("combos", () => {
  it.each([
    ["j", { ...plain, key: "j" }],
    ["shift L", { ...plain, key: "l", shift: true }],
    ["ctrl K", { ...plain, key: "k", ctrl: true }],
    ["control D", { ...plain, key: "d", control: true }],
    ["ctrl enter", { ...plain, key: "Enter", ctrl: true }],
    ["esc", { ...plain, key: "Escape" }],
    ["backspace", { ...plain, key: "Backspace" }],
    ["↓", { ...plain, key: "ArrowDown" }],
    ["pgdn", { ...plain, key: "PageDown" }],
  ])("parses %s", (text, want) => {
    expect(parseCombo(text)).toEqual(want);
  });

  it("parses keys pressed one after the other", () => {
    expect(parseSequence("g then i")).toEqual([parseCombo("g"), parseCombo("i")]);
    expect(parseSequence("] then ]")).toHaveLength(2);
    expect(parseSequence("ctrl K")).toEqual([parseCombo("ctrl K")]);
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
    expect(matches(ev(":", { shiftKey: true }), parseCombo(":"))).toBe(true);
  });

  it("keeps Cmd D and Cmd U for the browser: control is the Control key only", () => {
    expect(matches(ev("d", { ctrlKey: true }), parseCombo("control D"))).toBe(true);
    expect(matches(ev("d", { metaKey: true }), parseCombo("control D"))).toBe(false);
    expect(matches(ev("d", { ctrlKey: true, metaKey: true }), parseCombo("control D"))).toBe(false);
    expect(matches(ev("d"), parseCombo("control D"))).toBe(false);
    expect(matches(ev("d", { ctrlKey: true }), parseCombo("d"))).toBe(false);
  });

  it("knows character keys and vim keys", () => {
    expect(isCharacterKey(parseCombo("j"))).toBe(true);
    expect(isCharacterKey(parseCombo("shift L"))).toBe(true);
    expect(isCharacterKey(parseCombo("ctrl K"))).toBe(false);
    expect(isCharacterKey(parseCombo("control D"))).toBe(false);
    expect(isCharacterKey(parseCombo("esc"))).toBe(false);
    expect(isCharacterKey(parseCombo("space"))).toBe(false);
    expect(isVimKey(parseSequence("j"))).toBe(true);
    expect(isVimKey(parseSequence("g then g"))).toBe(true);
    expect(isVimKey(parseSequence("control U"))).toBe(true);
    expect(isVimKey(parseSequence("ctrl K"))).toBe(false);
    expect(isVimKey(parseSequence("backspace"))).toBe(false);
    expect(isVimKey(parseSequence("↓"))).toBe(false);
  });

  it("shows keys the way the list reads", () => {
    expect(showKeys("g then i")).toBe("g i");
    expect(showKeys("control D")).toBe("ctrl D");
    expect(showKeys("shift G")).toBe("shift G");
    expect(showKeys("] then ]")).toBe("] ]");
  });
});

describe("actionsFor", () => {
  it("finds every action of a key, in list order", () => {
    expect(actionsFor(ev("j"), free)).toEqual(["list-next", "scroll-down"]);
    expect(actionsFor(ev("k"), free)).toEqual(["list-prev", "scroll-up"]);
    expect(actionsFor(ev("/"), free)).toEqual(["search"]);
    expect(actionsFor(ev("k", { ctrlKey: true }), free)).toEqual(["search"]);
    expect(actionsFor(ev("7"), free)).toEqual(["pick"]);
    expect(actionsFor(ev("x"), free)).toEqual(["export"]);
    expect(actionsFor(ev("d", { ctrlKey: true }), free)).toEqual(["list-page-down", "scroll-half-down"]);
    expect(actionsFor(ev("G", { shiftKey: true }), free)).toEqual(["list-last", "scroll-bottom"]);
  });

  it.each([
    ["s", {}, "star"],
    ["*", { shiftKey: true }, "star"],
    ["S", { shiftKey: true }, "share"],
    ["w", {}, "who-can-read"],
    ["W", { shiftKey: true }, "width"],
    ["c", {}, "comment"],
    ["a", {}, "approve"],
    ["n", {}, "deny"],
    ["r", {}, "request"],
    ["v", {}, "versions"],
    ["h", {}, "round-prev"],
    ["l", {}, "round-next"],
    ["y", {}, "copy-link"],
    ["o", {}, "open"],
    ["Enter", {}, "open"],
    ["u", {}, "go-back"],
    ["Backspace", {}, "go-back"],
    [":", { shiftKey: true }, "commands"],
    ["?", { shiftKey: true }, "help"],
    ["Escape", {}, "back"],
    ["J", { shiftKey: true }, "section-next"],
    ["K", { shiftKey: true }, "section-prev"],
    ["H", { shiftKey: true }, "sidebar-focus"],
    ["L", { shiftKey: true }, "sidebar-toggle"],
  ] as const)("%s runs %s", (key, mods, id) => {
    expect(actionsFor(ev(key, mods), free)).toEqual([id]);
  });

  it("turns vim keys off with the single-key switch, keeping the simple ones", () => {
    for (const key of ["j", "k", "s", "c", "a", "o", "u", "v", "h", "l", "y", "/", "?", ":", "g", "]"]) {
      expect(actionsFor(ev(key), off)).toEqual([]);
    }
    expect(actionsFor(ev("S", { shiftKey: true }), off)).toEqual([]);
    expect(actionsFor(ev("d", { ctrlKey: true }), off)).toEqual([]);
    expect(actionsFor(ev("u", { ctrlKey: true }), off)).toEqual([]);
    expect(actionsFor(ev("ArrowDown"), off)).toEqual(["list-next"]);
    expect(actionsFor(ev("ArrowUp"), off)).toEqual(["list-prev"]);
    expect(actionsFor(ev("Home"), off)).toEqual(["list-first"]);
    expect(actionsFor(ev("End"), off)).toEqual(["list-last"]);
    expect(actionsFor(ev("PageDown"), off)).toEqual(["list-page-down"]);
    expect(actionsFor(ev("PageUp"), off)).toEqual(["list-page-up"]);
    expect(actionsFor(ev("Enter"), off)).toEqual(["open"]);
    expect(actionsFor(ev("Backspace"), off)).toEqual(["go-back"]);
    expect(actionsFor(ev("Escape"), off)).toEqual(["back"]);
    expect(actionsFor(ev("k", { ctrlKey: true }), off)).toEqual(["search"]);
    expect(actionsFor(ev(";", { ctrlKey: true }), off)).toEqual(["commands"]);
    expect(actionsFor(ev("z", { ctrlKey: true }), off)).toEqual(["undo"]);
  });

  it("leaves typing alone in a text field", () => {
    for (const key of ["j", "s", "c", "g", "u", "o", "Backspace", "ArrowDown", "Enter", "Home"]) {
      expect(actionsFor(ev(key), typing)).toEqual([]);
    }
    expect(actionsFor(ev("z", { ctrlKey: true }), typing)).toEqual([]);
    expect(actionsFor(ev("d", { ctrlKey: true }), typing)).toEqual([]);
    expect(actionsFor(ev("u", { ctrlKey: true }), typing)).toEqual([]);
    expect(actionsFor(ev("Escape"), typing)).toEqual(["back"]);
    expect(actionsFor(ev("k", { ctrlKey: true }), typing)).toEqual(["search"]);
    expect(actionsFor(ev("Enter", { ctrlKey: true }), typing)).toEqual(["send-note"]);
  });
});

describe("sequences", () => {
  it("runs g then a letter, and nothing on the g itself", () => {
    const m = createMatcher();
    expect(m.press(ev("g"), free, 0)).toEqual({ ids: [], taken: true });
    expect(m.press(ev("i"), free, 100)).toEqual({ ids: ["go-inbox"], taken: false });
    // The sequence is over: i alone is "copy id".
    expect(m.press(ev("i"), free, 200)).toEqual({ ids: ["copy-id"], taken: false });
  });

  it.each([
    ["l", "go-library"],
    ["i", "go-inbox"],
    ["r", "go-recent"],
    ["h", "go-shared"],
    ["s", "settings"],
    ["c", "go-clients"],
    ["a", "go-admin"],
    ["n", "artifact-next"],
    ["p", "artifact-prev"],
  ] as const)("g %s runs %s", (key, id) => {
    const m = createMatcher();
    m.press(ev("g"), free, 0);
    expect(m.press(ev(key), free, 1).ids).toEqual([id]);
  });

  it("g g is the top of the list and of the artifact; G the bottom", () => {
    const m = createMatcher();
    m.press(ev("g"), free, 0);
    expect(m.press(ev("g"), free, 1).ids).toEqual(["list-first", "scroll-top"]);
    expect(m.press(ev("G", { shiftKey: true }), free, 2).ids).toEqual(["list-last", "scroll-bottom"]);
  });

  it("]] and [[ move by section", () => {
    const m = createMatcher();
    m.press(ev("]"), free, 0);
    expect(m.press(ev("]"), free, 1).ids).toEqual(["section-next"]);
    m.press(ev("["), free, 2);
    expect(m.press(ev("["), free, 3).ids).toEqual(["section-prev"]);
  });

  it("holding shift between the keys doesn't break a sequence", () => {
    const m = createMatcher();
    m.press(ev("g"), free, 0);
    expect(m.press(ev("Shift", { shiftKey: true }), free, 1)).toEqual({ ids: [], taken: false });
    expect(m.press(ev("l"), free, 2).ids).toEqual(["go-library"]);
  });

  it("forgets the g after a while, on esc, on reset and on a key that doesn't follow", () => {
    const m = createMatcher();
    m.press(ev("g"), free, 0);
    expect(m.press(ev("l"), free, SEQUENCE_WAIT + 1).ids).toEqual(["round-next"]);

    m.press(ev("g"), free, 0);
    expect(m.press(ev("Escape"), free, 1)).toEqual({ ids: [], taken: true });
    expect(m.press(ev("l"), free, 2).ids).toEqual(["round-next"]);

    m.press(ev("g"), free, 0);
    m.reset();
    expect(m.press(ev("l"), free, 1).ids).toEqual(["round-next"]);

    m.press(ev("g"), free, 0);
    expect(m.press(ev("x"), free, 1).ids).toEqual(["export"]);
    expect(m.press(ev("l"), free, 2).ids).toEqual(["round-next"]);
  });

  it("never starts with the switch off or in a text field", () => {
    const m = createMatcher();
    expect(m.press(ev("g"), off, 0)).toEqual({ ids: [], taken: false });
    expect(m.press(ev("l"), off, 1).ids).toEqual([]);
    expect(m.press(ev("g"), typing, 2)).toEqual({ ids: [], taken: false });
    expect(m.press(ev("]"), typing, 3)).toEqual({ ids: [], taken: false });
  });

  it("no key is both an action and the start of a sequence", () => {
    const all: string[] = Object.values(KEYS).flat();
    const starts = new Set(all.filter((c) => c.includes(" then ")).map((c) => c.split(" then ")[0]));
    expect([...starts].sort()).toEqual(["[", "]", "g"]);
    for (const c of all) expect(starts.has(c)).toBe(false);
  });
});

describe("the ? list", () => {
  const rows = helpRows();
  const group = (name: string) => rows.find((g) => g.group === name)!.rows;

  it("groups the keys by screen", () => {
    expect(rows.map((g) => g.group)).toEqual([
      "Anywhere",
      "Go to",
      "Library and lists",
      "Artifact",
      "When an agent asks",
      "Settings, Clients and Admin",
      "Menus and dialogs",
    ]);
    for (const g of rows) expect(g.rows.length).toBeGreaterThan(0);
  });

  it("names the keys that move in the Filter menu, which is a column", () => {
    expect(group("Library and lists")).toContainEqual({ keys: ["f"], label: "Filters, then ↑ ↓" });
  });

  it("shares a row between actions that go together, first keys first", () => {
    expect(group("Library and lists")[0]).toEqual({ keys: ["j", "k", "↓", "↑"], label: "Move in the list" });
    expect(group("Library and lists").filter((r) => r.label === "First or last")).toEqual([
      { keys: ["g g", "shift G", "home", "end"], label: "First or last" },
    ]);
    expect(group("Artifact").find((r) => r.label === "Next or previous section")?.keys).toEqual(["] ]", "[ [", "shift J", "shift K"]);
    expect(group("Go to").find((r) => r.label === "Settings")?.keys).toEqual(["g s", ","]);
  });

  it("shows an action on every screen it works on", () => {
    expect(group("Library and lists").find((r) => r.label === "Star or unstar")?.keys).toEqual(["s", "*"]);
    expect(group("Artifact").find((r) => r.label === "Star or unstar")?.keys).toEqual(["s", "*"]);
    expect(group("Settings, Clients and Admin").find((r) => r.label === "Move between sections")?.keys).toEqual(["j", "k", "↓", "↑"]);
  });

  it("lists every key that runs something, read from its combos", () => {
    const words: Record<string, KeyWords> = WORDS;
    const shown = new Set(rows.flatMap((g) => g.rows.flatMap((r) => r.keys)));
    for (const [id, combos] of Object.entries(KEYS)) {
      const help = helpOf(words[id]!);
      expect(help.length, id).toBeGreaterThan(0);
      for (const h of help) {
        // Only 1–9 writes its keys out.
        if (h.keys) expect(id).toBe("pick");
        else for (const c of combos) expect(shown.has(showKeys(c)), `${id}: ${c}`).toBe(true);
      }
    }
  });

  it("an entry that is no action only explains keys something else handles, and is no command", () => {
    const explains = Object.entries<KeyWords>(WORDS).filter(([id]) => !(id in KEYS));
    expect(explains.map(([id]) => id)).toEqual(["areas", "scroll-page", "send", "menu-move", "menu-letter", "dialog-tab"]);
    for (const [id, w] of explains) {
      expect(w.command, id).toBeUndefined();
      for (const h of helpOf(w)) expect(h.keys?.length, id).toBeGreaterThan(0);
    }
  });

  it("with single keys off, shows only the keys that still work", () => {
    const simple = helpRows(false);
    const of = (name: string) => simple.find((g) => g.group === name)?.rows ?? [];
    expect(of("Anywhere").find((r) => r.label === "Find an artifact")?.keys).toEqual(["ctrl K"]);
    expect(of("Anywhere").find((r) => r.label.startsWith("Command bar"))?.keys).toEqual(["ctrl ;"]);
    expect(of("Anywhere").find((r) => r.label === "Back to where you were")?.keys).toEqual(["backspace"]);
    expect(of("Anywhere").some((r) => r.label === "This list")).toBe(false);
    expect(of("Library and lists").find((r) => r.label === "Move in the list")?.keys).toEqual(["↓", "↑"]);
    expect(of("Library and lists").find((r) => r.label === "First or last")?.keys).toEqual(["home", "end"]);
    expect(of("Library and lists").find((r) => r.label === "Open it")?.keys).toEqual(["enter"]);
    expect(of("Library and lists").some((r) => r.label === "Star or unstar")).toBe(false);
    // Every go-to key is a sequence: the group goes away, and the command bar still runs them.
    expect(simple.some((g) => g.group === "Go to")).toBe(false);
    expect(of("Artifact").map((r) => r.label)).toEqual(["A page down (shift space, pgup: up)"]);
    expect(of("When an agent asks").map((r) => r.keys)).toEqual([["enter"], ["ctrl enter"]]);
    // No vim key is left anywhere in the list.
    const vim = new Set(helpRows().flatMap((g) => g.rows.flatMap((r) => r.keys)));
    for (const k of simple.flatMap((g) => g.rows.flatMap((r) => r.keys))) vim.delete(k);
    for (const k of ["j", "k", "g g", "s", "shift S", "c", "a", "y", "v", "h", "l", "] ]", "ctrl D", "/", ":", "?", "u"]) {
      expect(vim.has(k), k).toBe(true);
    }
  });

  it("keeps the order of the key list, so the first key shown is the first that runs", () => {
    const order = Object.keys(WORDS).filter((id) => id in KEYS);
    expect(order).toEqual(Object.keys(KEYS));
  });
});

describe("the command bar", () => {
  it("lists actions by name with their keys", () => {
    const all = commands();
    expect(all.find((c) => c.id === "go-inbox")).toEqual({ id: "go-inbox", label: "Go to Needs you", keys: ["g i"] });
    expect(all.find((c) => c.id === "share")).toEqual({ id: "share", label: "Share", keys: ["shift S"] });
    expect(new Set(all.map((c) => c.label)).size).toBe(all.length);
    for (const c of all) expect(c.id in KEYS, c.id).toBe(true);
    // Moving and scrolling are keys, not commands.
    expect(all.some((c) => c.id === "list-next" || c.id === "scroll-down")).toBe(false);
  });

  it("with single keys off, keeps every action and shows only the keys that still work", () => {
    const simple = commands(false);
    expect(simple.map((c) => c.id)).toEqual(commands().map((c) => c.id));
    expect(simple.find((c) => c.id === "share")?.keys).toEqual([]);
    expect(simple.find((c) => c.id === "go-inbox")?.keys).toEqual([]);
    expect(simple.find((c) => c.id === "go-back")?.keys).toEqual(["backspace"]);
    expect(simple.find((c) => c.id === "undo")?.keys).toEqual(["ctrl Z"]);
  });
});
