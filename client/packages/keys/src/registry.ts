import { isVimKey, matches, parseSequence, type Combo, type KeyEventLike } from "./combo.ts";
import { KEYS, type KeyId } from "./list.ts";

/** One way to run an action: one combo, or a few pressed one after the other. */
export interface KeyBinding {
  id: KeyId;
  keys: Combo[];
}

const BINDINGS: readonly KeyBinding[] = (Object.keys(KEYS) as KeyId[]).flatMap((id) =>
  KEYS[id].map((c) => ({ id, keys: parseSequence(c) })),
);

interface MatchOptions {
  /** Settings → Keyboard: single-key (vim) shortcuts on (the default) or off. */
  singleKeys: boolean;
  /** Focus is in a text field or editor: character keys are for typing. */
  typing: boolean;
}

/** Keys a text field keeps for itself even with a modifier. */
const FIELD_KEYS = new Set(["z", "Enter", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "Home", "End", "PageUp", "PageDown", " "]);

function allowed(b: KeyBinding, o: MatchOptions): boolean {
  if (isVimKey(b.keys)) return o.singleKeys && !o.typing;
  if (!o.typing) return true;
  const c = b.keys[0] as Combo;
  // In a field: Escape and ctrl combos that aren't editing keys (ctrl K, ctrl enter sends).
  if (c.key === "Escape") return true;
  if (c.ctrl && c.key === "Enter") return true;
  return c.ctrl && !FIELD_KEYS.has(c.key);
}

function unique(ids: KeyId[]): KeyId[] {
  return [...new Set(ids)];
}

/**
 * The actions one keydown asks for, in key-list order. Several can match (j is "next in the list" and "scroll");
 * the app runs the first one that has a handler where focus is. Sequences (g then i) need a matcher.
 *
 * @internal Exported for its tests.
 */
export function actionsFor(e: KeyEventLike, o: MatchOptions, bindings: readonly KeyBinding[] = BINDINGS): KeyId[] {
  return unique(bindings.filter((b) => b.keys.length === 1 && matches(e, b.keys[0] as Combo) && allowed(b, o)).map((b) => b.id));
}

/** What a keydown came to. */
interface Pressed {
  /** The actions it asks for, in key-list order. */
  ids: KeyId[];
  /** It started or cancelled a sequence: the key is used up even though nothing ran. */
  taken: boolean;
}

export interface Matcher {
  /** `now` is in milliseconds; a sequence waits `SEQUENCE_WAIT` for its next key. */
  press(e: KeyEventLike, o: MatchOptions, now: number): Pressed;
  /** Forgets a started sequence (a dialog opened, focus went to a field). */
  reset(): void;
}

/** @internal Exported for its tests. */
export const SEQUENCE_WAIT = 1500;

const MODIFIERS = new Set(["Shift", "Control", "Alt", "Meta", "AltGraph", "CapsLock"]);

/** Follows keydowns one after the other, so "g then i" works next to plain keys. */
export function createMatcher(bindings: readonly KeyBinding[] = BINDINGS): Matcher {
  let waiting: { id: KeyId; rest: Combo[] }[] = [];
  let until = 0;
  return {
    press(e, o, now) {
      if (MODIFIERS.has(e.key)) return { ids: [], taken: false };
      const live = now <= until ? waiting : [];
      waiting = [];
      if (live.length) {
        if (e.key === "Escape") return { ids: [], taken: true };
        const next = live.filter((w) => matches(e, w.rest[0] as Combo)).map((w) => ({ id: w.id, rest: w.rest.slice(1) }));
        const done = next.filter((w) => !w.rest.length);
        if (done.length) return { ids: unique(done.map((w) => w.id)), taken: false };
        if (next.length) {
          waiting = next;
          until = now + SEQUENCE_WAIT;
          return { ids: [], taken: true };
        }
      }
      const starts = bindings.filter((b) => b.keys.length > 1 && allowed(b, o) && matches(e, b.keys[0] as Combo));
      if (starts.length) {
        waiting = starts.map((b) => ({ id: b.id, rest: b.keys.slice(1) }));
        until = now + SEQUENCE_WAIT;
        return { ids: [], taken: true };
      }
      return { ids: actionsFor(e, o, bindings), taken: false };
    },
    reset() {
      waiting = [];
    },
  };
}
