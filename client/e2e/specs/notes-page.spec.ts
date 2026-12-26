import { canvasBody, canvasText, expectSaved, makeCanvas, newVersion } from "../src/canvas.ts";
import { expect, test } from "../src/fixtures.ts";

// The note page around the text: focus, the address after the first save, who can read it, and pictures.

test("a new canvas can be typed in at once, with nothing to click", async ({ cadenza, page }) => {
  void cadenza;
  await page.goto("/new");
  await expect(canvasText(page)).toBeVisible();
  await expect(canvasText(page)).toBeFocused();
  await page.keyboard.type("First words");
  await expect(canvasText(page)).toContainText("First words");
  await expectSaved(page);
});

test("on a phone a wide table does not cut off the text around it", async ({ cadenza, page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const words = "Đường phố Hà Nội đông đúc vào giờ tan tầm. ".repeat(4);
  const table =
    "| Ngày | Việc cần làm | Ai lo | Ghi chú thêm |\n| --- | --- | --- | --- |\n| 24 | Bay lúc 6 giờ sáng | Bạn | Nhớ mang giấy tờ |";
  const id = await makeCanvas(cadenza.owner.client, "Wide table", `${words}\n\n${table}`);
  await page.goto(`/a/${id}/edit`);
  await expect(canvasText(page)).toContainText("Hà Nội");
  const right = await canvasText(page).evaluate((el) => el.getBoundingClientRect().right);
  expect(right).toBeLessThanOrEqual(390);
});

test("a new canvas does not say Only you once an agent can read it", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  await page.goto("/new");
  await expect(canvasText(page)).toBeVisible();
  await canvasText(page).focus();
  await page.keyboard.press("ControlOrMeta+Home");
  await page.keyboard.type("Kept by the server");
  await expectSaved(page);
  await expect(page.getByText("Only you", { exact: true })).toBeVisible();
  await expect.poll(() => page.url()).toContain("/new/");
  const { id, revision, artifact_id } = await client.call("draft", { params: { id: page.url().split("/").pop() ?? "" } });
  // What the server does by itself after five quiet minutes, with this page still open.
  const noteId = artifact_id ?? (await client.call("draft-publish", { params: { id }, query: { revision, keep: true } })).artifact_id;
  const { readers, hidden } = await client.call("artifact-access", { params: { id: noteId } });
  expect(hidden && !readers).toBe(false); // agents see at least its title
  await expect(page.getByText("Only you", { exact: true })).toBeHidden();
});

test("a picture pasted into a canvas goes into its text and is not uploaded a second time", async ({ cadenza, page }) => {
  const id = await makeCanvas(cadenza.owner.client, "Pasted picture", "Before.");
  await page.goto(`/a/${id}/edit`);
  await canvasText(page).click();
  await page.keyboard.press("ControlOrMeta+End");
  await canvasText(page).evaluate((el) => {
    const png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==";
    const data = new DataTransfer();
    data.items.add(new File([Uint8Array.from(atob(png), (c) => c.charCodeAt(0))], "seen.png", { type: "image/png" }));
    el.dispatchEvent(new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true }));
  });
  await expect(canvasText(page).getByRole("img", { name: "Picture" })).toBeVisible();
  await expectSaved(page);
  await expect.poll(() => canvasBody(cadenza.owner.client, id)).toContain("seen.webp");
  await expect(page.getByRole("dialog")).toHaveCount(0);
});

test("the first save of a new canvas leaves the editor and the caret alone, and keeps no version yet", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const kept: string[] = [];
  page.on("request", (r) => {
    if (/\/drafts\/[^/]+\/publish/.test(r.url())) kept.push(r.url());
  });
  await page.goto("/new");
  await expect(canvasText(page)).toBeVisible();
  await canvasText(page).focus();
  await page.keyboard.press("ControlOrMeta+Home");
  await page.keyboard.type("Shopping");
  await expect.poll(async () => page.url()).toContain("/new/");
  // Whatever makes the app draw itself again: here, another canvas appears in the library.
  await makeCanvas(client, "Another canvas", "Elsewhere.");
  await page.keyboard.type(" list for the weekend", { delay: 80 });
  await expect(canvasText(page)).toContainText("Shopping list for the weekend");
  await expect(canvasText(page)).toBeFocused();
  await expectSaved(page);
  expect(kept).toEqual([]);
});

test("a picture is drawn in the canvas as soon as it was added", async ({ cadenza, page }) => {
  const id = await makeCanvas(cadenza.owner.client, "Drawn picture", "Before.");
  await page.goto(`/a/${id}/edit`);
  await canvasText(page).click();
  const png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==";
  await page.getByLabel("Choose pictures").setInputFiles({ name: "dot.png", mimeType: "image/png", buffer: Buffer.from(png, "base64") });
  await expectSaved(page);
  // By role: the editor puts empty images of its own beside hidden text, which nobody sees or hears.
  await expect(canvasText(page).getByRole("img")).toHaveCount(1);
});

test("an earlier version opens at its own buttons and keeps the size of the letters, however far down the list was read", async ({
  cadenza,
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 500 });
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "A long one", "A line of text.\n\n".repeat(60));
  for (let n = 0; n < 12; n++) await newVersion(client, id);
  await page.goto(`/a/${id}/edit`);
  await expect(canvasText(page)).toContainText("A line of text.");
  const back = page.getByRole("button", { name: "‹ Back", exact: true });
  const size = () => back.evaluate((el) => getComputedStyle(el).fontSize);
  const before = await size();
  await page.getByRole("button", { name: /Versions, now/ }).click();
  await page.getByRole("button", { name: /^v1 · / }).click();
  await expect(page.getByRole("button", { name: "Put this version back" })).toBeInViewport({ ratio: 1 });
  expect(await size()).toBe(before);
});
