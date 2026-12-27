// What an agent may save, its human can open and save on the web.
import type { Page } from "@playwright/test";
import type { App } from "../src/app.ts";
import { expect, test } from "../src/fixtures.ts";
import { sessions } from "../src/scenario.ts";

async function post(app: App, elements: unknown[]) {
  const file = await app.agentMachine("s1").file(sessions.s1, "plan.excalidraw", JSON.stringify({ type: "excalidraw", elements }));
  return (await app.agent("s1").json<{ thread: string }>(["post", file, "--title", "Plan"])).thread;
}
async function pictureShown(page: Page) {
  const image = page.locator(".cz-pick-area img").first();
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth), { timeout: 40_000 }).toBeGreaterThan(0);
}
async function write(page: Page, words: string) {
  await page
    .locator(".draw-board canvas")
    .last()
    .dblclick({ position: { x: 300, y: 300 } });
  await expect(page.locator("textarea.excalidraw-wysiwyg")).toBeVisible();
  await page.keyboard.insertText(words);
  await page.keyboard.press("Escape");
}
const box = { id: "a1", type: "rectangle", x: 0, y: 0, width: 200, height: 80 };

test("a shape an agent adds with only its id and type opens and saves on the web", async ({ app, page }) => {
  const id = await post(app, [box]);
  const kinds = ["rectangle", "diamond", "ellipse", "line", "arrow", "freedraw", "frame", "magicframe"];
  const add = kinds.map((type, i) => ({ id: `n${i}`, type, y: 100 + i * 100 }));
  const edit = await app.agentMachine("s1").file(sessions.s1, "edit.json", JSON.stringify({ add }));
  await app.agent("s1").json(["draw", id, "1", edit]);
  await page.goto(`/a/${id}`);
  await pictureShown(page);
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await expect(page.locator(".draw-board canvas").last()).toBeVisible();
  await expect(page.getByText("Loading scene")).toHaveCount(0);
  await write(page, "Quay");
  await page.locator(".draw-bar").getByText("Save", { exact: true }).click();
  await expect(page.locator(".draw-bar").getByRole("status")).toHaveText("Saved · version 3");
});

test("a drawing stored before with shapes the editor can't read opens and saves", async ({ app, page, cadenza }) => {
  const id = await post(app, [box]);
  const view = await cadenza.owner.client.call("thread-view", { params: { id } });
  const { sha256 } = view.posts[0]!.attachments[0]!.file!;
  // v0.3.13 stored such files; this server no longer takes one.
  const broken = [
    box,
    { id: "l1", type: "line", y: 150, width: 160, height: 0 },
    {
      id: "p1",
      type: "freedraw",
      points: [
        [0, 0],
        [90, 40],
      ],
    },
    { id: "l2", type: "arrow", isDeleted: true },
    { id: "e1", type: "ellipse", x: 300, index: "first", groupIds: "x" },
    { id: "t1", type: "text", y: 200, height: 40, text: "Harbour" },
  ];
  await page.route(
    (url) => url.pathname.includes(sha256) && !url.pathname.startsWith("/api/"),
    (route) => route.fulfill({ body: JSON.stringify({ type: "excalidraw", elements: broken }) }),
  );
  await page.goto(`/a/${id}`);
  await pictureShown(page);
  await expect(page.getByText("file store")).toHaveCount(0);
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await write(page, "Quay");
  await page.locator(".draw-bar").getByText("Save", { exact: true }).click();
  await expect(page.locator(".draw-bar").getByRole("status")).toHaveText("Saved · version 2");
});

test("its human can save the largest drawing an agent may post, and reads the limit after it", async ({ app, page }) => {
  test.setTimeout(150_000);
  const id = await post(
    app,
    Array.from({ length: 4999 }, (_, i) => ({
      id: `s${i}`,
      type: ["rectangle", "ellipse", "text"][i % 3],
      ...(i % 3 === 2 && { text: `Berth ${i}` }),
      x: (i % 70) * 180,
      y: 900 + Math.floor(i / 70) * 100,
      width: 160,
      height: 80,
    })),
  );
  await page.goto(`/a/${id}`);
  await pictureShown(page);
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await write(page, "Quay");
  const bar = page.locator(".draw-bar");
  await bar.getByText("Save", { exact: true }).click();
  await expect(bar.getByRole("status")).toHaveText("Saved · version 2", { timeout: 60_000 });
  await page.mouse.move(900, 500);
  await page
    .locator(".draw-board canvas")
    .last()
    .dblclick({ position: { x: 700, y: 200 } });
  await page.keyboard.insertText("Pier");
  await page.keyboard.press("Escape");
  await bar.getByText("Save", { exact: true }).click();
  await expect(page.locator(".draw-page [role=alert]")).toContainText("This drawing has 5,001 shapes. It can have up to 5,000.");
});
