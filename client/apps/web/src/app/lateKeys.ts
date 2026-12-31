/**
 * What the keys need and the first screen doesn't: the key list with its matcher, what the app's own keys and the library list's do,
 * and landing focus after a jump. A pressed row is held still from then on too.
 */
import "./rowPress.ts";
// And what is typed while a note opens goes into it.
import "../features/artifact/note/typedAhead.ts";
import { createMatcher, type KeyId } from "@cadenza/keys";
import { composing } from "@cadenza/ui-web";
import { insidePopup } from "./fieldKeys.ts";
import { singleKeysPref } from "./prefs.ts";
import { modalOpen, typingIn } from "./keyTarget.ts";
export { rowKeys } from "../features/library/rowKeys.ts";
export { starRow } from "../features/library/starRow.ts";
export { watchRows } from "../features/library/watchRows.ts";
export { shellKeys } from "./shell/shellKeys.ts";
export { awaitField, cancelField, runKept } from "./fieldKeys.ts";

/** Arrows in a group of native radio buttons choose the next one. */
function choosing(e: KeyboardEvent): boolean {
  return e.key.startsWith("Arrow") && e.target instanceof HTMLInputElement && e.target.type === "radio";
}

export function createKeys(press: (ids: readonly KeyId[], e: KeyboardEvent) => boolean) {
  const matcher = createMatcher();
  return {
    reset: matcher.reset,
    take(e: KeyboardEvent, replay = false) {
      if (composing(e) || insidePopup(e.target) || choosing(e) || modalOpen()) return matcher.reset();
      const { ids, taken } = matcher.press(e, { singleKeys: singleKeysPref.get(), typing: typingIn(e.target) }, e.timeStamp);
      // A card may have appeared since the key was pressed. Only live keys can answer it.
      const actions = replay ? ids.filter((id) => id !== "approve" && id !== "deny" && id !== "queue" && id !== "send-note") : ids;
      if (taken) return e.preventDefault();
      if (!press(actions, e)) return;
      e.preventDefault();
      return replay && actions.some((id) => ["search", "commands", "comment", "request"].includes(id));
    },
  };
}
