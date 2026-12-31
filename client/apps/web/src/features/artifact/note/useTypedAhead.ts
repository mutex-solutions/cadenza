import { isGone } from "@cadenza/app-state";
import { useLayoutEffect, useRef, type RefObject } from "react";
import type { Paste } from "./pastedText.ts";
import { typedAhead, type TypedAhead } from "./typedAhead.ts";
import type { Note } from "./useNote.ts";

/** So long after a note couldn't be opened the first letter may still come. */
const TYPING_MS = 2_000;

/** Gives the editor the keyboard as soon as it stands, with what was typed until then. */
export function useTypedAhead(
  note: Note,
  vim: boolean,
  addFiles: (files: File[]) => void,
  paste: Paste,
): RefObject<TypedAhead | undefined> {
  const typed = useRef<TypedAhead>(undefined);
  const now = useRef({ vim, addFiles, paste, locked: note.locked });
  now.current = { vim, addFiles, paste, locked: note.locked };
  useLayoutEffect(() => {
    if (note.phase === "loading" && !typed.current?.open) typed.current = typedAhead();
    if (note.phase !== "load-error") return;
    typed.current?.settled();
    // Words wait for the next try. Without any the page's keys work again, once nobody is about to type: at once where
    // there is no note.
    const timer = setTimeout(() => typed.current?.rest(), TYPING_MS);
    if (isGone(note.error)) typed.current?.rest();
    return () => clearTimeout(timer);
  }, [note.phase, note.error]);
  useLayoutEffect(() => () => typed.current?.end(), []);
  // A canvas is typed in at once. Only now is the editor on the screen: a hidden one takes no focus.
  const shown = note.phase === "ready" ? note.editor : undefined;
  const given = useRef<typeof shown>(undefined);
  const locked = note.locked();
  useLayoutEffect(() => {
    if (!shown) return;
    const { vim, addFiles, paste } = now.current;
    if (typed.current?.open) void typed.current.into(shown, vim, addFiles, now.current.locked, paste);
    else if (given.current !== shown) shown.focus();
    given.current = shown;
  }, [shown, locked]);
  return typed;
}
