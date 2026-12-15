/** Text with a selection, as in a textarea. */
export interface Edit {
  text: string;
  start: number;
  end: number;
}

/** Wraps the selection (or a placeholder) in before/after, e.g. **bold**; the wrapped text stays selected. */
export function wrapSelection(e: Edit, before: string, after: string, placeholder = ""): Edit {
  const sel = e.text.slice(e.start, e.end) || placeholder;
  const text = e.text.slice(0, e.start) + before + sel + after + e.text.slice(e.end);
  const start = e.start + before.length;
  return { text, start, end: start + sel.length };
}

/** Puts prefix ("## ", "- ") at the start of the line the cursor is on. */
export function prefixLine(e: Edit, prefix: string): Edit {
  const lineStart = e.text.lastIndexOf("\n", e.start - 1) + 1;
  const text = e.text.slice(0, lineStart) + prefix + e.text.slice(lineStart);
  return { text, start: e.start + prefix.length, end: e.end + prefix.length };
}
