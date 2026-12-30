// What people who hear an artifact are told of its charts and drawings, in the engines the phones draw it with.
import { expect, type Page, test } from "@playwright/test";
import type { HostPost } from "../../../apps/mobile/src/lib/bridge.ts";
import { hostLook } from "../../../apps/mobile/src/lib/hostHtml.ts";
import { cellsData } from "../../../packages/app-state/src/templates/cells.ts";
import dataReport from "../../../../internal/template/builtin/data-report.json" with { type: "json" };
import experiment from "../../../../internal/template/builtin/experiment.json" with { type: "json" };
import perfCompare from "../../../../internal/template/builtin/perf-compare.json" with { type: "json" };
import { file, FILES, Phone, picture, SIZES } from "./phone.ts";

const grid = [
  ["Month", "Read", "Write"],
  ["May", "4", "1200"],
  ["June", "6", "9"],
];
const one = grid.map((row) => row.slice(0, 2));
const chartIn = (t: { slots: { name: string; block: string }[]; example: object }) =>
  (t.example as Record<string, unknown>)[t.slots.find((s) => s.block === "chart")!.name];
const many = Array.from({ length: 60 }, (_, i) => ({ day: `D${i + 1}`, sold: i }));
const encoding = { x: { field: "day", type: "ordinal" }, y: { field: "sold", type: "quantitative" } };

/** Every kind of chart the templates and the form make, with the start of its table as it is read. */
const CHARTS: Record<string, [value: unknown, said: string[]]> = {
  before: [chartIn(perfCompare), ["before, bar chart", "run p95 ms", "before 340", "after 120"]],
  users: [chartIn(dataReport), ["users, line chart", "week users", "W1 11,920", "W2 12,210", "W3 12,840"]],
  cache: [chartIn(experiment), ["cache, bar chart", "variant ms", "no cache 42", "cache 19"]],
  bars: [cellsData({ mark: "bar", grid: one }), ["bars, bar chart", "Month Read", "May 4", "June 6"]],
  line: [cellsData({ mark: "line", grid: one }), ["line, line chart", "Month Read", "May 4", "June 6"]],
  points: [cellsData({ mark: "point", grid: one }), ["points, point chart", "Month Read", "May 4", "June 6"]],
  several: [cellsData({ mark: "bar", grid }), ["several, bar chart", "Month series value", "May Read 4", "May Write 1,200", "June Read 6"]],
  large: [
    { title: "Sold", data: { values: many }, mark: "area", encoding },
    ["Sold, area chart, first 50 of 60 rows", "day sold", "D1 0", "D2 1"],
  ],
  pie: [
    { data: { values: many.slice(1, 3) }, mark: "arc", encoding: { theta: encoding.y, color: encoding.x } },
    ["pie, pie chart", "day sold", "D2 1", "D3 2"],
  ],
};
const names = Object.keys(CHARTS);
const slots = names.map((name) => ({ name, label: name, block: "chart", value: CHARTS[name]![0] }));
const POST = [{ index: 0, data: { template: "test", slots } }];

async function drawn(page: Page) {
  const phone = new Phone(page, SIZES.phone);
  await phone.open(POST);
  for (const name of names) {
    const slot = phone.web.locator(`[data-slot="${name}"]`);
    await slot.scrollIntoViewIfNeeded();
    await expect(slot.locator(".cz-chart-canvas svg .role-mark").first()).toBeVisible({ timeout: 20_000 });
  }
  return phone;
}

test("each kind of chart is read as its title, its kind and its values, and its picture isn't", async ({ page, browserName }) => {
  const phone = await drawn(page);
  for (const name of names) {
    const [caption, ...rows] = CHARTS[name]![1];
    const slot = phone.web.locator(`[data-slot="${name}"]`);
    // Playwright's tree of roles and names, the same in both engines.
    const table = slot.getByRole("table", { name: caption!, exact: true });
    await expect(table).toHaveCount(1);
    const read = table.getByRole("row");
    for (const [i, row] of rows.entries()) await expect(read.nth(i)).toHaveAccessibleName(row);
    expect(await read.count()).toBe(name === "large" ? 51 : await slot.locator("tr").count());
    await expect(slot.locator(".cz-chart-canvas[role], .cz-chart-canvas[aria-label]")).toHaveCount(0);
    const tree = await slot.ariaSnapshot();
    expect(tree).toContain(`heading "${name}"`);
    expect(tree).not.toMatch(/graphics|img|document|axis/i);
  }
  if (browserName !== "chromium") return;
  // Chromium's own tree, which Android's WebView hands to TalkBack.
  const cdp = await page.context().newCDPSession(page);
  const { frameTree } = await cdp.send("Page.getFrameTree");
  const { nodes } = await cdp.send("Accessibility.getFullAXTree", { frameId: frameTree.childFrames![0]!.frame.id });
  const heard = nodes.filter((n) => !n.ignored);
  const named = (role: string) => heard.filter((n) => n.role?.value === role).map((n) => n.name?.value as string);
  expect(named("table")).toEqual(names.map((name) => CHARTS[name]![1][0]));
  expect(named("heading")).toEqual(names);
  expect(named("rowheader").slice(0, 2)).toEqual(["before", "after"]);
  expect(heard.filter((n) => /graphics|svg|image/i.test(String(n.role?.value)))).toEqual([]);
});

test("a chart drawn again in another look stays silent, and its table takes no room, no Tab stop and no part in a copy", async ({
  page,
}) => {
  const phone = await drawn(page);
  const slot = phone.web.locator('[data-slot="before"]');
  await slot.scrollIntoViewIfNeeded();
  await slot.locator("svg").evaluate((el) => el.setAttribute("data-old", ""));
  const { theme, css } = hostLook({ theme: "light" });
  await phone.call("look", theme, css);
  await expect(slot.locator("svg:not([data-old])")).toHaveAttribute("aria-hidden", "true");
  const words = slot.locator(".cz-chart-words");
  const size = async () => {
    const box = await words.boundingBox();
    return box && [box.width, box.height];
  };
  expect(await size()).toEqual([1, 1]);
  const height = async () => (await slot.boundingBox())!.height;
  const before = await height();
  await words.evaluate((el) => (el.style.display = "none"));
  expect(await height()).toBe(before);
  await words.evaluate((el) => (el.style.display = ""));
  expect(await slot.locator("[tabindex], a, button").count()).toBe(0);
  const copied = await phone.web.locator("#posts").evaluate((el) => {
    getSelection()!.selectAllChildren(el);
    return getSelection()!.toString();
  });
  expect(copied).toContain("before");
  expect(copied).not.toContain("bar chart");
  await page.emulateMedia({ media: "print" });
  expect(await size()).toBeNull();
});

test("a drawing is read as its words and what its arrows join", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  const shape = (id: string, text: string) => [
    { id, type: "rectangle" },
    { id: `${id}t`, type: "text", containerId: id, text },
  ];
  const arrow = { id: "r", type: "arrow", startBinding: { elementId: "a" }, endBinding: { elementId: "b" }, endArrowhead: "arrow" };
  FILES["3".repeat(64)] = JSON.stringify({ type: "excalidraw", elements: [...shape("a", "Checkout"), ...shape("b", "Payment"), arrow] });
  await phone.open([]);
  const png = picture("a");
  const info = { shapes: 1, png: png.file.sha256, svg: "d".repeat(64), svg_dark: "e".repeat(64) };
  const scene = { file: { ...file(3, "plan.excalidraw", "application/octet-stream"), drawing: info } };
  await phone.call("render", [
    { id: "p1", title: "Plan", summary: "Checkout Payment", drawing: true, attachments: [png, scene] },
  ] as unknown as HostPost[]);
  const said = "Open picture: Checkout Payment. Joined: Checkout to Payment";
  await expect(phone.web.getByRole("button", { name: said, exact: true })).toBeVisible();
});
