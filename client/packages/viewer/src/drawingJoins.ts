/** What is joined to what in a drawing, from the file of its shapes: "Checkout to Payment (card); Payment to Bank". */
import { arr, obj, str } from "./blocks/values.ts";

const MAX_JOINS = 50;
const MAX_WORDS = 100;

/** What a shape without words is called. */
const SHAPES: Record<string, string> = { rectangle: "a rectangle", diamond: "a diamond", ellipse: "an ellipse", image: "a picture" };

const short = (text: string) => {
  const line = text.replace(/\s+/g, " ").trim();
  return line.length > MAX_WORDS ? `${line.slice(0, MAX_WORDS)}…` : line;
};

export function drawingJoins(scene: unknown): string {
  const shapes = arr(obj(scene).elements)
    .map(obj)
    .filter((e) => !e.isDeleted);
  const kinds = new Map(shapes.map((e) => [str(e.id), str(e.type)]));
  const words = new Map(shapes.map((e) => [str(e.id), short(str(e.text) || str(e.name))]));
  for (const e of shapes) if (str(e.containerId)) words.set(str(e.containerId), short(str(e.text)));
  const joins = shapes.flatMap((e) => {
    if (e.type !== "arrow" && e.type !== "line") return [];
    const [from, to] = [str(obj(e.startBinding).elementId), str(obj(e.endBinding).elementId)];
    if (!kinds.has(from) || !kinds.has(to) || !(words.get(from) || words.get(to))) return [];
    const name = (id: string) => words.get(id) || (SHAPES[kinds.get(id) ?? ""] ?? "a shape");
    const [back, on] = [!!e.startArrowhead, e.endArrowhead === undefined ? e.type === "arrow" : !!e.endArrowhead];
    const label = words.get(str(e.id));
    const join = back === on ? `${name(from)} and ${name(to)}` : back ? `${name(to)} to ${name(from)}` : `${name(from)} to ${name(to)}`;
    return [label ? `${join} (${label})` : join];
  });
  const more = joins.length - MAX_JOINS;
  return joins.slice(0, MAX_JOINS).join("; ") + (more > 0 ? `; and ${more} more` : "");
}
