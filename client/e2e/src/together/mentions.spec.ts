// One mention, seen from each side of a real invitation.
import { makeCanvas } from "../canvas.ts";
import { expect, test } from "./people.ts";

test("the owner allows an agent mention and the reader accepts before opening", async ({ town, browser }) => {
  const { long, mai } = town;
  const agent = await long.agent();
  const { thread } = await agent.post(
    "Checkout plan",
    "Please ask @mai to check the prices. Receipts go to pay@mai.example. Leave `@mai` in the code alone.",
  );
  const owner = await long.opens(browser);
  await owner.read(thread);
  const ask = owner.page.getByRole("region", { name: /wants to share this with @mai/ });
  await expect(ask).toBeVisible();
  expect(await mai.standing(thread)).toBe("not_found");
  await ask.getByRole("button", { name: "Allow", exact: true }).click();
  const name = owner.page.getByRole("button", { name: "@mai" });
  await expect(name).toBeVisible();
  await name.click();
  await expect(owner.dialog()).toContainText(/They can't see the contents yet\./);
  await owner.dialog().getByRole("button", { name: "Close" }).click();
  expect(await mai.standing(thread)).toBe("not_found");
  const reader = await mai.opens(browser);
  await reader.page.goto("/shared");
  await reader.page.getByRole("button", { name: "Accept once" }).click({ timeout: 10000 });
  await expect.poll(() => mai.standing(thread)).toBe("view");
  await reader.read(thread);
  await expect(reader.page.getByText(/to check the prices/).first()).toBeVisible();
  await expect(name).not.toHaveClass(/waiting/);
  expect(await mai.standing(thread)).toBe("view");
  await name.click();
  await expect(owner.dialog().getByRole("button", { name: /^Remove/ })).toBeVisible();
});

test("a note counts the reader who accepted a mention", async ({ town: { long, mai }, browser }) => {
  const id = await makeCanvas(long.client, "Kế hoạch", "# Kế hoạch\n\nChị @mai xem giúp nhé.");
  await expect.poll(async () => (await long.client.call("sharing", { params: { id } })).people.length).toBe(1);
  await mai.client.call("shared-decide", { params: { id }, body: { decision: "once" } });
  expect(await mai.standing(id)).toBe("view");
  const owner = await long.opens(browser, "phone");
  await owner.read(id);
  await expect(owner.page.getByRole("button", { name: "@mai" })).toBeVisible();
  await expect(owner.page.locator(".cz-access-lines")).toContainText("Shared with 1");
});

test("the same person opens from an answer and a comment, never from code", async ({ town: { long, mai }, browser }) => {
  const agent = await long.agent();
  const { thread, post } = await agent.post("Bảng giá", "Đề xuất cho tuần sau");
  await agent.ask("Khi nào?", post, "Today", "Tomorrow");
  const owner = await long.opens(browser);
  const { page } = owner;
  await owner.read(thread);
  await page.getByRole("radio", { name: "Today" }).click();
  await page.getByRole("textbox", { name: /note/i }).fill("Hỏi thêm @mai nhé");
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect.poll(async () => (await long.client.call("sharing", { params: { id: thread } })).people.length).toBe(1);
  await mai.client.call("shared-decide", { params: { id: thread }, body: { decision: "once" } });
  await page.reload();
  await expect(page.locator(".cz-answered-text")).toContainText("Hỏi thêm");
  await page.keyboard.press("c");
  const box = owner.dialog("Comment");
  await box.getByRole("textbox").fill("Chào @mai nhé. Code: `ask @mai first`");
  await box.getByRole("button", { name: "Send", exact: true }).click();
  await expect(box).toHaveCount(0);
  await expect(page.locator(".reply-words .cz-mention").first()).toBeVisible();
  await expect.soft(page.locator(".cz-answered-text .cz-mention")).toHaveCount(1);
  await expect(page.locator(".reply-words .cz-mention")).toHaveCount(1);
});

test("a known person's automatic invitation can be taken back from the notice", async ({ town: { long, mai }, browser }) => {
  const agent = await long.agent();
  const first = await agent.post("Earlier plan", "The first dates.");
  await long.lets(mai, first.thread, "view");
  const owner = await long.opens(browser);
  await owner.read(first.thread);
  await expect(owner.page.getByRole("button", { name: "Shared with 1" })).toBeVisible();
  const { thread } = await agent.post("Budget", "Ask @mai about the prices.");
  const notice = owner.page.getByRole("status").filter({ hasText: "shared “Budget” with Mai" });
  await notice.getByRole("button", { name: "Revoke" }).click({ timeout: 10000 });
  await owner
    .dialog()
    .getByRole("button", { name: /^Revoke/ })
    .click();
  expect(await mai.standing(thread)).toBe("not_found");
  await owner.dialog("Revoke invitation?").getByRole("button", { name: "Revoke" }).click();
  await expect.poll(async () => (await long.client.call("sharing", { params: { id: thread } })).people).toHaveLength(0);
});
