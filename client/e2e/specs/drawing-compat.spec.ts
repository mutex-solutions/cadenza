// Each end can be upgraded without the other end changing at the same time.
import { uploadFiles, type Client } from "@cadenza/app-transport";
import { twoPeople } from "../src/two-people.ts";
import { expect, test, peopleTest } from "../src/fixtures.ts";
import { greyPng } from "../src/png.ts";

test("an older server still offers uploads but not a new drawing", async ({ app, page }) => {
  await app.serverWithout("drawings");
  await app.gotoLibrary();
  await page.getByRole("button", { name: "Add a note or files" }).click();
  await expect(page.getByRole("menuitem", { name: /Upload files/ })).toBeVisible();
  await expect(page.getByRole("menuitem", { name: /drawing/i })).toHaveCount(0);
});

test("an app that never advertised drawings reads a picture and a file as an upload", async ({ cadenza }) => {
  const { client } = cadenza.owner;
  const id = await drawing(client);
  const view = await client.call("thread-view", { params: { id } });
  expect(view.thread.kind).toBe("upload");
  expect(view.posts[0]?.attachments.map((a) => a.file?.name)).toEqual(["map.png", "map.excalidraw"]);
  const library = await client.call("library", { query: { q: "Map" } });
  expect(library.items.find((row) => row.id === id)?.kind).toBe("upload");
});

async function drawing(client: Client) {
  const bytes = (name: string, text: string) => ({ name, type: "application/octet-stream", data: new Blob([text]) });
  const [file, png, svg, dark] = await uploadFiles(client, [
    bytes("map.excalidraw", JSON.stringify({ type: "excalidraw", elements: [{ id: "a", type: "text", text: "Hà Nội" }] })),
    { name: "map.png", type: "image/png", data: new Blob([new Uint8Array(greyPng(60, 40))]), width: 60, height: 40 },
    bytes("map.svg", '<svg xmlns="http://www.w3.org/2000/svg" width="60" height="40"><text>Hà Nội</text></svg>'),
    bytes("dark.svg", '<svg xmlns="http://www.w3.org/2000/svg" width="60" height="40"><text fill="white">Hà Nội</text></svg>'),
  ]);
  const { artifact_id: id } = await client.call("drawing-new", {
    body: { title: "Map", file: file!, png: png!, svg: svg!, svg_dark: dark!, box: [0, 0, 60, 40] },
  });
  return id;
}

peopleTest("both editors can point to a change on a shared drawing", async ({ browser, cadenza }) => {
  const { long, mai, give } = await twoPeople(browser, cadenza);
  const id = await drawing(long.client);
  await give(id);
  for (const page of [mai.page, long.page]) {
    await page.goto(`/a/${id}`);
    await page.getByRole("button", { name: "Edit", exact: true }).waitFor();
    // At its corner: the pin of the comment before covers the middle of so small a picture.
    await page
      .locator(".cz-pick-area img")
      .first()
      .click({ position: { x: 55, y: 35 } });
    const over = page.locator(".cz-over");
    const comment = over.getByRole("button", { name: "Comment", exact: true });
    await expect(comment).toBeVisible();
    await comment.click();
    const box = (await over.locator(".cz-over-plate img").boundingBox())!;
    await page.mouse.click(box.x + box.width / 3, box.y + box.height / 3);
    const dialog = page.getByRole("dialog", { name: "Comment", exact: true });
    await dialog.getByRole("textbox").fill("Move this label");
    await expect(over.locator(".cz-pin.cz-new")).toBeVisible();
    const send = dialog.getByRole("button", { name: "Send", exact: true });
    await expect(send).toBeEnabled();
    await send.click();
    await expect(dialog).toBeHidden();
  }
});

peopleTest("a received drawing and its copy both show a picture, with Leave last", async ({ cadenza, page }) => {
  const { client } = await cadenza.people!.join("artist", "Nguyễn Thị Minh Khai Phương");
  const id = await drawing(client);
  await client.call("share-give", { params: { id }, body: { to: "@yuki", role: "view" } });
  await cadenza.owner.client.call("shared-decide", { params: { id }, body: { decision: "always" } });
  await client.call("copy-send", { params: { id }, body: { to: "@yuki" } });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  const rows = page.locator(".row").filter({ hasText: "Map" });
  await expect(rows).toHaveCount(2);
  await expect.soft(rows.locator(".thumb img")).toHaveCount(2);
  const row = page.locator(`[data-row="${id}"]`);
  const from = await row.locator(".from").boundingBox();
  const time = await row.locator(".when").boundingBox();
  expect.soft(time!.y).toBeLessThan(from!.y + from!.height);
  await page.evaluate(() => document.documentElement.style.setProperty("font-size", "200%", "important"));
  const name = await row.locator(".from span").first().boundingBox();
  expect.soft(name!.width).toBeGreaterThan(120);
  await page.goto(`/a/${id}`);
  await page.getByRole("button", { name: "More", exact: true }).click();
  const menu = page.getByRole("menuitem");
  await expect(menu.filter({ hasText: "Download" })).toBeVisible();
  expect.soft(await menu.last().textContent()).toContain("Leave");
});
