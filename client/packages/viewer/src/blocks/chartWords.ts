/** What a chart says to people who hear the page: its title, its kind and its values as a table, which nobody sees. */
import { readJson } from "@cadenza/app-transport";
import { h, plain } from "../dom.ts";
import { parseDelimited } from "../table-file.ts";
import type { Ctx } from "../types.ts";
import { arr, obj, str, type Obj } from "./values.ts";

const MAX_ROWS = 50;
const MAX_COLUMNS = 30;
/** A chart with more sets of data than this keeps its picture for everybody, without tables. */
const MAX_TABLES = 10;
/** The server looks no deeper into a chart either (internal/template/chart.go). */
const MAX_DEPTH = 50;

const KINDS: Record<string, string> = {
  arc: "pie chart",
  area: "area chart",
  bar: "bar chart",
  boxplot: "box plot",
  circle: "point chart",
  geoshape: "map",
  line: "line chart",
  point: "point chart",
  rect: "heat map",
  square: "point chart",
  trail: "line chart",
};

/** A chart and every view in it, from the outside in. */
export function views(spec: Obj, depth = 0): Obj[] {
  if (depth > MAX_DEPTH) return [spec];
  const inner = ["layer", "concat", "hconcat", "vconcat"].flatMap((key) => arr(spec[key]));
  if (spec.spec) inner.push(spec.spec);
  return [spec, ...inner.flatMap((view) => views(obj(view), depth + 1))];
}

/** "bar chart", or "bar chart and line chart" for one drawn over the other. Points on a line are part of the line. */
function kindOf(view: Obj): string {
  const marks = views(view).map((v) => KINDS[str(v.mark) || str(obj(v.mark).type)]);
  const kinds = [...new Set(marks.filter((kind) => kind !== undefined))];
  const main = kinds.includes("line chart") ? kinds.filter((kind) => kind !== "point chart") : kinds;
  return main.join(" and ") || "chart";
}

function titleOf(view: Obj): string {
  const { title } = view;
  const text = obj(title).text ?? title;
  return Array.isArray(text) ? text.map(str).join(" ") : str(text);
}

/** The rows a set of data brings; none when Vega makes them or they are in a form that is no list. */
function rowsOf(data: Obj, sets: Obj): Obj[] {
  let rows = data.values ?? sets[str(data.name)];
  if (typeof rows === "string") {
    const { type, delimiter, header } = obj(data.format);
    const between = type === "csv" ? "," : type === "tsv" ? "\t" : type === "dsv" ? str(delimiter) || "," : "";
    if (between) {
      const lines = parseDelimited(rows, between, Infinity);
      const names = Array.isArray(header) ? header.map(str) : (lines.shift() ?? []);
      rows = lines.map((line) => Object.fromEntries(names.map((name, i) => [name, line[i]])));
    } else
      try {
        rows = readJson(rows);
      } catch {
        return [];
      }
  }
  return arr(rows).map((row) => (typeof row === "object" && row !== null ? (row as Obj) : { data: row }));
}

interface Shown {
  title: string;
  amount: boolean;
  time: boolean;
}

/** The fields a chart draws, with what it calls them: names first, then amounts, so a row is read as "DE, 412". */
function shownFields(all: Obj[]): Map<string, Shown> {
  const fields = new Map<string, Shown>();
  for (const view of all) {
    const { x, y, ...others } = obj(view.encoding);
    for (const channel of [x, y, ...Object.values(others)].flat().map(obj)) {
      const field = str(channel.field);
      if (!field || fields.has(field)) continue;
      // What is counted or grouped has a title of its own, which isn't that of the values.
      const own = !channel.aggregate && !channel.bin && !channel.timeUnit;
      const title = own ? str(channel.title) || str(obj(channel.axis).title) || str(obj(channel.legend).title) : "";
      fields.set(field, { title: title || field, amount: channel.type === "quantitative", time: channel.type === "temporal" });
    }
  }
  return new Map([...fields].sort(([, a], [, b]) => Number(a.amount) - Number(b.amount)));
}

/** A year or a number that is a name is said as it is written, an amount as in a table. */
function cellText(value: unknown, field: Shown | undefined): string {
  if (typeof value !== "number" || field?.amount) return plain(value);
  return field?.time ? new Date(value).toLocaleString("en-US") : String(value);
}

function table(ctx: Ctx, rows: Obj[], fields: Map<string, Shown>, title: string, kind: string): HTMLElement {
  const d = ctx.doc;
  const first = rows.slice(0, MAX_ROWS);
  const names = new Set(first.flatMap((row) => Object.keys(row)));
  const all = [...new Set([...[...fields.keys()].filter((name) => names.has(name)), ...names])];
  const columns = all.slice(0, MAX_COLUMNS);
  const said = [
    kind,
    ...(rows.length > MAX_ROWS ? [`first ${MAX_ROWS} of ${plain(rows.length)} rows`] : []),
    ...(all.length > MAX_COLUMNS ? [`first ${MAX_COLUMNS} of ${all.length} columns`] : []),
  ].join(", ");
  const cell = (row: Obj, name: string) => cellText(Object.hasOwn(row, name) ? row[name] : undefined, fields.get(name));
  return h(
    d,
    "table",
    // The class keeps the scroll box and the Tab stop of a table in a text away.
    { class: "cz-table" },
    h(d, "caption", { text: title }, h(d, "span", { text: title ? `, ${said}` : said, attrs: { lang: "en" } })),
    h(
      d,
      "thead",
      {},
      h(d, "tr", {}, ...columns.map((name) => h(d, "th", { text: fields.get(name)?.title ?? name, attrs: { scope: "col" } }))),
    ),
    h(
      d,
      "tbody",
      {},
      ...first.map((row) =>
        h(
          d,
          "tr",
          {},
          ...columns.map((name, i) =>
            i ? h(d, "td", { text: cell(row, name) }) : h(d, "th", { text: cell(row, name), attrs: { scope: "row" } }),
          ),
        ),
      ),
    ),
  );
}

/** The words of a chart, and whether they say all its values: only then the picture has nothing to add for who hears it. */
export function chartWords(ctx: Ctx, value: unknown, label: string): { words: HTMLElement; whole: boolean } {
  const d = ctx.doc;
  const spec = obj(value);
  const all = views(spec);
  const sets = obj(spec.datasets);
  const brought = all
    .flatMap((view) => [view.data].flat().flatMap((data) => (data ? [{ view, rows: rowsOf(obj(data), sets) }] : [])))
    // A row with nothing in it only holds the place of a line or a word drawn on the chart.
    .filter(({ rows }) => !rows.length || rows.some((row) => Object.keys(row).length > 0));
  const whole = brought.length > 0 && brought.length <= MAX_TABLES && brought.every(({ rows }) => rows.length > 0);
  const title = titleOf(spec) || label;
  const fields = shownFields(all);
  const about = str(spec.description);
  const words = h(d, "div", { class: "cz-chart-words cz-visually-hidden" }, about ? h(d, "p", { text: about }) : null);
  if (whole) for (const { view, rows } of brought) words.append(table(ctx, rows, fields, titleOf(view) || title, kindOf(view)));
  else {
    const kind = kindOf(spec);
    words.append(h(d, "p", { text: title }, h(d, "span", { text: title ? `, ${kind}` : kind, attrs: { lang: "en" } })));
  }
  return { words, whole };
}
