/**
 * The colors a diagram is drawn with: the reader's theme, given to mermaid's "base" theme by the names it knows. A
 * diagram that names a theme or theme colors itself keeps them, on mermaid's stock light or dark.
 */
import type { MermaidConfig } from "mermaid";
import { parseColor, textOn, themeColors, type ThemeColors } from "../theme-colors.ts";

const NAMES_THEME = /(?:^|[\s{,"'])theme(?:Variables|CSS)?["']?\s*:/;
const THEME = /(?:^|[\s{,"'])theme["']?\s*:\s*["']?([\w-]+)/;

/** A diagram's own settings that name a theme or its colors, from an init line or the YAML before the diagram. */
function ownTheme(source: string): string {
  const lines = source.trimStart().split("\n");
  const end = lines[0]?.trim() === "---" ? lines.findIndex((line, i) => i > 0 && line.trim() === "---") : -1;
  const inits = source.split("%%{").slice(1);
  return [...lines.slice(0, Math.max(0, end)), ...inits.map((rest) => rest.split("}%%", 1)[0] ?? "")]
    .filter((part) => NAMES_THEME.test(part))
    .join("\n");
}

/**
 * The page a diagram's own theme was made for, when the reader's is the other one: its lines are black, or pale, and
 * would be lost there.
 */
export function plateFor(el: HTMLElement, source: string): string {
  const own = ownTheme(source);
  const name = THEME.exec(own)?.[1];
  if (!name) return "";
  const dark = name.includes("dark") || /darkMode["']?\s*:\s*true/.test(own);
  return dark === themeColors(el).dark ? "" : dark ? "#333333" : "#ffffff";
}

const numbered = (name: string, count: number, color: (i: number) => string) =>
  Object.fromEntries(Array.from({ length: count }, (_, i) => [name + i, color(i)]));

const hueOf = (c: ThemeColors) => (i: number) => c.hues[i % c.hues.length] ?? c.ink;

/** Mermaid's names for pages, boxes, lines, sequences and plans. */
function surfaceVariables(c: ThemeColors): Record<string, unknown> {
  const { bg, ink, muted, line, surface } = c;
  const hue = hueOf(c);
  const [box, note, bad] = [c.tint(hue(0)), c.tint(c.warn), c.tint(c.bad)];
  const soft = c.tint(hue(0), 0.4);
  return {
    darkMode: c.dark,
    background: bg,
    dropShadow: "none",
    // Boxes, their borders and the lines between them.
    primaryColor: box,
    primaryTextColor: ink,
    primaryBorderColor: hue(0),
    nodeBorder: hue(0),
    // Mermaid would paint the borders of boxes as a blend of two colors.
    useGradient: false,
    secondaryColor: surface,
    secondaryTextColor: ink,
    secondaryBorderColor: muted,
    tertiaryColor: surface,
    tertiaryTextColor: ink,
    tertiaryBorderColor: line,
    textColor: ink,
    titleColor: ink,
    lineColor: muted,
    arrowheadColor: muted,
    edgeLabelBackground: bg,
    clusterBkg: surface,
    clusterBorder: muted,
    noteBkgColor: note,
    noteTextColor: ink,
    noteBorderColor: hue(1),
    errorBkgColor: bad,
    errorTextColor: ink,
    // Sequences, states, classes, tables.
    signalColor: ink,
    actorLineColor: muted,
    activationBkgColor: soft,
    activationBorderColor: hue(0),
    sequenceNumberColor: bg,
    compositeBackground: bg,
    altBackground: surface,
    stateLabelColor: ink,
    rowOdd: bg,
    rowEven: surface,
    attributeBackgroundColorOdd: bg,
    attributeBackgroundColorEven: surface,
    relationLabelBackground: bg,
    // Plans over time.
    sectionBkgColor: surface,
    sectionBkgColor2: surface,
    altSectionBkgColor: bg,
    excludeBkgColor: surface,
    gridColor: line,
    taskBkgColor: box,
    taskBorderColor: hue(0),
    activeTaskBkgColor: soft,
    activeTaskBorderColor: hue(0),
    doneTaskBkgColor: surface,
    doneTaskBorderColor: muted,
    critBkgColor: bad,
    critBorderColor: c.bad,
    todayLineColor: c.bad,
    vertLineColor: hue(1),
    taskTextClickableColor: ink,
  };
}

/** Mermaid's names for things told apart by color. */
function seriesVariables(c: ThemeColors): Record<string, unknown> {
  const { bg, ink, muted, line, surface } = c;
  const hue = hueOf(c);
  const soft = (i: number) => c.tint(hue(i), 0.4);
  return {
    // Filled softly under text, in full color where they are lines.
    ...numbered("cScale", 12, soft),
    ...numbered("cScaleInv", 12, hue),
    ...numbered("cScalePeer", 12, hue),
    ...numbered("cScaleLabel", 12, () => ink),
    ...numbered("fillType", 8, (i) => c.tint(hue(i), 0.25)),
    ...numbered("actor", 6, hue),
    ...numbered("git", 8, hue),
    ...numbered("gitInv", 8, () => ink),
    ...numbered("gitBranchLabel", 8, () => bg),
    commitLabelColor: ink,
    commitLabelBackground: bg,
    // In full color, as a chart's: soft ones can't be told apart on a dark page.
    ...numbered("pie", 13, (i) => hue(i + 7)), // pie1 is the first
    pieSectionTextColor: bg,
    pieStrokeColor: bg,
    pieOuterStrokeColor: line,
    pieOpacity: "1",
    ...numbered("venn", 9, (i) => hue(i + 7)),
    ...Object.fromEntries(
      [1, 2, 3, 4].flatMap((i) => [
        [`quadrant${i}Fill`, c.tint(hue(i - 1), 0.1)],
        [`quadrant${i}TextFill`, ink],
      ]),
    ),
    quadrantPointFill: hue(0),
    xyChart: { backgroundColor: bg, plotColorPalette: c.hues.join(",") },
    radar: { graticuleColor: muted },
    cynefin: Object.fromEntries(
      ["complex", "complicated", "chaotic", "clear", "confusion"].map((name, i) => [`${name}Bg`, c.tint(hue(i))]),
    ),
    archEdgeColor: muted,
    archEdgeArrowColor: muted,
    archGroupBorderColor: muted,
    ...Object.fromEntries(
      ["Ui", "Processor", "ReadModel", "Command", "Event"].flatMap((name, i) => [
        [`em${name}Fill`, soft(i)],
        [`em${name}Stroke`, hue(i)],
      ]),
    ),
    emSwimlaneBackgroundOdd: surface,
    emSwimlaneBackgroundStroke: line,
  };
}

/**
 * What mermaid colors without asking its theme: a mind map's lines are as pale as its boxes, a journey's names are gray,
 * a plan's grid is as strong as its words, the words on a class diagram's lines stand on a box's color.
 */
const extraCss = (c: ThemeColors) => {
  const edge = (x: string, y: string) => `drop-shadow(${x} ${y} 0 ${c.bg})`;
  return [
    ...Array.from({ length: 12 }, (_, i) => `.section-edge-${i - 1}{stroke:${c.hues[i % c.hues.length]}}`),
    `.legend{fill:${c.ink}}`,
    `.grid .tick{stroke:none}.grid .tick line{stroke:${c.line}}`,
    `.edgeLabel .label rect{fill:${c.bg}}.labelBkg,.edgeLabel .label span{background:${c.bg}}`,
    // A line over bars, which can be as light as they are, gets an edge in the page's color.
    `[class^="line-plot"] path{filter:${edge("2px", "0")} ${edge("-2px", "0")} ${edge("0", "2px")} ${edge("0", "-2px")}}`,
  ].join("");
};

/** The part of mermaid's settings that says how a diagram looks on the screen around `el`. */
export function diagramLook(el: HTMLElement, source: string): MermaidConfig {
  const view = el.ownerDocument.defaultView;
  const fontFamily = (view?.getComputedStyle(el).fontFamily ?? "").replace(/[^A-Za-z0-9 ,'"_.-]/g, "") || "system-ui, sans-serif";
  const c = themeColors(el);
  if (ownTheme(source)) return { theme: c.dark ? "dark" : "default", fontFamily };
  return { theme: "base", themeVariables: { ...surfaceVariables(c), ...seriesVariables(c) }, themeCSS: extraCss(c), fontFamily };
}

/** One `style` or `classDef` statement with its colors. */
const STYLED = /((?:^|;)[^\S\n]*(?:style|classDef)[^\S\n]+[^\s:]+[^\S\n]+)([^\n;]+)/gm;

/**
 * A diagram that fills a box and says nothing of its words gets black or white words there, whichever can be read: the
 * theme's own were chosen for the theme's boxes.
 */
export function withReadableWords(source: string, colorOf: (css: string) => string): string {
  return source.replace(STYLED, (all, start: string, styles: string) => {
    const fill = /(?:^|,)\s*fill\s*:\s*(#[\da-f]{3}(?:[\da-f]{3})?|[a-z]+)\s*(?:,|$)/i.exec(styles)?.[1];
    if (!fill || /(?:^|,)\s*color\s*:/i.test(styles)) return all;
    const color = colorOf(fill);
    return parseColor(color) ? `${start}${styles.trimEnd()},color:${textOn(color)}` : all;
  });
}

/** What a browser makes of a color's name. */
export function namedColor(el: HTMLElement): (css: string) => string {
  return (css) => {
    if (parseColor(css)) return css;
    const probe = el.appendChild(el.ownerDocument.createElement("i"));
    probe.style.color = css;
    // A name the browser does not know leaves the color as it was: not one of the diagram's.
    const color = probe.style.color ? (el.ownerDocument.defaultView?.getComputedStyle(probe).color ?? "") : "";
    probe.remove();
    return color;
  };
}
