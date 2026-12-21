/** What a screen gives the keys: an action's name and what runs for it. */
import type { KeyId } from "@cadenza/keys";

/** Runs an action; return false to let the next match (or the browser) have the key. */
type KeyHandler = (e: KeyboardEvent) => boolean | void;
export type KeyHandlers = Partial<Record<KeyId, KeyHandler>>;
