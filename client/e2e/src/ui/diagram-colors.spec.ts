// Diagrams and charts in every look a reader can choose, as the browser draws them: every word can be read on what it
// stands on, and a change of the look reaches the open artifact. The web app's page changes its look without a reload;
// the phone's page is told to (hostLook.ts). No server: the pages and the built viewer.js are given to the browser.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Frame, type Page, test } from "@playwright/test";
import { fromHost, jsCall, type HostPost } from "../../../apps/mobile/src/lib/bridge.ts";
import { buildHostHtml, hostLook } from "../../../apps/mobile/src/lib/hostHtml.ts";
import { e2eDir } from "../paths.ts";

const ORIGIN = "https://cadenza.test";
const read = (path: string) => readFileSync(join(e2eDir, "..", path), "utf8");
const tokens = read("apps/web/src/theme/tokens.gen.css");
/** The names the viewer reads, as the app sets them. */
const names = /:root \{[^}]*--cz-bg[^}]*\}/.exec(read("apps/web/src/app/app.css"))![0];

const DIAGRAMS = {
  flow: 'graph TD\n subgraph Shop\n A["Order"] -->|paid| B{"In stock?"}\n end\n B --> C[(Store)]\n B -.-> D((Wait))',
  filled: "graph LR\n A[Pale]-->B[Deep]\n style A fill:#ffe4e1\n classDef deep fill:navy\n class B deep",
  sequence:
    "sequenceDiagram\n autonumber\n actor U as Reader\n participant S as Server\n U->>+S: open\n Note over U,S: first time\n alt found\n S-->>-U: page\n else gone\n S-->>U: sorry\n end",
  class: 'classDiagram\n class Animal {\n +String name\n +run()\n }\n Animal <|-- Dog : is\n note for Dog "Good"',
  state:
    "stateDiagram-v2\n [*] --> Idle\n Idle --> Busy : work\n state Busy {\n  Load --> Save\n }\n note right of Idle : rests\n Busy --> [*]",
  er: "erDiagram\n USER ||--o{ POST : writes\n USER {\n  int id PK\n  string name\n }\n POST {\n  int id\n  string title\n }",
  gantt:
    "gantt\n title Plan\n dateFormat YYYY-MM-DD\n section Build\n Design :done, a, 2026-01-01, 9d\n Code :active, b, after a, 9d\n Fix :crit, c, after b, 9d\n section Ship\n Test :d, after c, 9d",
  pie: 'pie title Time\n "Read" : 40\n "Write" : 30\n "Talk" : 20\n "Rest" : 10',
  git: 'gitGraph\n commit id: "one"\n branch next\n commit id: "two" tag: "v1"\n checkout main\n commit id: "three" type: HIGHLIGHT\n merge next',
  mindmap: "mindmap\n root((Plan))\n  Web\n   Page\n  Phone\n   App\n  Server\n  Docs",
  timeline: "timeline\n title Years\n 2024 : Start\n 2025 : Grow : Learn\n 2026 : Ship",
  journey: "journey\n title Day\n section Morning\n  Wake: 3: Me\n  Eat: 5: Me, Cat\n section Night\n  Sleep: 4: Cat",
  quadrant:
    "quadrantChart\n title Reach\n x-axis Low --> High\n y-axis Small --> Big\n quadrant-1 Do\n quadrant-2 Plan\n quadrant-3 Drop\n quadrant-4 Ask\n One: [0.3, 0.6]",
  xy: 'xychart-beta\n title "Sales"\n x-axis [jan, feb, mar]\n y-axis "Sum" 0 --> 10\n bar [3, 6, 9]\n line [2, 5, 7]',
  own: '%%{init: {"theme": "forest"}}%%\ngraph TD\n A[Start] -->|yes| B[Ship]',
  kanban: "kanban\n todo[To do]\n  a[Write it]\n done[Done]\n  b[Read it]",
};
const chart = {
  mark: "bar",
  data: { values: ["a", "b", "c", "d"].map((k, i) => ({ k, n: i + 2 })) },
  encoding: { x: { field: "k", type: "nominal" }, y: { field: "n", type: "quantitative" }, color: { field: "k", type: "nominal" } },
};
const { k, n } = { k: { field: "k", type: "nominal" }, n: { field: "n", type: "quantitative" } };
const labelled = {
  data: chart.data,
  encoding: { x: k, y: n },
  layer: [
    { mark: "bar" },
    { mark: { type: "text", dy: -8 }, encoding: { text: n } },
    { mark: "rule", encoding: { x: null, y: { datum: 3 } } },
  ],
};
const parted = { ...chart, encoding: { y: n, column: k } };
const rows = { ...chart, encoding: { y: n, row: k } };
const wrapped = { ...chart, encoding: { y: n, facet: k } };
const top = { data: chart.data, facet: { column: k }, spec: { mark: "bar", encoding: { y: n } } };
const wide = { ...parted, width: 45 };
const facets = { parted, rows, wrapped, top, wide };
const slots = [
  ...Object.entries(DIAGRAMS).map(([name, mermaid]) => ({ name, block: "diagram", label: name, value: { mermaid } })),
  ...Object.entries({ chart, labelled, ...facets }).map(([name, value]) => ({ name, block: "chart", label: name, value })),
];
const attachments = [{ index: 0, data: { template: "test", slots } }];

interface Found {
  looks: number;
  /** Every word that can't be read, with where it is. */
  faint: string[];
  /** The border of the first box, in the theme's accent. */
  border: string;
}

/** A collapsed SVG can still have paths and text ranges. Each cell must show its own bar. */
function checkFacets(names: string[]) {
  for (const name of names) {
    const svg = document.querySelector(`[data-slot="${name}"] svg`);
    if (!svg) throw new Error(`${name}: not drawn`);
    const view = svg.getBoundingClientRect();
    const cells = [...svg.querySelectorAll(".mark-rect.role-mark")].filter((cell) => {
      const bar = cell.querySelector("path");
      if (!bar || !bar.checkVisibility({ opacityProperty: true, visibilityProperty: true })) return false;
      const b = bar.getBoundingClientRect();
      return Math.min(b.right, view.right) > Math.max(b.left, view.left) && Math.min(b.bottom, view.bottom) > Math.max(b.top, view.top);
    });
    if (!view.width || !view.height || cells.length !== 4) {
      throw new Error(`${name}: ${view.width}×${view.height}, ${cells.length} visible cells`);
    }
  }
}

/** Runs in the page: measures every word of the drawings against the shapes behind it. */
function measure(): Omit<Found, "looks"> {
  type C = [number, number, number, number];
  const parse = (css: string): C => {
    const n = (css.match(/-?[\d.]+(?:e-?\d+)?/g) ?? []).map(Number);
    if (css === "none" || css === "transparent" || n.length < 3) return [0, 0, 0, 0];
    const k = css.startsWith("color(") ? 255 : 1;
    return [n[0]! * k, n[1]! * k, n[2]! * k, n[3] ?? 1];
  };
  const over = (top: C, part: number, under: C): C => {
    const a = top[3] * part;
    return [0, 1, 2].map((i) => top[i]! * a + under[i]! * (1 - a)).concat(1) as C;
  };
  const light = (c: C) => {
    const [r, g, b] = c.slice(0, 3).map((v) => (v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4));
    return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
  };
  const contrast = (a: C, b: C) => (Math.max(light(a), light(b)) + 0.05) / (Math.min(light(a), light(b)) + 0.05);
  const page = parse(getComputedStyle(document.body).backgroundColor);
  const faint: string[] = [];
  for (const slot of document.querySelectorAll<HTMLElement>(".cz-slot")) {
    const svg = slot.querySelector<SVGSVGElement>("svg");
    if (!svg) {
      faint.push(`${slot.dataset.slot}: not drawn`);
      continue;
    }
    const all = [...svg.querySelectorAll("*")];
    const shapes = all.filter((el) => el instanceof SVGGeometryElement && !el.closest("defs,marker,clipPath")) as SVGGeometryElement[];
    const place = new Map(all.map((el, i) => [el, i]));
    const words = document.createTreeWalker(svg, NodeFilter.SHOW_TEXT);
    const sections: string[] = [];
    let count = 0;
    while (words.nextNode()) {
      const el = words.currentNode.parentElement!;
      const text = words.currentNode.nodeValue!.trim();
      if (!text || el.closest("style,title,desc,defs")) continue;
      // Mermaid puts an unconditional foreignObject first. Firefox also gives the unpainted fallback a range.
      if (el.closest("switch > foreignObject:first-child ~ *")) continue;
      const range = document.createRange();
      range.selectNodeContents(words.currentNode);
      const box = range.getBoundingClientRect();
      if (!box.width || getComputedStyle(el).visibility === "hidden") continue;
      count++;
      if (slot.dataset.slot === "journey" && (text === "Morning" || text === "Night")) sections.push(text);
      const [x, y] = [box.x + box.width / 2, box.y + box.height / 2];
      let under = over(parse(getComputedStyle(svg).backgroundColor), 1, page);
      for (const shape of shapes) {
        if (place.get(shape)! > place.get(el)!) break;
        const at = shape.getScreenCTM();
        if (!at || !shape.isPointInFill(new DOMPoint(x, y).matrixTransform(at.inverse()))) continue;
        const css = getComputedStyle(shape);
        if (css.visibility === "hidden" || css.display === "none") continue;
        under = over(parse(css.fill), Number(css.fillOpacity) * Number(css.opacity), under);
      }
      const html = !(el instanceof SVGElement);
      if (html) {
        const boxes: HTMLElement[] = [];
        for (let at: Element | null = el; at instanceof HTMLElement; at = at.parentElement) boxes.unshift(at);
        for (const at of boxes) under = over(parse(getComputedStyle(at).backgroundColor), 1, under);
      }
      // The number of a message stands on a dot that is a marker, not a shape of its own.
      const dot = el.closest(".sequenceNumber") && svg.querySelector('[id$="-sequencenumber"] circle');
      if (dot) under = over(parse(getComputedStyle(dot).fill), 1, under);
      const css = getComputedStyle(el);
      const ratio = contrast(over(parse(html ? css.color : css.fill), 1, under), under);
      if (ratio < 4.4) faint.push(`${slot.dataset.slot}: "${text}" ${ratio.toFixed(2)}`);
    }
    if (slot.dataset.slot === "journey" && sections.join() !== "Morning,Night") faint.push(`journey: measured ${sections.join()}`);
    if (!count) faint.push(`${slot.dataset.slot}: no words`);
    // The dates under a plan have room between them.
    const dates = [...svg.querySelectorAll(".grid .tick text")].map((t) => t.getBoundingClientRect());
    if (dates.some((d, i) => i > 0 && d.left < dates[i - 1]!.right)) faint.push(`${slot.dataset.slot}: dates run into one another`);
    const line = svg.querySelector(".flowchart-link");
    const behind = over(parse(getComputedStyle(svg).backgroundColor), 1, page);
    if (line && contrast(parse(getComputedStyle(line).stroke), behind) < 3) faint.push(`${slot.dataset.slot}: its lines can't be seen`);
  }
  const node = document.querySelector('[data-slot="flow"] .node rect, [data-slot="flow"] .node path');
  return { faint, border: node ? getComputedStyle(node).stroke : "" };
}

/** Marks what is drawn now, so that `drawnAgain` can tell the new drawings from it. */
const mark = (frame: Frame) =>
  frame.evaluate(() => document.querySelectorAll(".cz-slot svg:first-of-type").forEach((s) => s.setAttribute("data-old", "")));
const drawnAgain = (frame: Frame) =>
  frame.waitForFunction(
    (n) =>
      document.querySelectorAll('[class$="-canvas"] svg:not([data-old]), .vega-embed svg:not([data-old])').length >= n &&
      !document.querySelector("svg[data-old]"),
    slots.length,
    { timeout: 20_000 },
  );

async function checkAll(frame: Frame, looks: { name: string; wear: () => Promise<unknown> }[]) {
  const faint: string[] = [];
  const borders = new Set<string>();
  await drawnAgain(frame);
  for (const look of looks) {
    await mark(frame);
    await look.wear();
    await drawnAgain(frame);
    await frame.evaluate(checkFacets, Object.keys(facets));
    const found = await frame.evaluate(measure);
    if (process.env.CADENZA_SHOTS)
      await frame.locator("body").screenshot({ path: join(process.env.CADENZA_SHOTS, `diagrams-${look.name.replace(/\W+/g, "-")}.png`) });
    faint.push(...found.faint.map((f) => `${look.name}: ${f}`));
    borders.add(found.border);
  }
  expect(faint).toEqual([]);
  return borders;
}

/** The looks in the web app's stylesheet: its schemes, and its styles with their own colors. */
const looks = [...new Set([...tokens.matchAll(/data-(scheme|style)="([a-z]+)"/g)].map((m) => `${m[1]}=${m[2]}`))].map(
  (l) => l.split("=") as [string, string],
);

for (const mode of ["light", "dark"] as const) {
  test(`the web app's drawings can be read in every ${mode} look, and change with it`, async ({ page }) => {
    test.setTimeout(180_000);
    expect(looks.length).toBeGreaterThanOrEqual(15);
    await page.setViewportSize({ width: 900, height: 14_000 });
    const other = mode === "light" ? "dark" : "light";
    await page.route(`${ORIGIN}/**`, (route) => {
      const { pathname } = new URL(route.request().url());
      if (pathname.startsWith("/viewer/"))
        return route.fulfill({ contentType: "text/javascript", body: read(`packages/viewer/dist/${pathname.slice(8)}`) });
      const body = `<!doctype html><html data-scheme="cadenza" data-mode="${other}"><meta charset="utf-8"><style>${tokens}${names}
body{margin:0;padding:1rem;background:var(--bg);color:var(--ink);font:1rem/1.5 sans-serif}</style><div id="view"></div>
<script src="/viewer/viewer.js"></script><script>CadenzaViewer.renderPost(document.getElementById("view"), ${JSON.stringify(attachments)}, { followsLook: true, resolveFile: () => Promise.reject() })</script>`;
      return route.fulfill({ contentType: "text/html", body });
    });
    await page.goto(`${ORIGIN}/`);
    const wear = (kind: string, id: string) =>
      page.evaluate(
        ([kind, id, mode]) => {
          const root = document.documentElement;
          root.setAttribute("data-mode", mode);
          root.setAttribute("data-style", kind === "style" ? id : "terminal");
          root.setAttribute("data-scheme", kind === "scheme" ? id : "cadenza");
        },
        [kind, id, mode] as const,
      );
    const borders = await checkAll(
      page.mainFrame(),
      looks.map(([kind, id]) => ({ name: `${kind} ${id} ${mode}`, wear: () => wear(kind, id) })),
    );
    expect([...borders].filter((b) => !b.startsWith("rgb("))).toEqual([]);
    expect(borders.size, "boxes in each look's own accent").toBeGreaterThanOrEqual(12);
  });
}

async function openPhone(page: Page): Promise<Frame> {
  await page.setViewportSize({ width: 412, height: 14_000 });
  let ready = () => {};
  const loaded = new Promise<void>((done) => (ready = done));
  const call = (...args: Parameters<typeof jsCall>) => page.mainFrame().evaluate(jsCall(...args));
  await page.exposeFunction("toApp", async (raw: string) => {
    const m = fromHost(raw, "k");
    if (m?.type === "ready") ready();
    if (m?.type === "part") await call("part", m.name, read(`packages/viewer/dist/viewer-${m.name}.js`));
  });
  await page.addInitScript(() =>
    Object.assign(window, { ReactNativeWebView: { postMessage: (window as unknown as { toApp: unknown }).toApp } }),
  );
  await page.route(`${ORIGIN}/**`, (route) =>
    new URL(route.request().url()).pathname === "/viewer/viewer.js"
      ? route.fulfill({ contentType: "text/javascript", body: read("packages/viewer/dist/viewer.js") })
      : route.fulfill({ contentType: "text/html", body: buildHostHtml({ serverUrl: ORIGIN, theme: "light", key: "k", nonce: "n1" }) }),
  );
  await page.goto(`${ORIGIN}/`);
  await loaded;
  await call("render", [{ id: "p1", title: "Drawings", summary_html: "", attachments }] as unknown as HostPost[]);
  return page.mainFrame();
}

test("the phone's drawings change with its look, also from one dark theme to another", async ({ page }) => {
  test.setTimeout(90_000);
  const frame = await openPhone(page);
  const nord = {
    bg: "#242933",
    surface: "#393F4A",
    line: "#494E59",
    text: "#ECEFF4",
    text2: "#D8DEE9",
    muted: "#A3ADC0",
    edge: "#A3ADC0",
    mutedOnFill: "#DCE1EB",
    accent: "#88C0D0",
    good: "#A3BE8C",
    bad: "#E5A5AD",
    warn: "#EBCB8B",
    a1: "#D99A86",
    a2: "#A3BE8C",
    a3: "#C4A2BE",
  };
  const wear = (o: Parameters<typeof hostLook>[0]) => async () => {
    const { theme, css } = hostLook(o);
    await frame.evaluate(jsCall("look", theme, css));
  };
  const borders = await checkAll(frame, [
    { name: "phone dark", wear: wear({ theme: "dark" }) },
    { name: "phone nord", wear: wear({ theme: "dark", colors: nord }) },
    { name: "phone light", wear: wear({ theme: "light" }) },
  ]);
  expect([...borders]).toEqual(["rgb(165, 148, 255)", "rgb(136, 192, 208)", "rgb(91, 61, 245)"]);
});
