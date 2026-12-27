// Either end can be updated first. A copy needs neither the catalog nor the author's scripts.
import { expect, test } from "../src/fixtures.ts";

test("an older server still offers uploads but not templates", async ({ app, page }) => {
  await app.serverWithout("templates");
  await app.gotoLibrary();
  await page.getByRole("button", { name: "Add a canvas or files" }).click();
  await expect(page.getByRole("menuitem", { name: /Upload files/ })).toBeVisible();
  await expect(page.getByRole("menuitem", { name: /From a template/ })).toHaveCount(0);
});

test("an older app sees a post with a webpage and its public copy is static", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const block = {
    name: "weekly-card",
    fields: [{ name: "week", type: "text" }],
    html: "<h2>{{week}}</h2>",
    script: 'document.querySelector("h2").textContent="Interactive"',
    sample: { week: "Monday" },
  };
  await client.call("catalog-save", { body: { text: JSON.stringify(block), name: block.name } });
  const title = "Our weekly card";
  const { artifact_id: id } = await client.call("page-new", {
    body: { template: block.name, title, data: { week: "Friday" }, rule: "owner" },
  });
  // The fixture client has never advertised any display features.
  const { thread, posts } = await client.call("thread-view", { params: { id } });
  expect(thread.kind).toBe("post");
  expect(posts[0]?.attachments[0]?.data).toMatchObject({ slots: [{ block: "webpage", value: { file: { type: "text/html" } } }] });
  const library = await client.call("library", { query: { q: title } });
  expect(library.items.find((row) => row.id === id)?.kind).toBe("post");
  const { file } = await client.call("artifact-export", { params: { id }, body: { sender_name: "Reader" } });
  const copy = await client.call("artifact-file-open", { body: { file, accept: true } });
  expect(copy.status).toBe("opened");
  await page.goto(`/a/${copy.artifact_id}`);
  await expect(page.frameLocator(".cz-webpage iframe").locator("h2")).toHaveText("Friday");
  const { link } = await client.call("copy-publish", { params: { id }, body: { host_id: cadenza.seed.host!.id } });
  const response = await page.goto(link!);
  expect(await response!.text()).toContain("week: Friday");
  await expect(page.frameLocator("#cz-view iframe").locator("h2")).toHaveText("Friday");
});
