import mermaid from "mermaid";
import { describe, expect, it } from "vitest";
import { LOOKS, putOn } from "../test/looks.ts";
import { contrast } from "../theme-colors.ts";
import { diagramLook, namedColor, plateFor, withReadableWords } from "./diagramColors.ts";

/** What mermaid makes of the settings, with the colors it works out itself. */
function mermaidColors(el: HTMLElement): Record<string, string> {
  mermaid.initialize({ ...diagramLook(el, "graph TD; A-->B"), startOnLoad: false });
  return mermaid.mermaidAPI.getSiteConfig().themeVariables as Record<string, string>;
}

const each = (name: string, count: number, from = 0) => Array.from({ length: count }, (_, i) => name + (i + from));
/** Which words mermaid writes on which color. */
const PAIRS: [words: string[], on: string[]][] = [
  [
    [
      "textColor",
      "titleColor",
      "nodeTextColor",
      "signalTextColor",
      "loopTextColor",
      "transitionLabelColor",
      "classText",
      "taskTextOutsideColor",
    ],
    ["background", "clusterBkg", "edgeLabelBackground", "compositeBackground", "sectionBkgColor", "altSectionBkgColor", "sectionBkgColor2"],
  ],
  [
    ["primaryTextColor", "actorTextColor", "labelTextColor", "stateLabelColor", "requirementTextColor", "tagLabelColor"],
    [
      "mainBkg",
      "actorBkg",
      "labelBoxBkgColor",
      "stateBkg",
      "requirementBackground",
      "tagLabelBackground",
      "personBkg",
      "rowOdd",
      "rowEven",
    ],
  ],
  [
    ["taskTextColor", "taskTextDarkColor", "taskTextLightColor", "taskTextClickableColor"],
    ["taskBkgColor", "activeTaskBkgColor", "doneTaskBkgColor", "critBkgColor"],
  ],
  [["noteTextColor"], ["noteBkgColor"]],
  [["errorTextColor"], ["errorBkgColor"]],
  [["sequenceNumberColor"], ["signalColor"]],
  [["commitLabelColor"], ["commitLabelBackground"]],
  [["textColor"], each("fillType", 8)],
  [["pieSectionTextColor"], each("pie", 12, 1)],
  [["pieTitleTextColor", "pieLegendTextColor", "quadrantTitleFill", "quadrantXAxisTextFill"], ["background"]],
  [["quadrantPointTextFill"], each("quadrant", 4, 1).map((q) => `${q}Fill`)],
];
const SAME_NUMBER: [string, string, number][] = [
  ["cScaleLabel", "cScale", 12],
  ["gitBranchLabel", "git", 8],
];
/** Lines and shapes, which must be seen on the page. */
const SHAPES = [
  "lineColor",
  "primaryBorderColor",
  "nodeBorder",
  "actorBorder",
  "signalColor",
  "clusterBorder",
  "noteBorderColor",
  ...each("git", 8),
  ...each("pie", 12, 1),
];

describe("a diagram in the reader's theme", () => {
  it.each(LOOKS)("can be read in $name", (look) => {
    const { el, done } = putOn(look);
    const v = mermaidColors(el);
    const bad: string[] = [];
    const check = (words: string, on: string, least: number) => {
      const ratio = contrast(v[words] ?? "", v[on] ?? "");
      if (!v[words] || !v[on] || ratio < least) bad.push(`${words} ${v[words]} on ${on} ${v[on]}: ${ratio.toFixed(2)}`);
    };
    for (const [words, on] of PAIRS) for (const w of words) for (const o of on) check(w, o, 4.45);
    for (const [words, on, count] of SAME_NUMBER) for (let i = 0; i < count; i++) check(words + i, on + i, 4.45);
    for (const shape of SHAPES) check(shape, "background", 3);
    expect(bad).toEqual([]);
    done();
  });

  it("takes the theme's own accent, not a stock color", () => {
    const accents = LOOKS.map((look) => {
      const { el, done } = putOn(look);
      const { nodeBorder } = mermaidColors(el);
      done();
      return nodeBorder;
    });
    expect(new Set(accents).size).toBeGreaterThan(20);
  });

  it("leaves a diagram that names a theme or theme colors as it is", () => {
    const { el, done } = putOn(LOOKS.find((l) => l.name === "Nord, dark")!);
    const own = [
      '%%{init: {"theme": "forest"}}%%\ngraph TD; A-->B',
      "%%{init: {'themeVariables': {'lineColor': '#ff0000'}}}%%\ngraph TD; A-->B",
      "---\nconfig:\n  theme: neutral\n---\ngraph TD; A-->B",
    ];
    for (const source of own) expect(diagramLook(el, source)).toMatchObject({ theme: "dark", fontFamily: expect.any(String) as string });
    for (const source of own) expect(diagramLook(el, source).themeVariables).toBeUndefined();
    for (const source of [
      "graph TD; A[theme: dark]-->B",
      '%%{init: {"flowchart": {"curve": "step"}}}%%\ngraph TD; A-->B',
      "---\ntitle: The theme\n---\ngraph TD; A-->B",
      "%%{init: {}}%%\ngraph TD; A[theme: dark]-->B",
    ])
      expect(diagramLook(el, source).theme).toBe("base");
    done();
  });
});

describe("the page behind a diagram that names its own theme", () => {
  const plate = (look: string, source: string) => {
    const { el, done } = putOn(LOOKS.find((l) => l.name === look)!);
    const color = plateFor(el, `${source}\ngraph TD; A-->B`);
    done();
    return color;
  };
  const init = (theme: string) => `%%{init: {"theme": "${theme}"}}%%`;

  it("is light or dark as that theme is, when the reader's is not", () => {
    expect(plate("Nord, dark", init("forest"))).toBe("#ffffff");
    expect(plate("Nord, dark", "---\nconfig:\n  theme: neutral\n---")).toBe("#ffffff");
    expect(plate("Nord Light, light", init("dark"))).toBe("#333333");
    expect(plate("Nord Light, light", '%%{init: {"theme": "base", "themeVariables": {"darkMode": true}}}%%')).toBe("#333333");
  });

  it("is the reader's in every other case", () => {
    expect(plate("Nord Light, light", init("forest"))).toBe("");
    expect(plate("Nord, dark", init("dark"))).toBe("");
    expect(plate("Nord, dark", "")).toBe("");
    expect(plate("Nord, dark", "%%{init: {'themeVariables': {'lineColor': '#ff0000'}}}%%")).toBe("");
  });
});

describe("words on a color the diagram sets itself", () => {
  const colorOf = (css: string) => ({ pink: "rgb(255, 192, 203)", navy: "rgb(0, 0, 128)" })[css] ?? (css.startsWith("#") ? css : "");
  const words = (line: string) => withReadableWords(`graph TD\n A-->B\n ${line}`, colorOf).split("\n")[2]!.trim();

  it("are black or white, whichever can be read", () => {
    expect(words("style A fill:#f9f,stroke:#333")).toBe("style A fill:#f9f,stroke:#333,color:#111111");
    expect(words("classDef hot fill:navy")).toBe("classDef hot fill:navy,color:#ffffff");
    expect(words("style A stroke:#333, fill: pink;")).toBe("style A stroke:#333, fill: pink,color:#111111;");
  });

  it("are found in a diagram written on one line", () => {
    expect(withReadableWords("graph TD; A-->B; style A fill:navy; style B color:red", colorOf)).toBe(
      "graph TD; A-->B; style A fill:navy,color:#ffffff; style B color:red",
    );
  });

  it("stay as the diagram says when it says so, and without a fill", () => {
    for (const line of [
      "style A fill:#f9f,color:#00f",
      "classDef hot color:red,fill:#f96",
      "style A stroke:#333",
      "style A fill:none",
      "A[style B fill:#fff]",
    ])
      expect(words(line)).toBe(line);
  });

  it("know the names a browser knows", () => {
    const el = document.createElement("div");
    document.body.append(el);
    expect(namedColor(el)("#ff0000")).toBe("#ff0000");
    expect(el.childNodes).toHaveLength(0);
    el.remove();
  });
});
