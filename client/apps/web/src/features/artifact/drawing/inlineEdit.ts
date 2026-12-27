// The button beside a drawing inside a note's text, and the mark of what is not saved yet.
import { S } from "@cadenza/strings";
import type { FileRef } from "@cadenza/app-transport/api";
import type { ContextType } from "react";
import { words } from "../../../app/unsentStore.ts";
import { HOME, onUnsaved } from "../../../app/unsentWords.ts";
import type { DrawingActions } from "./actions.ts";
import type { Start } from "./session.ts";

/** Puts both after the picture; returns what stops the mark from following this browser's copy. */
export function inlineEdit(
  img: HTMLImageElement,
  file: FileRef,
  actions: NonNullable<ContextType<typeof DrawingActions>>,
  resolve: Start["resolve"],
  server = HOME,
): () => void {
  const edit = document.createElement("button");
  edit.type = "button";
  edit.className = "cz-btn draw-inline";
  edit.textContent = S.drawing.edit;
  edit.setAttribute("aria-label", `${S.drawing.edit}: ${img.alt || file.name}`);
  edit.onclick = () =>
    actions.open({
      title: actions.title,
      id: actions.id,
      version: actions.version,
      file,
      inline: file.name,
      resolve,
      fresh: actions.fresh(file.name),
    });
  const mark = document.createElement("span");
  mark.className = "draw-inline draw-unsaved";
  mark.textContent = S.drawing.dirty;
  const show = () => {
    mark.hidden = words.read(server, "drawing", `${actions.id}/${file.name}`) === null;
  };
  show();
  img.after(edit, mark);
  return onUnsaved(show);
}
