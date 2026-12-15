import { isCharacterKey, matches, parseCombo, type Combo, type KeyEventLike } from "./combo.ts";
import { KEY_LIST, type KeyId } from "./list.ts";

/** One action's keys, parsed. */
export interface KeyBinding {
  id: KeyId;
  combos: Combo[];
}

export const BINDINGS: readonly KeyBinding[] = KEY_LIST.map((k) => ({ id: k.id, combos: k.combos.map(parseCombo) }));

export interface MatchOptions {
  /** Settings → Keyboard: single-character shortcuts on (the default) or off. */
  singleKeys: boolean;
  /** Focus is in a text field or editor: character keys are for typing. */
  typing: boolean;
}

/** Keys a text field keeps for itself even with a modifier. */
const FIELD_KEYS = new Set(["z", "Enter", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "Home", "End", "PageUp", "PageDown", " "]);

function allowed(c: Combo, o: MatchOptions): boolean {
  if (isCharacterKey(c)) return o.singleKeys && !o.typing;
  if (!o.typing) return true;
  // In a field: Escape and ctrl combos that aren't editing keys (ctrl K, ctrl enter sends).
  if (c.key === "Escape") return true;
  if (c.ctrl && c.key === "Enter") return true;
  return c.ctrl && !FIELD_KEYS.has(c.key);
}

/**
 * The actions a keydown asks for, in key-list order. Several can match (j is
 * "next in the list" and "next artifact"); the app runs the first one that
 * has a handler where focus is.
 */
export function actionsFor(e: KeyEventLike, o: MatchOptions, bindings: readonly KeyBinding[] = BINDINGS): KeyId[] {
  const out: KeyId[] = [];
  for (const b of bindings) if (b.combos.some((c) => matches(e, c) && allowed(c, o))) out.push(b.id);
  return out;
}
