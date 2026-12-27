import { mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";
import type { App } from "../src/app.ts";
import { e2eDir } from "../src/paths.ts";
import { sessions } from "../src/scenario.ts";

// An agent's web page in the real app: drawn in the page, as tall as what it shows, as its author made it.

const sample = (name: string) => readFileSync(join(e2eDir, "src/ui/pages", `${name}.html`), "utf8");
/** Where pictures go when CADENZA_SHOTS names a folder. */
const SHOTS = process.env.CADENZA_SHOTS;

async function open(app: App, page: Page, files: Record<string, string>, ask?: string): Promise<void> {
  const machine = app.agentMachine("s1");
  const paths = [];
  for (const [name, content] of Object.entries(files)) paths.push(await machine.file(sessions.s1, name, content));
  const { thread } = await machine.json<{ thread: string }>(sessions.s1, [
    "post",
    "--new",
    "--title",
    "A web page",
    "--summary",
    "The **summary** of the post, as Markdown, above the page.",
    ...(ask ? ["--ask", ask] : []),
    ...paths,
  ]);
  await page.goto(`/t/${thread}`);
  await expect(page.locator(".cz-page iframe")).toHaveCount(1);
  await expect(page.locator(".cz-page.cz-measuring")).toHaveCount(0);
}

const agent = (page: Page) => page.frames().find((f) => f.parentFrame() === page.mainFrame())!;
const inside = (page: Page) =>
  agent(page).evaluate(() => ({
    bg: getComputedStyle(document.documentElement).backgroundColor,
    color: getComputedStyle(document.body).color,
    font: getComputedStyle(document.body).fontFamily,
    need: (document.scrollingElement ?? document.documentElement).scrollHeight,
    room: window.innerHeight,
    title: document.title,
  }));

test("a web page is part of the artifact, as tall as what it shows and as its author made it, on a dark screen too", async ({
  app,
  page,
}) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await open(app, page, { "report.html": sample("report") });
  const frame = page.locator(".cz-page iframe");
  const [i, box] = [await inside(page), (await frame.boundingBox())!];
  // Nothing of the app's theme is put on it: the browser's black on white.
  expect({ bg: i.bg, color: i.color }).toEqual({ bg: "rgba(0, 0, 0, 0)", color: "rgb(0, 0, 0)" });
  // As tall as what it shows: nothing scrolls inside, no border, no bar, nothing to choose.
  expect(i.need).toBeLessThanOrEqual(i.room + 1);
  expect(Math.abs(box.height - i.need)).toBeLessThanOrEqual(1);
  // Only the comment button shows beside it.
  const others = page.locator(".cz-page-line > :not(.cz-comment)");
  await expect(others).toHaveCount(1);
  await expect(others).toBeHidden();
  expect(await page.locator(".cz-webpage").evaluate((el) => getComputedStyle(el).borderTopWidth)).toBe("0px");
});

test("a page that uses the theme's variables matches the app, and follows light and dark while it is open", async ({ app, page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await open(app, page, { "plan.html": sample("variables") });
  // What a box of the app's own is drawn with.
  const surface = () =>
    page.evaluate(() => {
      const probe = document.createElement("span");
      probe.style.color = "var(--_surface)";
      document.querySelector(".cz-page")!.append(probe);
      const color = getComputedStyle(probe).color;
      probe.remove();
      return color;
    });
  const card = () => agent(page).evaluate(() => getComputedStyle(document.querySelector(".card")!).backgroundColor);
  const light = await card();
  expect(light).toBe(await surface());
  await agent(page).evaluate(() => (document.title = "kept"));
  await page.emulateMedia({ colorScheme: "dark" });
  await expect.poll(card).not.toBe(light);
  expect(await card()).toBe(await surface());
  expect((await inside(page)).title).toBe("kept");
});

// A template with every kind of part, for the pictures.
const ALL_PARTS = {
  name: "all-parts",
  use_for: "Every kind of part at once.",
  guide: "For comparing looks.",
  slots: [
    { name: "text", block: "text", label: "Text", required: true },
    { name: "numbers", block: "metrics", label: "Numbers" },
    { name: "table", block: "table", label: "Table" },
    { name: "code", block: "code", label: "Code" },
    { name: "diagram", block: "diagram", label: "Diagram" },
    { name: "page", block: "webpage", label: "Web page" },
  ],
  example: {},
};
/** What fills it; the web page is one of the sample pages. */
const allParts = (page: unknown) => ({
  text: "A paragraph of **Markdown** with `code`, a [link](https://example.org) and a list:\n\n- one\n- two\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n\n> A quote.",
  numbers: [
    { label: "p95", value: 120, unit: "ms" },
    { label: "Errors", value: 3 },
  ],
  table: {
    columns: ["Service", "State"],
    rows: [
      ["api", "ok"],
      ["worker", "slow"],
    ],
  },
  code: { language: "ts", code: 'const retry = 5;\nexport function pool() {\n  return "blue";\n}' },
  diagram: { mermaid: "graph LR\n A[Copy]-->B[Switch]-->C[Remove]" },
  page,
});

// Pictures for the eye: a filled template, Markdown, code, a table, a diagram and a web page in one artifact.
if (SHOTS)
  for (const mode of ["light", "dark"] as const)
    for (const scheme of ["cadenza", "nord"])
      for (const width of [390, 1440])
        test(`pictures: the app ${scheme} ${mode} ${width}`, async ({ app, page }) => {
          test.setTimeout(120_000);
          mkdirSync(SHOTS, { recursive: true });
          await page.setViewportSize({ width, height: 900 });
          await page.addInitScript((look) => localStorage.setItem("cadenza.look", JSON.stringify(look)), {
            style: "terminal",
            scheme,
            font: "geist",
            appearance: mode,
          });
          const m = app.agentMachine("s1");
          const s = sessions.s1;
          const data = allParts({ file: await m.file(s, "plan.html", sample("variables")) });
          const template = ALL_PARTS;
          await m
            .json(s, ["add-template", await m.file(s, "all-parts.json", JSON.stringify({ ...template, example: data }))])
            .catch(() => undefined);
          const { thread } = await m.json<{ thread: string }>(s, [
            "post",
            "--new",
            "--title",
            `All parts ${scheme} ${mode} ${width}`,
            "--summary",
            "The summary, **Markdown** too.",
            "--template",
            "all-parts",
            "--data",
            JSON.stringify(data),
          ]);
          await page.goto(`/t/${thread}`);
          await page.locator(".cz-page").scrollIntoViewIfNeeded();
          await expect(page.locator(".cz-page iframe")).toHaveCount(1);
          await expect(page.locator(".cz-page.cz-measuring")).toHaveCount(0);
          await expect(page.locator(".cz-diagram svg")).toBeVisible();
          await page.screenshot({ path: join(SHOTS, `app-parts-${width}-${scheme}-${mode}.png`), fullPage: true, animations: "disabled" });
          for (const name of ["report", "dashboard", "dark-design", "wide-table"]) {
            const { thread: t } = await m.json<{ thread: string }>(s, [
              "post",
              "--new",
              "--title",
              `${name} ${scheme} ${mode} ${width}`,
              await m.file(s, `${name}.html`, sample(name)),
            ]);
            await page.goto(`/t/${t}`);
            await page.locator(".cz-page").scrollIntoViewIfNeeded();
            await expect(page.locator(".cz-page iframe")).toHaveCount(1);
            await expect(page.locator(".cz-page.cz-measuring")).toHaveCount(0);
            await page.screenshot({
              path: join(SHOTS, `app-${name}-${width}-${scheme}-${mode}.png`),
              fullPage: true,
              animations: "disabled",
            });
          }
        });

test("file arrows line up with the question bar and a lone question leaves room for the HTML heading", async ({ app, page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await open(
    app,
    page,
    { "plan.html": "<h1>Our plan</h1>", "cost.csv": "item,cost\nrail,12" },
    JSON.stringify([{ text: "Keep this heading?", at: "file:1" }]),
  );
  const steps = page.locator(".cz-qbar-steps");
  await expect(steps).toBeVisible();
  expect.soft(await steps.evaluate((el) => el.parentElement!.clientWidth - el.clientWidth)).toBeLessThan(24);
  const arrow = (await page.locator(".cz-nav button").first().boundingBox())!;
  expect.soft(Math.min(arrow.width, arrow.height)).toBeGreaterThanOrEqual(44);
  const row = page.locator(".cz-ask .cz-attach-row");
  await row.waitFor();
  expect.soft(await page.getByText("Add to queue saves your answer to send later. Skip tells the agent you won't answer.").count()).toBe(0);
  const heading = page.frameLocator(".cz-page iframe").getByRole("heading", { name: "Our plan" });
  await expect.soft(heading).toBeInViewport({ ratio: 1 });

  // A plain recipient fits beside the icons on a wide card, but a long hint gets its own row on a phone.
  await page.setViewportSize({ width: 1280, height: 844 });
  const recipient = page.locator(".cz-ask .cz-goes");
  await recipient.waitFor();
  const line = (await row.boundingBox())!;
  const to = (await recipient.boundingBox())!;
  expect.soft(to.y).toBeLessThan(line.y + line.height);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.locator(".cz-ask input[type=file]").setInputFiles({ name: "notes.txt", mimeType: "text/plain", buffer: Buffer.from("notes") });
  const hint = page.getByText("Write a few words to go with the files.");
  await hint.waitFor();
  const clip = (await row.locator(".cz-clip").boundingBox())!;
  expect.soft((await hint.boundingBox())!.y).toBeGreaterThanOrEqual(clip.y + clip.height);
});
