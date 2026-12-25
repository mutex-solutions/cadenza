// A canvas opened for editing without a connection: it fills by itself once the connection is back.
import type { Page } from "@playwright/test";
import { makeCanvas } from "../src/canvas.ts";
import { emptyTest as test, expect } from "../src/fixtures.ts";

test.describe.configure({ timeout: 90_000 });

const TEXT = `# Kế hoạch\n\n${"Đường phố đông đúc: ắ ằ ẳ ẵ ặ ế ề ể ễ ệ. ".repeat(200)}`;
const body = (p: Page) => p.getByRole("textbox", { name: "Body" });
const edit = (p: Page) => p.getByRole("button", { name: "Edit", exact: true }).first();
const failed = (p: Page) => p.getByText("Couldn't load the draft.");

for (const size of [
  { width: 390, height: 844 },
  { width: 1440, height: 900 },
])
  test(`opened offline, it shows its text and can be published ${size.width}`, async ({ page, context, cadenza }) => {
    const id = await makeCanvas(cadenza.owner.client, `Offline ${size.width}`, TEXT);
    await page.setViewportSize(size);
    // The editor's scripts are here from an earlier visit.
    await page.goto(`/a/${id}`);
    await edit(page).click();
    await expect(body(page)).toBeEnabled();
    await page.goBack();
    await expect(body(page)).toBeHidden();

    await context.setOffline(true);
    await edit(page).click();
    await expect(failed(page)).toBeVisible();
    await expect(body(page)).toBeDisabled();
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(failed(page)).toBeVisible();
    await context.setOffline(false);
    await expect(body(page)).toHaveValue(TEXT, { timeout: 35_000 });
    await expect(failed(page)).toBeHidden();

    await page.getByRole("textbox", { name: "Title" }).fill(`Back online ${size.width}`);
    await expect(page.getByText(/Draft saved/)).toBeVisible();
    await page.getByRole("button", { name: "Publish" }).click();
    await expect(page.getByRole("heading", { name: `Back online ${size.width}` }).first()).toBeVisible();
    const view = await cadenza.owner.client.call("thread-view", { params: { id } });
    expect(view.posts).toHaveLength(2);
  });

test("one draft opened offline in two tabs opens in both, and a clash still asks", async ({ page, context, cadenza }) => {
  await cadenza.owner.client.call("draft-save", { body: { title: "Two tabs", body: "one" } });
  const two = await context.newPage();
  const row = (p: Page) => p.getByRole("link", { name: /Two tabs/ }).first();
  await page.goto("/");
  await page.getByRole("button", { name: "Do it later" }).click();
  for (const p of [page, two]) {
    await p.goto("/");
    await p.waitForFunction(() => !!navigator.serviceWorker.controller);
    await row(p).click();
    await expect(body(p)).toHaveValue("one");
    await p.goBack();
    await expect(row(p)).toBeVisible();
  }
  await context.setOffline(true);
  for (const p of [page, two]) {
    await row(p).click();
    await expect(failed(p).or(p.getByText("What you opened shows up by itself")).first()).toBeVisible();
  }
  await context.setOffline(false);
  for (const p of [page, two]) await expect(body(p)).toHaveValue("one", { timeout: 40_000 });
  await body(page).fill("from the first tab");
  await expect(page.getByText(/Draft saved/)).toBeVisible();
  await body(two).fill("from the second tab");
  await expect(two.getByRole("button", { name: "Keep both" })).toBeVisible();
});
