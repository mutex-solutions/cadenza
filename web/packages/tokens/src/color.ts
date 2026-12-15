/** Colour arithmetic for the contrast check: parse, mix like CSS color-mix() in sRGB, and WCAG contrast. */

type RGB = readonly [number, number, number];

/**
 * Parses #RRGGBB. Throws on anything else, so a typo in a scheme fails the build.
 * @internal Exported for its tests.
 */
export function parseHex(hex: string): RGB {
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(hex);
  if (!m) throw new Error(`not a #RRGGBB colour: ${hex}`);
  return [parseInt(m[1] as string, 16), parseInt(m[2] as string, 16), parseInt(m[3] as string, 16)];
}

function toHex(c: RGB): string {
  return (
    "#" +
    c
      .map((v) => Math.round(v).toString(16).padStart(2, "0"))
      .join("")
      .toUpperCase()
  );
}

/** The colour CSS gives for `color-mix(in srgb, a <weight*100>%, b)`. */
export function mix(a: string, weight: number, b: string): string {
  const x = parseHex(a);
  const y = parseHex(b);
  return toHex([0, 1, 2].map((i) => (x[i] as number) * weight + (y[i] as number) * (1 - weight)) as unknown as RGB);
}

function channel(v: number): number {
  const s = v / 255;
  return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
}

function luminance(hex: string): number {
  const [r, g, b] = parseHex(hex);
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b);
}

/**
 * WCAG 2 contrast ratio between two colours, from 1 to 21.
 * @internal Exported for its tests.
 */
export function contrast(a: string, b: string): number {
  const la = luminance(a);
  const lb = luminance(b);
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}
