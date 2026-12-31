// The button beside a drawing inside a note's text, and what says that a change of it waits on this device.
import { errorLine } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import type { FileRef } from "@cadenza/app-transport/api";
import type { ContextType } from "react";
import type { Services } from "../../../app/services.tsx";
import { words } from "../../../app/unsentStore.ts";
import { HOME } from "../../../app/unsentWords.ts";
import type { DrawingActions } from "./actions.ts";
import { onKeptDrawings } from "./keptInNote.ts";
import type { Start } from "./session.ts";
import type { Draft } from "./unsavedDrawings.ts";

/** Puts both after the picture; returns what stops them from following this browser's copy. */
export function inlineEdit(
  img: HTMLImageElement,
  file: FileRef,
  actions: NonNullable<ContextType<typeof DrawingActions>>,
  resolve: Start["resolve"],
  app: Services,
): () => void {
  const start: Start = {
    title: actions.title,
    id: actions.id,
    version: actions.version,
    file,
    inline: file.name,
    resolve,
    fresh: actions.fresh(file.name),
  };
  const button = (label: string, className = "cz-btn") => {
    const made = document.createElement("button");
    made.type = "button";
    made.className = className;
    made.textContent = label;
    return made;
  };
  const edit = button(S.drawing.edit, "cz-btn draw-inline");
  // Keep the exact button size until membership is known, without offering any actions.
  if (actions.pending) {
    edit.style.visibility = "hidden";
    edit.disabled = true;
    img.after(edit);
    return () => edit.remove();
  }
  edit.setAttribute("aria-label", `${S.drawing.edit}: ${img.alt || file.name}`);
  edit.onclick = () => actions.open(start);
  // Spans, for the picture stands in a paragraph.
  const waits = document.createElement("span");
  waits.className = "draw-inline draw-waits";
  const mark = document.createElement("span");
  mark.className = "draw-unsaved";
  const put = button(S.drawing.putIn);
  const problem = document.createElement("span");
  problem.setAttribute("role", "alert");
  /** Why it didn't go in stands where the words about waiting were: a second line would move the text under it. */
  const say = (why: string) => {
    problem.textContent = why;
    mark.hidden = !!why;
  };
  const show = () => {
    const kept = words.read(app.source?.id ?? HOME, "drawing", `${actions.id}/${file.name}`);
    waits.hidden = kept === null;
    if (kept === null) say("");
    mark.textContent = kept && (JSON.parse(kept) as Draft).waits ? S.drawing.waitsInNote : S.drawing.dirty;
  };
  put.onclick = async () => {
    put.disabled = true;
    say("");
    try {
      const { putKept } = await import("./putKept.ts");
      await putKept(app, start);
      edit.focus();
    } catch (e) {
      say(errorLine(e, S.drawing.lost));
    } finally {
      put.disabled = false;
    }
  };
  show();
  waits.append(mark, problem, put);
  img.after(edit, waits);
  return onKeptDrawings(show);
}
