// What the drawing editor needs of a shape, and what it fills in by itself.
import type { ExcalidrawElement } from "@excalidraw/excalidraw/element/types";

type Raw = Record<string, unknown>;
const NUMBERS = ["x", "y", "width", "height", "angle", "fontSize", "lineHeight", "opacity", "roughness", "strokeWidth"];
const WORDS = ["text", "originalText", "name", "font", "link"];
const LISTS = ["groupIds", "boundElements", "boundElementIds"];
const point = (p: unknown) => Array.isArray(p) && Number.isFinite(p[0]) && Number.isFinite(p[1]);

/** A letter for the length of the first part, that part, and a rest that doesn't end in 0. */
function orderKey(key: unknown): key is string {
  if (typeof key !== "string" || !/^[a-z][0-9a-z]+$/i.test(key)) return false;
  const code = key.charCodeAt(0);
  const whole = (code > 90 ? code - 97 : 90 - code) + 2;
  return key.length >= whole && !key.slice(whole).endsWith("0") && key !== `A${"0".repeat(26)}`;
}

function inOrder(elements: Raw[]) {
  let previous = "";
  for (const { index } of elements) {
    if (!orderKey(index) || index <= previous) return false;
    previous = index;
  }
  return true;
}

/**
 * The live shapes, each with what the editor can't open it without: one bad shape would keep the whole drawing shut.
 * A shape as the editor writes it stays exactly so: the server knows a save that is sent again by its bytes.
 */
export function mend(elements: readonly unknown[]): ExcalidrawElement[] {
  const live = elements.filter((e): e is Raw => !!e && typeof e === "object" && !(e as Raw).isDeleted);
  // The list has the order: unless they say the same, the editor numbers the shapes again.
  const ordered = inOrder(live);
  return live.map((raw) => {
    const e = { ...raw };
    if (!ordered) delete e.index;
    // Left out or null, a field gets the editor's default; of another kind, it stops the editor or draws at NaN.
    for (const key of LISTS) if (e[key] !== null && !Array.isArray(e[key])) delete e[key];
    for (const key of WORDS) if (e[key] !== null && typeof e[key] !== "string") delete e[key];
    for (const key of NUMBERS) if (!Number.isFinite(e[key])) delete e[key];
    if (e.boundElements) e.boundElements = (e.boundElements as unknown[]).filter((b) => b && typeof b === "object");
    if (!point(e.scale)) delete e.scale;
    if (e.crop !== null && !Number.isFinite((e.crop as Raw | undefined)?.width)) delete e.crop;
    // These have no default for a place, a line or a size.
    if (["line", "arrow", "freedraw"].includes(e.type as string)) {
      e.x ??= 0;
      e.y ??= 0;
      if (!Array.isArray(e.points) || !e.points.every(point))
        e.points = [
          [0, 0],
          [e.width ?? 0, e.height ?? 0],
        ];
      if (e.type === "freedraw" && !e.simulatePressure && !Array.isArray(e.pressures)) e.simulatePressure = true;
    }
    if (e.type === "text") {
      if (!(parseFloat(e.font as string) > 0)) delete e.font;
      const sized = (e.fontSize as number) > 0;
      // With a size and a height the editor finds the line height itself.
      if (!sized && !((e.lineHeight as number) > 0)) e.lineHeight = 1.25;
      if (!sized && !e.font) e.fontSize = 20;
      if (!e.font) e.fontFamily ??= 6; // Nunito
    }
    return e as unknown as ExcalidrawElement;
  });
}

const FILLED: Raw = {
  angle: 0,
  fillStyle: "solid",
  strokeWidth: 2,
  strokeStyle: "solid",
  roughness: 1,
  opacity: 100,
  strokeColor: "#1e1e1e",
  backgroundColor: "transparent",
  isDeleted: false,
  locked: false,
  groupIds: [],
  boundElements: [],
  textAlign: "left",
  verticalAlign: "top",
  autoResize: true,
  scale: [1, 1],
  seed: 1,
  version: 1,
};
const NUMBERED = ["index", "versionNonce", "updated"];

/** The same shape without what the editor fills in when it opens it. */
export function lean(e: ExcalidrawElement): ExcalidrawElement {
  const { text } = e as { text?: string };
  return Object.fromEntries(
    Object.entries(e).filter(([key, value]) => {
      if (NUMBERED.includes(key) || (key === "originalText" && value === text)) return false;
      // An arrow without heads says so: left out, it gets one.
      if (value === null) return key === "endArrowhead";
      return !(key in FILLED) || JSON.stringify(value) !== JSON.stringify(FILLED[key]);
    }),
  ) as unknown as ExcalidrawElement;
}
