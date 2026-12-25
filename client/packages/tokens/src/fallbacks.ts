/**
 * The stand-in for each web font while it loads: a font the device already has, stretched to the web font's width and
 * height, so text keeps its place when the real one arrives. Widths and heights are in em. A width is the average
 * advance of English text, kerning included; e2e/src/ui/fonts.spec.ts measures them again in a browser and fails when a font moved.
 */

interface Face {
  kind: "mono" | "sans" | "serif";
  ascent: number;
  descent: number;
  width: number;
  /** Average of weights 600 and 700; missing when the app shows the face in one weight. */
  bold?: number;
}

const FACES = {
  "Geist Mono": { kind: "mono", ascent: 1.005, descent: 0.295, width: 0.6, bold: 0.6 },
  "IBM Plex Mono": { kind: "mono", ascent: 1.025, descent: 0.275, width: 0.6, bold: 0.6 },
  "JetBrains Mono": { kind: "mono", ascent: 1.02, descent: 0.3, width: 0.6, bold: 0.6 },
  "Fira Code": { kind: "mono", ascent: 0.99, descent: 0.322, width: 0.6, bold: 0.6 },
  "Spline Sans Mono": { kind: "mono", ascent: 0.9635, descent: 0.2365, width: 0.6, bold: 0.6 },
  Geist: { kind: "sans", ascent: 1.005, descent: 0.295, width: 0.457, bold: 0.4841 },
  "IBM Plex Sans": { kind: "sans", ascent: 1.025, descent: 0.275, width: 0.4485, bold: 0.4665 },
  "Fira Sans": { kind: "sans", ascent: 0.935, descent: 0.265, width: 0.4562, bold: 0.4546 },
  "Atkinson Hyperlegible Next": { kind: "sans", ascent: 0.984, descent: 0.316, width: 0.4413, bold: 0.4696 },
  "Instrument Sans": { kind: "sans", ascent: 0.97, descent: 0.25, width: 0.4535, bold: 0.4676 },
  Manrope: { kind: "sans", ascent: 1.066, descent: 0.3, width: 0.4562, bold: 0.478 },
  "Plus Jakarta Sans": { kind: "sans", ascent: 1.038, descent: 0.222, width: 0.4666, bold: 0.4795 },
  Literata: { kind: "serif", ascent: 1.177, descent: 0.308, width: 0.47 },
  "Instrument Serif": { kind: "serif", ascent: 0.99, descent: 0.31, width: 0.3355 },
} as const satisfies Record<string, Face>;

export type FaceName = keyof typeof FACES;

interface DeviceFont {
  regular: readonly string[];
  bold: readonly string[];
  width: number;
  boldWidth: number;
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
    },
    { regular: ["Roboto", "Roboto-Regular"], bold: ["Roboto Bold", "Roboto-Bold"], width: 0.4425, boldWidth: 0.449 },
  ],
  serif: [{ regular: ["Times New Roman", "TimesNewRomanPSMT", "Liberation Serif"], bold: [], width: 0.4022, boldWidth: 0.4022 }],
};

// Latin and Vietnamese, what the web fonts cover: other scripts go to the device's own choice, as before.
const RANGE = "U+0-2FF,U+300-36F,U+1E00-1EFF,U+2000-206F,U+20A0-20C0,U+2122";

const standIn = (name: string, i: number) => `${name} Fallback${i ? ` ${i + 1}` : ""}`;

/** The stand-ins of a face, for a font-family list right after the face itself. */
export function fallbackFamilies(name: FaceName): string {
  return DEVICE_FONTS[FACES[name].kind].map((_, i) => `"${standIn(name, i)}"`).join(", ");
}

const percent = (n: number) => `${Number((n * 100).toFixed(2))}%`;

function fontFace(family: string, face: Face, locals: readonly string[], size: number, weight: string): string {
  // The browser scales the overrides by size-adjust too, so they are divided by it here.
  return (
    `@font-face{font-family:"${family}";font-weight:${weight};src:${locals.map((l) => `local("${l}")`).join(",")};` +
    `size-adjust:${percent(size)};ascent-override:${percent(face.ascent / size)};descent-override:${percent(face.descent / size)};` +
    `line-gap-override:0%;unicode-range:${RANGE};}`
  );
}

/** The @font-face rules of every stand-in. */
export function fallbackCss(): string {
  const lines: string[] = [];
  for (const [name, face] of Object.entries<Face>(FACES)) {
    DEVICE_FONTS[face.kind].forEach((d, i) => {
      const family = standIn(name, i);
      lines.push(fontFace(family, face, d.regular, face.width / d.width, face.bold ? "100 599" : "100 900"));
      if (face.bold) lines.push(fontFace(family, face, d.bold, face.bold / d.boldWidth, "600 900"));
    });
  }
  return lines.join("\n");
}
