// Filled-in templates and blocks on a bad connection and in two tabs: nothing typed is lost, nothing is added twice.
import { expect, type Page } from "@playwright/test";
import { createClient } from "@cadenza/app-transport";
import { sessionCookie } from "../owner.ts";
import { writingTest as test, type World } from "./world.ts";

test.use({ serviceWorkers: "block" });
const PHOTO = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64");
const api = ({ url, token }: World) => createClient({ baseUrl: url, token: () => token });
const DAY = JSON.stringify({
  name: "day-card",
  use_for: "One day",
  fields: [{ name: "day", type: "text", required: true }],
  html: "<b>{{day}}</b>",
  sample: { day: "Monday" },
});

async function signIn(page: Page, { url, token }: World) {
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  await page.goto(url);
  await page.getByRole("button", { name: "Not now", exact: true }).click();
}
const days = async (world: World, id: string) => {
  const { posts } = await api(world).call("thread-view", { params: { id } });
  return {
    versions: posts.length,
    days: [...JSON.stringify(posts.at(-1)!.attachments).matchAll(/"data":\{"day":"(\w+)"/g)].map((m) => m[1]),
  };
};

test("a block whose answer was lost is added once, also after a reload and with other words", async ({ page, empty }) => {
  await signIn(page, empty);
  const client = api(empty);
  await client.call("catalog-save", { body: { text: DAY } });
  const { artifact_id: id } = await client.call("page-new", { body: { template: "day-card", title: "Week", data: { day: "One" } } });
  await page.goto(`${empty.url}/a/${id}`);
  let lost = false;
  await page.route(/\/artifacts\/[^/]+\/page$/, async (route) => {
    if (lost) return route.fallback();
    lost = true;
    expect((await route.fetch()).ok()).toBe(true);
    await route.abort();
  });
  const form = async () => {
    await page.getByRole("button", { name: "Edit", exact: true }).click();
    await page.getByRole("button", { name: "Add a block here" }).last().click();
    await page
      .getByRole("dialog")
      .getByRole("button", { name: /Day card/ })
      .click();
    return page.getByRole("textbox", { name: "Day" });
  };
  await (await form()).fill("Two");
  await page.getByRole("button", { name: "Save version" }).click();
  await expect(page.getByRole("alert")).toBeVisible();
  expect(await days(empty, id)).toEqual({ versions: 2, days: ["One", "Two"] });
  await page.reload();
  const again = await form();
  await expect(again).toHaveValue("Two");
  await again.fill("Three");
  await page.getByRole("button", { name: "Save version" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(await days(empty, id)).toEqual({ versions: 3, days: ["One", "Three"] });
});

test("two tabs with one template keep their own words, and a picture arrives after Back", async ({ page, empty, context }) => {
  await signIn(page, empty);
  const open = async (tab: Page) => {
    await tab.goto(`${empty.url}/templates/new/block/image`);
    return tab.getByRole("textbox", { name: "Description" });
  };
  const other = await context.newPage();
  await (await open(page)).fill("Harbour");
  await expect(await open(other)).toHaveValue("");
  await other.getByRole("textbox", { name: "Description" }).fill("Station");
  await page.reload();
  await expect(page.getByRole("textbox", { name: "Description" })).toHaveValue("Harbour");
  await other.reload();
  await expect(other.getByRole("textbox", { name: "Description" })).toHaveValue("Station");

  let arrive = () => {};
  const wait = new Promise<void>((r) => (arrive = r));
  await page.route(/./, async (route) => {
    if (route.request().method() === "PUT") await wait;
    await route.fallback();
  });
  await page.locator("input[type=file]").setInputFiles({ name: "harbour.png", mimeType: "image/png", buffer: PHOTO });
  await expect(page.locator(".pane-form")).toHaveAttribute("disabled");
  await page.getByRole("link", { name: "Back" }).click();
  await expect(page.getByRole("textbox", { name: "Description" })).toHaveCount(0);
  arrive();
  await page.goBack();
  await expect(page.getByText(/^harbour\./)).toBeVisible();
  await expect(page.getByRole("textbox", { name: "Description" })).toHaveValue("Harbour");
});
