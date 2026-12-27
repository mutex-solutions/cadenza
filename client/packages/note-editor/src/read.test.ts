import { expect, it } from "vitest";
import samples from "../../../../internal/infrastructure/markdown/testdata/note-lines.json";
import { scanLines } from "./md.ts";

/** Marks that only draw: the editor shows some of them where the page has a line, a cell or nothing. */
const plain = (line: string): string =>
  line
    .replace(/[*_`~|\\]/g, " ")
    .replace(/\s+/g, " ")
    .trim();

/** The lines the editor shows, without the caret in any: what is hidden or drawn as a sign is left out. */
function editorLines(text: string): string[] {
  const lines = text.split(/\r\n?|\n/);
  return scanLines(lines).flatMap((info, i) => {
    const line = lines[i] ?? "";
    if (["fence", "rule", "blank"].includes(info.kind) || (info.kind === "table" && /^[\s|:-]+$/.test(line))) return [];
    if (info.image) return [plain(info.image.alt)];
    if (info.kind === "code") return plain(line) ? [plain(line)] : [];
    const hidden = info.spans.filter((s) => s.kind === "syntax").map((s) => [s.from, s.to]);
    if (info.task) hidden.push([info.task.from, info.task.to]);
    const shown = [...line].filter((_, at) => !hidden.some(([from = 0, to = 0]) => at >= from && at < to)).join("");
    return [plain(shown.replace(/^\s*(?:[-*+]|\d+[.)])\s/, "").replace(/^\s*(?:[-*+]|\d+[.)])\s/, ""))];
  });
}

const NAMES: Record<string, string> = { "&lt;": "<", "&gt;": ">", "&quot;": '"', "&amp;": "&" };

/** The lines of the page made from the same text. */
function pageLines(html: string): string[] {
  return html
    .split(/(<pre>.*?<\/pre>)/s)
    .flatMap((part) => {
      // A line end in the HTML is a space to a reader, but for code.
      const body = part.startsWith("<pre>")
        ? part
        : part
            .replace(/\n/g, " ")
            .replace(/<br>|<\/?(?:p|li|ul|ol|h\d|blockquote|tr|hr)\b[^>]*>/g, "\n")
            .replace(/^\s*\d+[.)]\s/gm, "");
      return body
        .replace(/<img [^>]*alt="([^"]*)"[^>]*>/g, "$1")
        .replace(/<\/t[dh]>/g, " ")
        .replace(/<[^>]*>/g, "")
        .split("\n");
    })
    .map((line) => plain(line.replace(/&\w+;/g, (name) => NAMES[name] ?? name)))
    .filter(Boolean);
}

it("shows a note's lines as the page read by others does", () => {
  expect(samples.length).toBeGreaterThan(300);
  const other = samples.flatMap(({ text, html }) => {
    const [editor, page] = [editorLines(text), pageLines(html)];
    return editor.join("\n") === page.join("\n") ? [] : [{ text, editor, page }];
  });
  expect(other).toEqual([]);
});
