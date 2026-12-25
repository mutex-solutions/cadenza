/**
 * The stand-in for each web font while it loads: a font the device already has, stretched to the web font's width and
 * height, so text keeps its place when the real one arrives. Widths and heights are in em. A width is the average
 * advance of a text, kerning included, English unless it says otherwise; e2e/src/ui/fonts.spec.ts measures them again in a browser and fails when a font moved.
 */

interface Face {
  kind: "mono" | "sans" | "serif";
  ascent: number;
  descent: number;
  /** Regular, then 600 and 700, or one for both; only regular when the app shows no other weight. */
  width: readonly number[];
  /**
   * The same for the accented Vietnamese letters, set so that a Vietnamese sentence comes out as wide as in the web
   * font. Missing when `width` alone does that.
   */
  accented?: readonly number[];
  /** The font has only some accented letters; the rest always come from the stand-in, as large as its plain letters. */
  someAccented?: true;
}

const FACES = {
  "Geist Mono": { kind: "mono", ascent: 1.005, descent: 0.295, width: [0.6, 0.6] },
  "IBM Plex Mono": { kind: "mono", ascent: 1.025, descent: 0.275, width: [0.6, 0.6] },
  "JetBrains Mono": { kind: "mono", ascent: 1.02, descent: 0.3, width: [0.6, 0.6] },
  "Fira Code": { kind: "mono", ascent: 0.99, descent: 0.322, width: [0.6, 0.6] },
  "Spline Sans Mono": { kind: "mono", ascent: 0.9635, descent: 0.2365, width: [0.6, 0.6] },
  Geist: { kind: "sans", ascent: 1.005, descent: 0.295, width: [0.457, 0.4777, 0.4879], accented: [0.5634, 0.5617, 0.567] },
  "IBM Plex Sans": { kind: "sans", ascent: 1.025, descent: 0.275, width: [0.4485, 0.4627, 0.469], accented: [0.5284, 0.5342, 0.5401] },
  "Fira Sans": { kind: "sans", ascent: 0.935, descent: 0.265, width: [0.4562, 0.4552], accented: [0.56, 0.5482] },
  "Atkinson Hyperlegible Next": {
    kind: "sans",
    ascent: 0.984,
    descent: 0.316,
    width: [0.4413, 0.4638, 0.4742],
    accented: [0.5669, 0.5581, 0.5652],
    someAccented: true,
  },
  "Instrument Sans": {
    kind: "sans",
    ascent: 0.97,
    descent: 0.25,
    width: [0.4535, 0.4649, 0.471],
    accented: [0.5503, 0.5162, 0.5152],
    someAccented: true,
  },
  Manrope: { kind: "sans", ascent: 1.066, descent: 0.3, width: [0.4562, 0.4731, 0.4809], accented: [0.5459, 0.5467, 0.5554] },
  "Plus Jakarta Sans": { kind: "sans", ascent: 1.038, descent: 0.222, width: [0.4666, 0.4763, 0.4818], accented: [0.5384, 0.5387, 0.5436] },
  Literata: { kind: "serif", ascent: 1.177, descent: 0.308, width: [0.47] },
  "Instrument Serif": { kind: "serif", ascent: 0.99, descent: 0.31, width: [0.3355], accented: [0.4663], someAccented: true },
} as const satisfies Record<string, Face>;

/** The font-weights the n-th of a face's widths is for; the last one goes up to 900. */
const weights = (n: number, count: number) => `${n ? 500 + n * 100 : 100} ${n === count - 1 ? 900 : 599 + n * 100}`;

export type FaceName = keyof typeof FACES;

interface DeviceFont {
  regular: readonly string[];
  bold: readonly string[];
  width: number;
  boldWidth: number;
  /** Width of the accented Vietnamese letters, regular and bold; Roboto's are set to give a sentence the right width. */
  accented?: readonly number[];
}

// Each entry is one width: macOS and iOS, Linux and Android share the first monospace one, Windows has Consolas.
// Full and PostScript names, because Safari knows a face by the second.
const DEVICE_FONTS: Record<Face["kind"], readonly DeviceFont[]> = {
  mono: [
    {
      regular: ["Menlo", "Menlo-Regular", "DejaVu Sans Mono", "Liberation Mono", "Droid Sans Mono"],
      bold: ["Menlo Bold", "Menlo-Bold", "DejaVu Sans Mono Bold", "Liberation Mono Bold", "Droid Sans Mono"],
      width: 0.6,
      boldWidth: 0.6,
    },
    { regular: ["Consolas"], bold: ["Consolas Bold", "Consolas-Bold"], width: 0.5498, boldWidth: 0.5498 },
  ],
  sans: [
    {
      regular: ["Arial", "ArialMT", "Liberation Sans"],
      bold: ["Arial Bold", "Arial-BoldMT", "Liberation Sans Bold"],
      width: 0.445,
      boldWidth: 0.479,
      accented: [0.5801, 0.6084],
    },
    {
      regular: ["Roboto", "Roboto-Regular"],
      bold: ["Roboto Bold", "Roboto-Bold"],
      width: 0.4425,
      boldWidth: 0.449,
      accented: [0.5509, 0.5431],
    },
  ],
  serif: [
    {
      regular: ["Times New Roman", "TimesNewRomanPSMT", "Liberation Serif"],
      bold: [],
      width: 0.4022,
      boldWidth: 0.4022,
      accented: [0.4817],
    },
  ],
};

// Latin and Vietnamese, what the web fonts cover: other scripts go to the device's own choice, as before.
const RANGE = "U+0-2FF,U+300-36F,U+1E00-1EFF,U+2000-206F,U+20A0-20C0,U+2122";
const SOME_ACCENTED = "U+C0-FD,U+102-103,U+110-111,U+128-129,U+168-169,U+1A0-1B0";
const ACCENTED = `${SOME_ACCENTED},U+1EA0-1EF9`;

const standIn = (name: string, i: number) => `${name} Fallback${i ? ` ${i + 1}` : ""}`;

/** The stand-ins of a face, for a font-family list right after the face itself. */
export function fallbackFamilies(name: FaceName): string {
  return DEVICE_FONTS[FACES[name].kind].map((_, i) => `"${standIn(name, i)}"`).join(", ");
}

const percent = (n: number) => `${Number((n * 100).toFixed(2))}%`;

function fontFace(family: string, face: Face, locals: readonly string[], size: number, weight: string, range = RANGE): string {
  // The browser scales the overrides by size-adjust too, so they are divided by it here.
  return (
    `@font-face{font-family:"${family}";font-weight:${weight};src:${locals.map((l) => `local("${l}")`).join(",")};` +
    `size-adjust:${percent(size)};ascent-override:${percent(face.ascent / size)};descent-override:${percent(face.descent / size)};` +
    `line-gap-override:0%;unicode-range:${range};}`
  );
}

/** The @font-face rules of every stand-in. */
export function fallbackCss(): string {
  const lines: string[] = [];
  for (const [name, face] of Object.entries<Face>(FACES)) {
    DEVICE_FONTS[face.kind].forEach((d, i) => {
      const rule = (n: number, size: number, range?: string) =>
        lines.push(fontFace(standIn(name, i), face, n ? d.bold : d.regular, size, weights(n, face.width.length), range));
      face.width.forEach((width, n) => rule(n, width / (n ? d.boldWidth : d.width)));
      // After the rules above: of two rules with the same letter, the later one counts.
      const [regular, bold] = d.accented ?? [];
      const range = face.someAccented ? SOME_ACCENTED : ACCENTED;
      face.accented?.forEach((width, n) => rule(n, width / ((n ? bold : regular) ?? width), range));
    });
  }
  return lines.join("\n");
}
