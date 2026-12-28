// A template with a title of its own, from the paste to the library, its page and a page anybody can open.
import { expect, test } from "../src/fixtures.ts";

const report = {
  name: "weekly-report",
  use_for: "Mỗi tuần một lần, cho cả nhóm",
  guide: "Fill in the summary.",
  slots: [
    { name: "summary", block: "text", required: true, label: "Tóm tắt" },
    { name: "next", block: "list", label: "Tuần tới" },
  ],
  example: { summary: "Đã xong phần **thanh toán**.", next: ["Kiểm tra lại", "Gửi khách hàng"] },
};

test("a title is typed with accents, gives the name, and is what people read", async ({ page, cadenza }) => {
  await page.goto("/templates/paste");
  await page.getByLabel("Template", { exact: true }).fill(JSON.stringify(report));
  const title = page.getByLabel("Title", { exact: true });
  await expect(title).toHaveValue("Weekly report");
  await title.fill("Đánh giá tuần");
  await expect(page.getByLabel("Name", { exact: true })).toHaveValue("danh-gia-tuan");
  await page.getByRole("button", { name: "Save template" }).click();
  await expect(page).toHaveURL(/\/templates\/item\/template\/danh-gia-tuan$/);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Đánh giá tuần");

  const { artifact_id: id } = await cadenza.owner.client.call("page-new", {
    body: { template: "danh-gia-tuan", title: "Tuần 52", data: { summary: "Xong" }, rule: "owner" },
  });
  await page.goto(`/a/${id}`);
  await expect(page.locator(".cz-tempo")).toContainText("Đánh giá tuần");
  await page.goto("/templates/browse");
  await page.getByRole("searchbox", { name: "Search templates and blocks" }).fill("danh gia");
  await expect(page.locator(".tpl .card")).toHaveCount(1);
  await expect(page.locator(".tpl .card .n")).toHaveText("Đánh giá tuần");
});
