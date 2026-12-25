// How the page looks. Every colour and font is one of the theme tokens (CSS variables of @cadenza/tokens) and
// every size is in rem, so the editor follows the scheme, the mode and the text size of the app around it.
import type { Extension } from "@codemirror/state";
import { EditorView } from "@codemirror/view";

const MONO = { fontFamily: "var(--mono)", fontSize: "0.9em" };

export const look: Extension = EditorView.theme({
  "&": { height: "100%", color: "var(--ink)", backgroundColor: "transparent", fontSize: "1rem" },
  "&.cm-focused": { outline: "none" },
  ".cm-scroller": { fontFamily: "var(--prose)", lineHeight: "1.65", overflowX: "auto" },
  ".cm-content": { minWidth: "0", maxWidth: "45rem", margin: "0 auto", padding: "1rem 1.25rem 40vh", caretColor: "var(--pencil)" },
  // Each line reads from the side its own letters start on: Arabic and Hebrew from the right.
  ".cm-line": { padding: "0", unicodeBidi: "plaintext" },
  "&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-content ::selection": {
    backgroundColor: "var(--pencilSoft)",
  },
  ".md-title": { fontSize: "1.75rem", fontWeight: "700", lineHeight: "1.25", paddingBottom: "0.5rem" },
  ".md-empty::before": { content: "attr(data-hint)", position: "absolute", color: "var(--muted)", pointerEvents: "none" },
  ".md-h": { fontWeight: "700", lineHeight: "1.25" },
  ".md-h1": { fontSize: "1.5rem" },
  ".md-h2": { fontSize: "1.25rem" },
  ".md-h3": { fontSize: "1.125rem" },
  ".md-syntax": { color: "var(--muted)" },
  ".md-strong": { fontWeight: "700" },
  ".md-em": { fontStyle: "italic" },
  ".md-strike": { textDecoration: "line-through" },
  ".md-link": { color: "var(--pencilText)", textDecoration: "underline" },
  ".md-inline-code": { ...MONO, backgroundColor: "var(--sheet2)", borderRadius: "0.25rem" },
  ".md-code": { ...MONO, backgroundColor: "var(--sheet2)" },
  // A table keeps its columns: its lines don't wrap, and a wide one scrolls sideways by itself (tables.ts).
  ".md-table": { ...MONO, whiteSpace: "pre", overflowWrap: "normal", overflowX: "auto", overflowY: "hidden", scrollbarWidth: "none" },
  ".md-quote": { borderLeft: "3px solid var(--line)", paddingLeft: "0.75rem", color: "var(--text2)" },
  ".md-done": { color: "var(--muted)", textDecoration: "line-through" },
  ".md-box": { width: "1.1em", height: "1.1em", margin: "0 0.45em 0 0", verticalAlign: "-0.15em", accentColor: "var(--pencil)" },
  ".md-picture": { display: "block", maxWidth: "100%", margin: "0.375rem 0", borderRadius: "0.375rem" },
  ".md-said": { position: "absolute", width: "1px", height: "1px", overflow: "hidden", clipPath: "inset(50%)", whiteSpace: "nowrap" },
  // Find: one row of the app's own controls. Only what a note needs is shown.
  ".cm-panels": { backgroundColor: "var(--sheet)", color: "var(--ink)", borderColor: "var(--line)" },
  ".cm-panel.cm-search": { padding: "0.5rem 0.75rem", fontFamily: "var(--ui, var(--prose))", fontSize: "0.875rem" },
  ".cm-panel.cm-search label:has([name=re]), .cm-panel.cm-search label:has([name=word]), .cm-panel.cm-search [name=select]": {
    display: "none",
  },
  ".cm-textfield": { backgroundColor: "var(--sheet2)", color: "var(--ink)", border: "1px solid var(--line)", borderRadius: "0.375rem" },
  ".cm-button": {
    backgroundImage: "none",
    backgroundColor: "var(--sheet2)",
    color: "var(--ink)",
    border: "1px solid var(--line)",
    borderRadius: "0.375rem",
  },
  // On a phone: larger text, and Find's controls big enough for a finger.
  "@media (max-width: 40rem)": {
    "&": { fontSize: "1.0625rem" },
    ".cm-panel.cm-search .cm-textfield, .cm-panel.cm-search .cm-button, .cm-panel.cm-search [name=close]": {
      minHeight: "2.75rem",
      minWidth: "2.75rem",
    },
    ".cm-panel.cm-search label": { display: "inline-flex", alignItems: "center", minHeight: "2.75rem" },
  },
  ".cm-searchMatch": { backgroundColor: "var(--warnSoft)" },
  ".cm-searchMatch.cm-searchMatch-selected": { backgroundColor: "var(--pencilSoft)", outline: "1px solid var(--pencil)" },
  // Vim: the block caret and the line for ":" commands.
  ".cm-fat-cursor": { background: "var(--pencil)", color: "var(--bg)" },
  "&:not(.cm-focused) .cm-fat-cursor": { background: "none", outline: "1px solid var(--pencil)", color: "inherit" },
  ".cm-vim-panel": { padding: "0.25rem 0.75rem", fontFamily: "var(--mono)", fontSize: "0.875rem" },
  ".cm-vim-panel input": { color: "var(--ink)", fontFamily: "inherit" },
});
