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
  // With large text on a narrow page a heading grows less than the text, or a title alone fills the screen.
  ".md-title": { fontSize: "min(1.75rem, max(1.2rem, 10vw))", fontWeight: "700", lineHeight: "1.25", paddingBottom: "0.5rem" },
  // The words take their height, so a long hint pushes the next line down, and no width, so the caret stays before them.
  ".md-empty": { display: "flow-root" },
  ".md-empty::before": {
    content: "attr(data-hint)",
    float: "inline-start",
    width: "100%",
    marginInlineEnd: "-100%",
    color: "var(--muted)",
    pointerEvents: "none",
  },
  ".md-h": { fontWeight: "700", lineHeight: "1.25" },
  ".md-h1": { fontSize: "min(1.5rem, max(1.15rem, 9vw))" },
  ".md-h2": { fontSize: "min(1.25rem, max(1.1rem, 8.5vw))" },
  ".md-h3": { fontSize: "1.125rem" },
  ".md-syntax": { color: "var(--muted)" },
  ".md-strong": { fontWeight: "700" },
  ".md-em": { fontStyle: "italic" },
  ".md-strike": { textDecoration: "line-through" },
  ".md-mention.waiting": { textDecorationStyle: "dotted" },
  ".md-mention, .md-link": { color: "var(--pencilText)", textDecoration: "underline" },
  ".md-inline-code": { ...MONO, backgroundColor: "var(--sheet2)", borderRadius: "0.25rem" },
  ".md-code": { ...MONO, backgroundColor: "var(--sheet2)" },
  // A table keeps its columns: its lines don't wrap, and a wide one scrolls sideways by itself (tables.ts).
  ".md-table": { ...MONO, whiteSpace: "pre", overflowWrap: "normal", overflowX: "auto", overflowY: "hidden", scrollbarWidth: "none" },
  ".md-quote": { borderLeft: "3px solid var(--line)", paddingLeft: "0.75rem", color: "var(--text2)" },
  // Wrapped lines start under the words, not under the box (its width and its margin).
  ".md-task": { paddingInlineStart: "1.55em", textIndent: "-1.55em" },
  ".md-done": { color: "var(--muted)", textDecoration: "line-through" },
  // The box a reader sees (the viewer's styles), in light and dark. With the text's size it grows as the text does.
  ".md-box": {
    appearance: "none",
    boxSizing: "border-box",
    border: "1.5px solid var(--muted)",
    borderRadius: "0.2em",
    fontSize: "inherit",
    width: "1.1em",
    height: "1.1em",
    margin: "0",
    marginInlineEnd: "0.45em",
    verticalAlign: "-0.15em",
  },
  // Forced colours would take the fill away, and with it the tick.
  ".md-box:checked": { borderColor: "transparent", backgroundColor: "var(--pencil)", forcedColorAdjust: "none" },
  ".md-box:checked::before": {
    content: '""',
    display: "block",
    height: "100%",
    backgroundColor: "var(--bg)",
    clipPath: "polygon(16% 50%, 28% 38%, 43% 54%, 73% 20%, 85% 32%, 43% 78%)",
  },
  ".md-picture-block": { display: "flow-root" },
  ".md-picture": { display: "block", maxWidth: "100%", margin: "0.375rem 0", borderRadius: "0.375rem" },
  ".md-said": { position: "absolute", width: "1px", height: "1px", overflow: "hidden", clipPath: "inset(50%)", whiteSpace: "nowrap" },
  // Find: a row to find and a row to replace, in the app's own sizes. Only what a note needs is shown, and Close has
  // the right edge to itself.
  ".cm-panels": { backgroundColor: "var(--sheet)", color: "var(--ink)", borderColor: "var(--line)" },
  // With large text beside a phone's keyboard the controls scroll inside the panel, and three lines of the text, or half
  // of a low page, stay in sight. An editor as tall as its text (the web app's) sets no limit.
  ".cm-panels-top": { display: "flex", flexDirection: "column", maxHeight: "max(50%, 100% - 5.5rem)" },
  ".cm-panel.cm-search": {
    // Close belongs to the frame around it, so it stays in its corner while the rest scrolls.
    position: "static",
    minHeight: "0",
    overflowY: "auto",
    overscrollBehavior: "contain",
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: "0.375rem",
    padding: "0.5rem 3rem 0.5rem 0.75rem",
    fontFamily: "var(--ui, var(--prose))",
  },
  ".cm-panel.cm-search br": { display: "none" },
  ".cm-panel.cm-search input, .cm-panel.cm-search button, .cm-panel.cm-search label": {
    margin: "0",
    fontFamily: "inherit",
    fontSize: "0.875rem",
  },
  ".cm-panel.cm-search label": { display: "inline-flex", alignItems: "center", gap: "0.375rem" },
  ".cm-panel.cm-search .cm-textfield": { boxSizing: "border-box", flex: "1 1 9rem", minWidth: "0", minHeight: "2rem", padding: "0 0.5rem" },
  ".cm-panel.cm-search input[type=checkbox]": { width: "1.1em", height: "1.1em" },
  // Too wide for what is left of the first row, so it starts the second.
  ".cm-panel.cm-search [name=replace].cm-textfield": { flexBasis: "20rem" },
  ".cm-panel.cm-search .cm-button": { minHeight: "2rem", padding: "0 0.625rem" },
  ".cm-panel.cm-search [name=close]": { top: "0.5rem", right: "0.25rem", minWidth: "2rem", minHeight: "2rem", fontSize: "1.25rem" },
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
    ".cm-panel.cm-search .cm-textfield": { flexBasis: "7rem" },
    ".cm-panel.cm-search [name=replace].cm-textfield": { flexBasis: "5rem" },
    ".cm-panel.cm-search label": { order: "1", flexBasis: "100%", minHeight: "2.75rem" },
  },
  // A phone on its side with the keyboard up leaves the page a strip: Find's rows then follow its height, so that one is
  // whole beside a line of the text.
  "@media (max-height: 10rem)": {
    ".cm-panel.cm-search": { paddingBlock: "2px", rowGap: "4px" },
    ".cm-panel.cm-search input, .cm-panel.cm-search button, .cm-panel.cm-search [name=close], .cm-panel.cm-search label": {
      fontSize: "max(11px, min(0.875rem, 22vh))",
      lineHeight: "1",
    },
    ".cm-panel.cm-search .cm-textfield, .cm-panel.cm-search .cm-button, .cm-panel.cm-search [name=close], .cm-panel.cm-search label": {
      minHeight: "min(2rem, 50vh - 5px)",
    },
    ".cm-panel.cm-search [name=close]": { top: "2px" },
  },
  ".cm-searchMatch": { backgroundColor: "var(--warnSoft)" },
  ".cm-searchMatch.cm-searchMatch-selected": { backgroundColor: "var(--pencilSoft)", outline: "1px solid var(--pencil)" },
  // Vim: the block caret and the line for ":" commands.
  ".cm-fat-cursor": { background: "var(--pencil)", color: "var(--bg)" },
  "&:not(.cm-focused) .cm-fat-cursor": { background: "none", outline: "1px solid var(--pencil)", color: "inherit" },
  ".cm-vim-panel": { padding: "0.25rem 0.75rem", fontFamily: "var(--mono)", fontSize: "0.875rem" },
  ".cm-vim-panel input": { color: "var(--ink)", fontFamily: "inherit" },
});
