import { SCHEMES, STYLES } from "@cadenza/tokens";

const NAMES = ["bg", "text", "muted", "line", "surface", "accent", "good", "bad", "warn", "a1", "a2", "a3"] as const;

/** One look a reader can choose, with the colors a host sets for it. */
interface TestLook {
  name: string;
  dark: boolean;
  vars: Record<(typeof NAMES)[number], string>;
}

/** Part of a, the rest b, as the apps mix a scheme's lines and surfaces. */
function mix(a: string, part: number, b: string): string {
  const at = (hex: string, i: number) => parseInt(hex.slice(1 + 2 * i, 3 + 2 * i), 16);
  return `#${[0, 1, 2]
    .map((i) =>
      Math.round(at(a, i) * part + at(b, i) * (1 - part))
        .toString(16)
        .padStart(2, "0"),
    )
    .join("")}`;
}

const MODES = ["light", "dark"] as const;
const base = SCHEMES[0]!;

/** Every color scheme and every style with its own colors, in light and dark. */
export const LOOKS: TestLook[] = MODES.flatMap((mode) => {
  const dark = mode === "dark";
  const schemes = SCHEMES.map((s) => {
    const { bg, sheet, ink, muted, pencil, good, bad, warn, a1, a2, a3 } = s[mode].colors;
    const vars = { bg, text: ink, muted, line: mix(sheet, 0.86, ink), surface: sheet, accent: pencil, good, bad, warn, a1, a2, a3 };
    return { name: `${s[mode].name}, ${mode}`, dark, vars };
  });
  const styles = STYLES.flatMap((s) => {
    if (s.takesScheme) return [];
    const { bg, sheet, ink, muted, line, pencil } = s[mode];
    const { good, bad, warn, a1, a2, a3 } = base[mode].colors;
    return [
      {
        name: `${s.name}, ${mode}`,
        dark,
        vars: { bg, text: ink, muted, line, surface: sheet, accent: pencil, good, bad, warn, a1, a2, a3 },
      },
    ];
  });
  return [...schemes, ...styles];
});

/** An element on a page in a look. */
export function putOn(look: TestLook): { el: HTMLElement; done: () => void } {
  const page = document.createElement("div");
  page.style.backgroundColor = look.vars.bg;
  for (const name of NAMES) page.style.setProperty(`--cz-${name}`, look.vars[name]);
  const el = document.createElement("div");
  page.append(el);
  document.body.append(page);
  return { el, done: () => page.remove() };
}
