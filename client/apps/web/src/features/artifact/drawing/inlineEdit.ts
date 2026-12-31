// The button beside a drawing inside a note's text, and what says that a change of it waits on this device.
import { isDrawingFile } from "@cadenza/app-state";
import { drawingPlaces } from "@cadenza/app-state/web";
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

/** The drawings in a text on the page, each with its one file: of files with the same drawing, the Markdown says which. */
export function drawingsIn(el: HTMLElement, files: readonly FileRef[], body: string): [HTMLImageElement, FileRef][] {
  const images = [...el.querySelectorAll("img")].map((img) => ({ img, ref: img.dataset.file ?? img.getAttribute("src") }));
  const places = drawingPlaces(files, body);
  return images.flatMap(({ img, ref }) => {
    const same = files.filter((f) => isDrawingFile(f) && (ref === f.name || ref === `cadenza-file:${f.sha256}`));
    const [first] = same;
    if (!first) return [];
    const shown = images.filter((i) => i.ref === ref);
    const nth = shown.findIndex((i) => i.img === img);
    const said = places.filter((p) => same.includes(p.file));
    // Markdown this reads otherwise than the server did: then in the order of the files.
    const file = said.length === shown.length ? said[nth]?.file : same[Math.min(nth, same.length - 1)];
    return [[img, file ?? first]];
  });
}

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
