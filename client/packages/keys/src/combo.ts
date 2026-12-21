/** A key combination as written in the key list: "j", "shift L", "ctrl K", "control D", "ctrl enter", "pgdn". */
export interface Combo {
  /** KeyboardEvent.key, lower-cased for letters. */
  key: string;
  /** Ctrl, or Cmd on a Mac. */
  ctrl: boolean;
  /** The Control key itself, never Cmd: vim's ctrl d and ctrl u, which Cmd keeps for the browser. */
  control: boolean;
  shift: boolean;
  alt: boolean;
}

/** What a keydown carries that matters here; a DOM KeyboardEvent fits. */
export interface KeyEventLike {
  key: string;
  ctrlKey: boolean;
  metaKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
}

const NAMED: Record<string, string> = {
  enter: "Enter",
  esc: "Escape",
  space: " ",
  tab: "Tab",
  backspace: "Backspace",
  home: "Home",
  end: "End",
  pgup: "PageUp",
  pgdn: "PageDown",
  "↑": "ArrowUp",
  "↓": "ArrowDown",
  "←": "ArrowLeft",
  "→": "ArrowRight",
};

/** @internal Exported for its tests. */
export function parseCombo(text: string): Combo {
  const parts = text.trim().split(/\s+/);
  const last = parts.pop() ?? "";
  const mods = new Set(parts.map((p) => p.toLowerCase()));
  const named = NAMED[last.toLowerCase()] ?? NAMED[last];
  const key = named ?? (last.length === 1 ? last.toLowerCase() : last);
  return { key, ctrl: mods.has("ctrl"), control: mods.has("control"), shift: mods.has("shift"), alt: mods.has("alt") };
}

/** Keys pressed one after the other, written "g then i". One combo is a sequence of one. */
export function parseSequence(text: string): Combo[] {
  return text.split(" then ").map(parseCombo);
}

/** How a combo or sequence reads in the `?` list: "g then i" is "g i", "control D" is "ctrl D". */
export function showKeys(text: string): string {
  return text.replaceAll(" then ", " ").replace(/\bcontrol\b/g, "ctrl");
}

// Characters typed with shift on most layouts: their event already says shift.
const SHIFTED = new Set(["?", "*", "!", "@", "#", "$", "%", "^", "&", "(", ")", "_", "+", "{", "}", "|", ":", '"', "<", ">", "~"]);

/** True when the event is this combo. Ctrl also matches Cmd, so ctrl K works on a Mac. */
export function matches(e: KeyEventLike, c: Combo): boolean {
  const key = e.key.length === 1 ? e.key.toLowerCase() : e.key;
  if (key !== c.key) return false;
  if (c.control ? !e.ctrlKey || e.metaKey : (e.ctrlKey || e.metaKey) !== c.ctrl) return false;
  if (e.altKey !== c.alt) return false;
  return SHIFTED.has(c.key) || e.shiftKey === c.shift;
}

/**
 * True for a single-character shortcut (no ctrl or alt): the ones Settings → Keyboard can turn off (WCAG 2.1.4)
 * and a text field keeps for typing.
 *
 * @internal Exported for its tests.
 */
export function isCharacterKey(c: Combo): boolean {
  return c.key.length === 1 && c.key !== " " && !c.ctrl && !c.control && !c.alt;
}

/** A vim key: a character key, a sequence of them, or the Control key with a letter. Off with the switch. */
export function isVimKey(seq: readonly Combo[]): boolean {
  return seq.length > 1 || seq.some((c) => isCharacterKey(c) || c.control);
}
