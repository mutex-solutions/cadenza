import type { BaseColors } from "./schemes.ts";
import { mix } from "./color.ts";

type Base = keyof BaseColors;

/** A colour mixed from two base colours: `weight` of `a`, the rest `b`. */
export interface Mix {
  a: Base;
  weight: number;
  b: Base;
}

/**
 * The colours every scheme derives from its base. Emitted as CSS color-mix() so the browser follows the scheme,
 * and computed here for the contrast check.
 */
export const MIXES = {
  sheet2: { a: "sheet", weight: 0.94, b: "ink" },
  sheet3: { a: "sheet", weight: 0.88, b: "ink" },
  line: { a: "sheet", weight: 0.86, b: "ink" },
  lineStrong: { a: "sheet", weight: 0.7, b: "ink" },
  // The edge of a field and the track of a switch that is off: a step quieter than muted text.
  edge: { a: "muted", weight: 0.85, b: "sheet" },
  pencilSoft: { a: "pencil", weight: 0.15, b: "sheet" },
  goodSoft: { a: "good", weight: 0.15, b: "sheet" },
  badSoft: { a: "bad", weight: 0.15, b: "sheet" },
  warnSoft: { a: "warn", weight: 0.15, b: "sheet" },
} as const satisfies Record<string, Mix>;

type MixName = keyof typeof MIXES;

/**
 * Every colour of a scheme in one mode: the base and the mixes, resolved to hex.
 * @internal Exported for its tests.
 */
export type ResolvedColors = BaseColors & Record<MixName, string>;

/** @internal Exported for its tests. */
export function resolve(colors: BaseColors): ResolvedColors {
  const out = { ...colors } as ResolvedColors;
  for (const [name, m] of Object.entries(MIXES) as [MixName, Mix][]) out[name] = mix(colors[m.a], m.weight, colors[m.b]);
  return out;
}
