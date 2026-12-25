// A canvas opened for writing without a connection: it fills by itself once the connection is back.
import type { Page } from "@playwright/test";
import { canvasBody, canvasText, expectSaved, makeCanvas, writeCanvas } from "../src/canvas.ts";
import { emptyTest as test, expect } from "../src/fixtures.ts";

test.describe.configure({ timeout: 90_000 });

const TEXT = `# Kế hoạch\n\n${"Đường phố đông đúc: ắ ằ ẳ ẵ ặ ế ề ể ễ ệ. ".repeat(200)}`;
const edit = (p: Page) => p.getByRole("button", { name: "Edit", exact: true }).first();
const failed = (p: Page) => p.getByText("Couldn't open this canvas.");

for (const size of [
  { width: 390, height: 844 },
  { width: 1440, height: 900 },
])
  test(`opened offline, it shows its text once the connection is back and can be written on ${size.width}`, async ({
    page,
    context,
    cadenza,
  }) => {
    const { client } = cadenza.owner;
    const id = await makeCanvas(client, `Offline ${size.width}`, TEXT);
    await page.setViewportSize(size);
    // The editor's scripts are here from an earlier visit.
    await page.goto(`/a/${id}`);
    await edit(page).click();
    await expect(canvasText(page)).toContainText("Kế hoạch");
    await page.goBack();
    await expect(canvasText(page)).toBeHidden();

    await context.setOffline(true);
    await edit(page).click();
    await expect(failed(page)).toBeVisible();
    await expect(canvasText(page)).toBeHidden();
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(failed(page)).toBeVisible();
    await context.setOffline(false);
    await expect(canvasText(page)).toContainText("ắ ằ ẳ ẵ ặ", { timeout: 35_000 });
    await expect(failed(page)).toBeHidden();
    expect(await canvasBody(client, id)).toBe(TEXT);

    await canvasText(page).click();
    await page.keyboard.press("ControlOrMeta+End");
    await page.keyboard.insertText("\n\nBack online.");
    await expectSaved(page);
    expect(await canvasBody(client, id)).toBe(`${TEXT}\n\nBack online.`);
  });

test("one new canvas opened offline in two tabs opens in both, and both keep their lines", async ({ page, context, cadenza }) => {
  const { client } = cadenza.owner;
  const two = await context.newPage();
  await page.goto("/");
  await page.getByRole("button", { name: "Do it later" }).click();
  await page.goto("/new");
  await writeCanvas(page, "Two tabs\none");
  await expect.poll(() => page.url()).toContain("/new/");
  const id = page.url().split("/").pop() ?? "";
  for (const p of [page, two]) {
    await p.goto(`/new/${id}`);
    await p.waitForFunction(() => !!navigator.serviceWorker.controller);
    await expect(canvasText(p)).toContainText("one");
    await p.goto("/");
  }
  await context.setOffline(true);
  for (const p of [page, two]) {
    await p.goto(`/new/${id}`);
    await expect(failed(p).or(p.getByText("What you opened shows up by itself")).first()).toBeVisible();
  }
  await context.setOffline(false);
  for (const p of [page, two]) await expect(canvasText(p)).toContainText("one", { timeout: 40_000 });
  const add = async (p: Page, line: string) => {
    await canvasText(p).click();
    await p.keyboard.press("ControlOrMeta+End");
    await p.keyboard.insertText(`\n\n${line}`);
    await expectSaved(p);
  };
  await add(page, "from the first tab");
  await add(two, "from the second tab");
  const { body } = await client.call("draft", { params: { id } });
  expect(body).toContain("from the first tab");
  expect(body).toContain("from the second tab");
});
