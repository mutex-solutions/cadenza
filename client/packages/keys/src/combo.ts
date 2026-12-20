/** A key combination as written in the key list: "j", "shift L", "ctrl K", "ctrl enter", "pgdn". */
export interface Combo {
  /** KeyboardEvent.key, lower-cased for letters. */
  key: string;
  /** Ctrl, or Cmd on a Mac. */
  ctrl: boolean;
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
  home: "Home",
  end: "End",
  pgup: "PageUp",
  pgdn: "PageDown",
  "↑": "ArrowUp",
  "↓": "ArrowDown",
  "←": "ArrowLeft",
  "→": "ArrowRight",
};

export function parseCombo(text: string): Combo {
  const parts = text.trim().split(/\s+/);
  const last = parts.pop() ?? "";
  const mods = new Set(parts.map((p) => p.toLowerCase()));
  const named = NAMED[last.toLowerCase()] ?? NAMED[last];
  const key = named ?? (last.length === 1 ? last.toLowerCase() : last);
  return { key, ctrl: mods.has("ctrl"), shift: mods.has("shift"), alt: mods.has("alt") };
}

// Characters typed with shift on most layouts: their event already says shift.
const SHIFTED = new Set(["?", "*", "!", "@", "#", "$", "%", "^", "&", "(", ")", "_", "+", "{", "}", "|", ":", '"', "<", ">", "~"]);

/** True when the event is this combo. Ctrl also matches Cmd, so ctrl K works on a Mac. */
export function matches(e: KeyEventLike, c: Combo): boolean {
  const key = e.key.length === 1 ? e.key.toLowerCase() : e.key;
  if (key !== c.key) return false;
  if ((e.ctrlKey || e.metaKey) !== c.ctrl || e.altKey !== c.alt) return false;
  return SHIFTED.has(c.key) || e.shiftKey === c.shift;
}

/**
 * True for a single-character shortcut (no ctrl or alt): the ones Settings → Keyboard can turn off (WCAG 2.1.4)
 * and a text field keeps for typing.
 */
export function isCharacterKey(c: Combo): boolean {
  return c.key.length === 1 && c.key !== " " && !c.ctrl && !c.alt;
}
