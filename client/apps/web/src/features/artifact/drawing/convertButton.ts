// The button under a diagram that makes an editable drawing of it.
import { S } from "@cadenza/strings";

/** open starts the drawing. The button hides where the diagram's kind can't become one. */
export function convertButton(diagram: string, open: () => void): HTMLButtonElement {
  const button = document.createElement("button");
  button.className = "cz-btn draw-convert";
  button.type = "button";
  button.textContent = S.drawing.convert;
  if (!/^\s*(flowchart|graph)\s/i.test(diagram)) {
    // Other kinds can fall back to a single bitmap. That isn't an editable diagram.
    button.hidden = true;
    void import("@excalidraw/mermaid-to-excalidraw")
      .then((m) => m.parseMermaidToExcalidraw(diagram))
      .then(({ elements }) => {
        button.hidden = !elements.some((e) => e.type !== "image");
      })
      .catch(() => undefined);
  }
  button.onclick = open;
  return button;
}
