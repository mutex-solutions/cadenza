import type { PictureSource } from "./types.ts";
// Live Markdown: lines the caret is not on look finished, the line it is on shows its source. Everything here
// is a decoration over the text, so the text itself is never touched.
import { noteEditor } from "@cadenza/strings/noteEditor";
import { type EditorState, type Extension, type Range, StateEffect, StateField } from "@codemirror/state";
import { Decoration, type DecorationSet, EditorView, ViewPlugin, type ViewUpdate } from "@codemirror/view";
import { noteConfig } from "./config.ts";
import { fences, lineInfo } from "./fences.ts";
import { type LineInfo, lineClass } from "./md.ts";
import { wideTables } from "./tables.ts";
import { Box, Picture } from "./widgets.ts";

const SPAN_CLASS = { strong: "md-strong", em: "md-em", code: "md-inline-code", strike: "md-strike", link: "md-link" };
/** After a keyboard finishes a word, how long to wait before redrawing its line. */
const AFTER_COMPOSITION_MS = 80;

/** Asks for the look to be drawn again: a keyboard finished a word, or the pictures changed. */
export const redraw = StateEffect.define<"composed" | "pictures" | "mentions">();

/** The lines that show their source: the ones the selection touches, and none on a page that can't be edited. */
function activeLines(state: EditorState): Set<number> {
  const active = new Set<number>();
  if (state.readOnly) return active;
  for (const range of state.selection.ranges) {
    const last = state.doc.lineAt(range.to).number;
    for (let n = state.doc.lineAt(range.from).number; n <= last; n++) active.add(n);
  }
  return active;
}

/** The words shown on an empty title and on an empty page, or "" where none belong. */
function hint(state: EditorState, n: number): string {
  if (state.doc.line(n).length > 0) return "";
  const title = state.facet(noteConfig).titleLine;
  if (title && n === 1) return noteEditor.untitled;
  const bodyEmpty = title ? state.doc.lines === 2 && n === 2 : state.doc.lines === 1;
  return bodyEmpty && !state.readOnly ? noteEditor.start : "";
}

const hinted = (words: string, cls: string): Decoration =>
  Decoration.line({ class: `${cls} md-empty`.trim(), attributes: { "data-hint": words }, hint: true });

/** The attached file's own name from the one in the text, where a space is "%20". */
function fileName(target: string): string {
  try {
    return decodeURIComponent(target);
  } catch {
    // A stray % is part of the name.
    return target;
  }
}

/** The address the picture on this line is drawn from, or null when it isn't. */
const drawnPicture = (state: EditorState, { image }: LineInfo): PictureSource | null =>
  (image && state.facet(noteConfig).pictureUrl(fileName(image.src))) || null;

/** Match paired underscores like stars, leaving underscores in handles and every source offset intact. */
function mentionLine(text: string, spans: LineInfo["spans"]): string {
  if (!text.includes("_") || !text.includes("@")) return text;
  const chars = text.split("");
  for (const { kind, from, to } of spans) {
    if (kind === "syntax" && text[from] === "_") chars.fill("*", from, to);
  }
  return chars.join("");
}

function decorateLine(out: Range<Decoration>[], state: EditorState, from: number, info: LineInfo, active: boolean): void {
  const cls = lineClass(info);
  const words = hint(state, state.doc.lineAt(from).number);
  if (words) out.push(hinted(words, cls).range(from));
  // A checklist item hangs from the side its words start on (look.ts), which only a direction of its own tells CSS.
  else if (cls) out.push(Decoration.line({ class: cls, attributes: info.task ? { dir: "auto" } : undefined }).range(from));
  // A picture that is drawn stands for its line, until the caret comes to change it.
  if (info.image && !active && drawnPicture(state, info)) {
    const line = state.doc.lineAt(from);
    out.push(Decoration.replace({}).range(line.from, line.to));
    return;
  }
  if (info.task) {
    const { from: a, to: b, checked } = info.task;
    const label = state.doc.lineAt(from).text.slice(b).trim() || noteEditor.item;
    out.push(
      active
        ? Decoration.mark({ class: "md-syntax" }).range(from + a, from + b)
        : Decoration.replace({ widget: new Box(checked, label, state.readOnly) }).range(from + a, from + b),
    );
  }
  const mentions = state.facet(noteConfig).mentions?.();
  if (mentions && !["title", "code", "fence", "image"].includes(info.kind)) {
    const line = state.doc.lineAt(from).text;
    for (const m of mentionLine(line, info.spans).matchAll(mentions.pattern)) {
      const handle = m[1];
      if (!handle || !Object.hasOwn(mentions.names, handle)) continue;
      const end = m.index + m[0].length,
        start = end - handle.length - 1;
      if (info.spans.some((s) => s.from < end && s.to > start && ["link", "code", "syntax"].includes(s.kind))) continue;
      out.push(
        Decoration.mark({
          class: "md-mention" + (mentions.names[handle] === "invited" ? " waiting" : ""),
          attributes: { "data-handle": handle },
        }).range(from + start, from + end),
      );
    }
  }
  for (const span of info.spans) {
    if (span.from === span.to) continue;
    if (span.kind !== "syntax") out.push(Decoration.mark({ class: SPAN_CLASS[span.kind] }).range(from + span.from, from + span.to));
    else if (active) out.push(Decoration.mark({ class: "md-syntax" }).range(from + span.from, from + span.to));
    else out.push(Decoration.replace({}).range(from + span.from, from + span.to));
  }
}

function build(view: EditorView): DecorationSet {
  const { state } = view;
  const active = activeLines(state);
  const out: Range<Decoration>[] = [];
  // An empty page has no range in view, and still one line to put its words on.
  const ranges = view.visibleRanges.length > 0 ? view.visibleRanges : [{ from: 0, to: 0 }];
  for (const { from, to } of ranges) {
    for (let pos = from; pos <= to;) {
      const line = state.doc.lineAt(pos);
      decorateLine(out, state, line.from, lineInfo(state, line.number), active.has(line.number));
      pos = line.to + 1;
    }
  }
  return Decoration.set(out, true);
}

/** Where Chrome on Android reports a finished word: on the element's EditContext, not on the element. */
const editContext = (view: EditorView): EventTarget | undefined =>
  (view.contentDOM as HTMLElement & { editContext?: EventTarget }).editContext;

const inlineLook = ViewPlugin.fromClass(
  class {
    decorations: DecorationSet;
    private readonly composed: () => void;
    constructor(private readonly view: EditorView) {
      this.decorations = build(view);
      this.composed = () =>
        setTimeout(() => {
          if (!view.composing) view.dispatch({ effects: redraw.of("composed") });
        }, AFTER_COMPOSITION_MS);
      view.contentDOM.addEventListener("compositionend", this.composed);
      editContext(view)?.addEventListener("compositionend", this.composed);
    }
    update(update: ViewUpdate): void {
      const asked = update.transactions.some((tr) => tr.effects.some((e) => e.is(redraw)));
      const locked = update.startState.readOnly !== update.state.readOnly;
      // A keyboard that is composing owns its word: move the look along, redraw when it is done. Only the
      // words on an empty line go at once, or they would show through the word being typed.
      if (update.view.composing && !asked) {
        this.decorations = this.decorations.map(update.changes).update({ filter: (_from, _to, deco) => !deco.spec.hint });
      } else if (update.docChanged || update.selectionSet || update.viewportChanged || asked || locked) {
        this.decorations = build(update.view);
      }
    }
    destroy(): void {
      this.view.contentDOM.removeEventListener("compositionend", this.composed);
      editContext(this.view)?.removeEventListener("compositionend", this.composed);
    }
  },
  { decorations: (plugin) => plugin.decorations },
);

function pictureBlocks(state: EditorState): DecorationSet {
  const out: Range<Decoration>[] = [];
  for (let n = 1; n <= state.doc.lines; n++) {
    const line = state.doc.line(n);
    if (!line.text.startsWith("![")) continue;
    const info = lineInfo(state, n);
    const src = drawnPicture(state, info);
    if (src) out.push(Decoration.widget({ widget: new Picture(src, info.image?.alt ?? ""), block: true, side: 1 }).range(line.to));
  }
  return Decoration.set(out);
}

/** Pictures sit under their line as blocks, which CodeMirror only takes from a state field. */
const pictures = StateField.define<DecorationSet>({
  create: (state) => pictureBlocks(state),
  update: (value, tr) =>
    tr.docChanged || tr.effects.some((e) => e.is(redraw) && e.value === "pictures") ? pictureBlocks(tr.state) : value,
  provide: (field) => EditorView.decorations.from(field),
});

export const liveMarkdown: Extension = [fences, pictures, inlineLook, wideTables];
