// A number is shown as it was written: from the server's answer, and from a copy's page, to the words on the screen.
import { afterEach, beforeEach, expect, it } from "vitest";
import { createClient } from "@cadenza/app-transport";
import type { PostView } from "@cadenza/app-transport/api";
import { renderPost } from "./core.ts";
import { setLazyLoaders } from "./lazy.ts";
import { bootPage } from "./page.ts";
import type { AttachmentView } from "./types.ts";
import { flush, installIO, options } from "./test/setup.ts";

const NUMBERS = [
  "9007199254740993",
  "12345678901234567890",
  "123456789012345678901234567890",
  "-12345678901234567890",
  "0.12345678901234567891",
  "1234567.89012345678",
  "1e400",
  "-0",
];
const TEXTS = ["007", "1,000", "12345678901234567890"];

let handed: unknown;
beforeEach(() => {
  document.body.innerHTML = "";
  installIO(true);
  const chart = async () => ({ renderChart: async (_: HTMLElement, spec: unknown) => void (handed = spec) });
  setLazyLoaders({ chart, diagram: () => new Promise<never>(() => undefined) });
});
afterEach(() => setLazyLoaders({ chart: () => import("./lazy/chart.ts"), diagram: () => import("./lazy/diagram.ts") }));

const post = (block: string, value: string) =>
  `[{"index":0,"template":"t","data":{"template":"t","slots":[{"name":"s","block":"${block}","label":"Numbers","value":${value}}]}}]`;

/** The post as the web app and the phone get it: from the server, and on the phone once more through JSON into the page. */
async function inApp(json: string): Promise<HTMLElement> {
  const fetch = (async () =>
    new Response(`{"thread":{"id":"t_1"},"posts":[{"id":"p_1","attachments":${json}}]}`)) as typeof globalThis.fetch;
  const view = await createClient({ fetch }).call("thread-view", { params: { id: "t_1" } });
  const el = document.createElement("div");
  document.body.append(el);
  const { attachments } = (JSON.parse(JSON.stringify(view)) as { posts: PostView[] }).posts[0]!;
  renderPost(el, attachments as AttachmentView[], options());
  await flush();
  return el;
}

async function onPage(json: string): Promise<HTMLElement> {
  document.body.innerHTML = `<div id="cz-view" data-base="/p/abc" hidden></div><script type="application/json" id="cz-post">${json}</script>`;
  expect(bootPage(document, renderPost)).toBe(true);
  await flush();
  return document.getElementById("cz-view")!;
}

const words = (el: HTMLElement, at: string) => [...el.querySelectorAll(at)].map((x) => x.textContent);

for (const [where, show] of [
  ["the app", inApp],
  ["a copy's page", onPage],
] as const) {
  it(`${where}: a table shows numbers and text as they were written, numbers on the right`, async () => {
    const rows = [...NUMBERS.map((n) => `[${n}]`), ...TEXTS.map((t) => `["${t}"]`), "[1234]"];
    const el = await show(post("table", `{"columns":["N"],"rows":[${rows.join()}]}`));
    expect(words(el, "td")).toEqual([...NUMBERS, ...TEXTS, "1,234"]);
    expect([...el.querySelectorAll("td")].map((td) => td.className === "cz-num")).toEqual([
      ...NUMBERS.map(() => true),
      ...TEXTS.map(() => false),
      true,
    ]);
    const ids = await show(post("table", `{"columns":["N"],"rows":[[12345678901234567890],[5]]}`));
    expect(ids.querySelector("th")!.className).toBe("cz-num");
  });

  it(`${where}: key numbers show the number, the one before and the change as they were written`, async () => {
    const items = NUMBERS.map((n) => `{"label":"n","value":${n},"before":${n},"delta":${n},"unit":"u"}`);
    const el = await show(post("metrics", `[${items.join()},{"label":"t","value":"007"}]`));
    expect(words(el, ".cz-metric-value")).toEqual([...NUMBERS.map((n) => `${n} u`), "007"]);
    expect(words(el, ".cz-metric-change")).toEqual(NUMBERS.map((n) => `was ${n} u${n}`));
  });

  it(`${where}: a chart says the written values, and draws names in full and amounts as near as it can`, async () => {
    const values = `[{"id":12345678901234567891,"n":9007199254740993},{"id":9007199254740993,"n":5},{"id":12345678901234567890,"n":2},{"id":7,"n":1e400}]`;
    const encoding = `{"x":{"field":"id","type":"nominal"},"y":{"field":"n","type":"quantitative"}}`;
    const el = await show(post("chart", `{"mark":"bar","data":{"values":${values}},"encoding":${encoding}}`));
    expect(words(el, "tbody tr")).toEqual(["123456789012345678919007199254740993", "90071992547409935", "123456789012345678902", "71e400"]);
    const { data, encoding: drawn } = handed as { data: { values: unknown[] }; encoding: { x: { sort: unknown } } };
    expect(data.values).toEqual([
      { id: "12345678901234567891", n: 9007199254740992 },
      { id: "9007199254740993", n: 5 },
      { id: "12345678901234567890", n: 2 },
      { id: 7, n: Infinity },
    ]);
    expect(drawn.x.sort).toEqual([7, "9007199254740993", "12345678901234567890", "12345678901234567891"]);
  });

  it(`${where}: a chart whose rows are text of its own, and a block no viewer knows, show them too`, async () => {
    const spec = JSON.stringify({ mark: "bar", data: { values: `[{"id":12345678901234567890}]`, format: { type: "json" } }, encoding: {} });
    expect(words(await show(post("chart", spec)), "tbody tr")).toEqual(["12345678901234567890"]);
    const el = await show(post("sparkle", "[12345678901234567890,1e400]"));
    expect(words(el, ".cz-source")).toEqual(["[\n  12345678901234567890,\n  1e400\n]"]);
  });
}

it("the real chart writes long names in full and in their order", async () => {
  setLazyLoaders({ chart: () => import("./lazy/chart.ts"), diagram: () => new Promise<never>(() => undefined) });
  const values = `[{"id":12345678901234567891,"n":3},{"id":9007199254740993,"n":5},{"id":12345678901234567890,"n":2}]`;
  const encoding = `{"y":{"field":"id","type":"nominal"},"x":{"field":"n","type":"quantitative"}}`;
  const el = await inApp(post("chart", `{"mark":"bar","width":300,"data":{"values":${values}},"encoding":${encoding}}`));
  await expect
    .poll(() => words(el, ".role-axis-label text").filter((t) => t!.length > 9), { timeout: 20_000 })
    .toEqual(["9007199254740993", "12345678901234567890", "12345678901234567891"]);
}, 30_000);
