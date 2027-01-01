/** A chart's numbers as its drawing code can take them. */
import { isExact, writeJson, written } from "@cadenza/app-transport";
import { views } from "./chartWords.ts";
import { isNumber, obj, str, type Obj } from "./values.ts";

const channels = (view: Obj): Obj[] => Object.values(obj(view.encoding)).flat().map(obj);
const isName = (c: Obj) => c.type === "nominal" || c.type === "ordinal";
const isAmount = (c: Obj) => c.type === "quantitative" || c.type === "temporal" || !!(c.aggregate ?? c.bin ?? c.timeUnit);
/** They draw a value where it stands, without an order. */
const UNSORTED = ["detail", "href", "key", "order", "text", "tooltip", "url"];

/** By size, every digit counted. */
function bySize(a: unknown, b: unknown): number {
  const [x, y] = [a, b].map((v) => String(written(v))) as [string, string];
  const whole = /^-?\d+$/;
  if (whole.test(x) && whole.test(y)) return BigInt(x) < BigInt(y) ? -1 : 1;
  return Number(x) - Number(y);
}

/**
 * The spec with its longest numbers as Vega takes them: a field that only names things has them written out, in the
 * order of their size, and an amount is drawn as near as a JavaScript number comes.
 */
export function drawable(spec: unknown): unknown {
  const text = JSON.stringify(spec);
  // Nothing to change: the spec itself.
  if (text === writeJson(spec)) return spec;
  const all = views(obj(spec)).flatMap(channels);
  const names = new Set(all.filter(isName).map((c) => str(c.field)));
  for (const c of all) if (isAmount(c)) names.delete(str(c.field));
  const found = new Map<string, Set<unknown>>();
  const read = JSON.parse(text, (key, v: unknown) => {
    if (!names.has(key) || !isNumber(v)) return isExact(v) ? Number(written(v)) : v;
    const drawn = written(v);
    found.set(key, (found.get(key) ?? new Set()).add(drawn));
    return drawn;
  }) as unknown;
  for (const [name, channel] of views(obj(read)).flatMap((view) => Object.entries(obj(view.encoding)))) {
    const c = obj(channel);
    const values = [...(found.get(str(c.field)) ?? [])].sort(bySize);
    if (UNSORTED.includes(name) || !values.some((v) => typeof v === "string")) continue;
    if (c.sort === undefined || c.sort === "ascending") c.sort = values;
    else if (c.sort === "descending") c.sort = values.reverse();
  }
  return read;
}
