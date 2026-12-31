// A CSV or TSV file's first rows as a table under its card, so an upload reads at a glance. Reading the text
// never evaluates it, and the cells are set as text.
import type { FileRef } from "@cadenza/app-transport/api";
import { h, viewerNote, whenVisible } from "./dom.ts";
import { readText } from "./read-text.ts";
import { watchTableScroll } from "./table-scroll.ts";
import type { Ctx } from "./types.ts";

/** Files larger than this only get their card. */
const MAX_BYTES = 2 * 1024 * 1024;
const MAX_ROWS = 100;
const MAX_COLS = 30;

/**
 * The delimiter of a table file by its name, or "" when it isn't one.
 * @internal Exported for its tests.
 */
export function tableDelimiter(name: string): string {
  if (/\.csv$/i.test(name)) return ",";
  if (/\.tsv$/i.test(name)) return "\t";
  return "";
}

/**
 * Splits delimited text into rows of cells, with quoted cells ("a, b" and doubled "" quotes), stopping after max rows.
 * @internal Exported for its tests.
 */
export function parseDelimited(text: string, delim: string, max: number): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let cell = "";
  let quoted = false;
  for (let i = 0; i < text.length && rows.length < max; i++) {
    const c = text[i];
    if (quoted) {
      if (c === '"' && text[i + 1] === '"') {
        cell += '"';
        i++;
      } else if (c === '"') quoted = false;
      else cell += c;
    } else if (c === '"' && cell === "") quoted = true;
    else if (c === delim) {
      row.push(cell);
      cell = "";
    } else if (c === "\n" || c === "\r") {
      if (c === "\r" && text[i + 1] === "\n") i++;
      row.push(cell);
      rows.push(row);
      row = [];
      cell = "";
    } else cell += c;
  }
  if ((cell !== "" || row.length) && rows.length < max) rows.push([...row, cell]);
  return rows.filter((r) => r.length > 1 || r[0] !== "");
}

/** What the table leaves out; empty columns at the end of a sheet are nothing left out. */
function limits(rows: string[][], moreRows: boolean): string {
  const moreColumns = rows.some((r) => r.slice(MAX_COLS).some((c) => c.trim()));
  return [moreRows && `${MAX_ROWS} rows`, moreColumns && `${MAX_COLS} columns`].filter(Boolean).join(" and ");
}

/** The table drawn from the rows: the first row as the heading. */
function table(ctx: Ctx, rows: string[][], more: boolean, name: string): HTMLElement {
  const d = ctx.doc;
  const [head = [], ...body] = rows.map((r) => r.slice(0, MAX_COLS));
  const box = h(
    d,
    "div",
    { class: "cz-table-wrap" },
    h(
      d,
      "table",
      { class: "cz-table" },
      h(d, "thead", {}, h(d, "tr", {}, ...head.map((c) => h(d, "th", { text: c })))),
      h(d, "tbody", {}, ...body.map((r) => h(d, "tr", {}, ...r.map((c) => h(d, "td", { text: c }))))),
    ),
  );
  ctx.cleanups.push(watchTableScroll(box, name));
  const first = limits(rows, more);
  return h(d, "div", { class: "cz-table-file" }, box, first ? viewerNote(d, `The first ${first}. Download the file for the rest.`) : null);
}

/** The file's card with its first rows under it, read once it is near the screen. */
export function tableFile(ctx: Ctx, f: FileRef, card: HTMLElement): HTMLElement {
  const delim = tableDelimiter(f.name);
  if (!delim || f.size > MAX_BYTES) return card;
  const box = h(ctx.doc, "div", { class: "cz-table-preview" });
  box.append(card);
  let active = true;
  ctx.cleanups.push(() => {
    active = false;
  });
  whenVisible(ctx, box, () => {
    readText(ctx, f)
      .then((text) => {
        if (!active) return;
        const rows = parseDelimited(text, delim, MAX_ROWS + 2);
        if (rows.length > 1) box.append(table(ctx, rows.slice(0, MAX_ROWS + 1), rows.length > MAX_ROWS + 1, f.name));
      })
      .catch(() => undefined);
  });
  return box;
}
