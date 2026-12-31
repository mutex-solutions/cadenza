import type { PictureSource } from "./types.ts";
// The two things the live look draws in place of text: a tick box for "- [ ] " and a picture under its line.
import { type EditorView, WidgetType } from "@codemirror/view";
import { tick } from "./blocks.ts";

export class Box extends WidgetType {
  constructor(
    readonly checked: boolean,
    readonly label: string,
    readonly locked: boolean,
  ) {
    super();
  }
  override eq(other: Box): boolean {
    return other.checked === this.checked && other.label === this.label && other.locked === this.locked;
  }
  toDOM(view: EditorView): HTMLElement {
    const box = document.createElement("input");
    box.type = "checkbox";
    box.className = "md-box";
    box.checked = this.checked;
    box.disabled = this.locked;
    // Tab leaves the page in one step; the box is ticked by touch, by a click or with the key on its line.
    box.tabIndex = -1;
    box.setAttribute("aria-label", this.label);
    // Keeps the caret and the on-screen keyboard where they are.
    box.addEventListener("mousedown", (e) => e.preventDefault());
    box.addEventListener("click", (e) => {
      e.preventDefault();
      const change = tick(view.state, view.state.doc.lineAt(view.posAtDOM(box)).number);
      if (change) view.dispatch(change);
    });
    return box;
  }
  override ignoreEvent(): boolean {
    return true;
  }
}

export class Picture extends WidgetType {
  constructor(
    readonly src: PictureSource,
    readonly alt: string,
  ) {
    super();
  }
  override eq(other: Picture): boolean {
    return other.src === this.src && other.alt === this.alt;
  }
  private cleanup?: () => void;
  override destroy() {
    this.cleanup?.();
  }
  toDOM(): HTMLElement {
    if (typeof this.src === "function") {
      const box = document.createElement("div");
      this.cleanup = this.src(box);
      return box;
    }
    const img = document.createElement("img");
    img.className = "md-picture";
    img.src = this.src;
    img.alt = this.alt;
    img.draggable = false;
    // The editor measures the block itself, not a margin around it: the picture's margin stays inside this one.
    const block = document.createElement("div");
    block.className = "md-picture-block";
    block.append(img);
    return block;
  }
}
