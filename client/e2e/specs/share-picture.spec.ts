// Picture comments live above the viewer rather than in the artifact's normal Comment dialog.
import { Machine } from "../src/agent.ts";
import { App } from "../src/app.ts";
import { expect, peopleTest as test } from "../src/fixtures.ts";
import { greyPng } from "../src/png.ts";
import { twoPeople } from "../src/two-people.ts";
import { sessionCookie } from "../src/owner.ts";

test("a picture comment stops offering Send when the editor becomes a viewer", async ({ browser, cadenza, playwright }) => {
  const { long, mai, give } = await twoPeople(browser, cadenza);
  const machine = await Machine.pair(cadenza.server.url, long, "vm-04", cadenza.server.dir);
  const session = { agent: "codex", id: "pictures", repo: "shop-web" };
  await machine.file(session, "area.png", greyPng(400, 300));
  const data = { area: { file: "./area.png" } };
  const template = {
    name: "area-map",
    use_for: "One map.",
    guide: "Show the area.",
    slots: [{ name: "area", block: "image", label: "Area", required: true }],
    example: data,
  };
  await machine.json(session, ["add-template", await machine.file(session, "map.json", JSON.stringify(template))]);
  const { thread } = await machine.json<{ thread: string }>(session, [
    "post",
    "--new",
    "--title",
    "Map",
    "--template",
    template.name,
    "--data",
    JSON.stringify(data),
  ]);
  await give(thread);
  const second = await playwright.chromium.launch();
  try {
    const context = await second.newContext({ baseURL: cadenza.server.url });
    await context.addCookies([{ name: sessionCookie, value: long.token, url: cadenza.server.url }]);
    const owner = await context.newPage();
    const app = new App(owner, cadenza);
    await owner.goto(`/a/${thread}`);
    const page = mai.page;
    await page.goto(`/a/${thread}`);
    await expect(page.locator(".cz-member-line")).toContainText("you can edit");
    await page.locator(".cz-slot img").first().click();
    await page.locator(".cz-over").getByRole("button", { name: "Comment", exact: true }).click();
    await page.getByRole("button", { name: "Whole picture" }).click();
    const comment = page.getByRole("dialog", { name: "Comment" });
    await comment.getByRole("textbox").fill("Move the pin");
    const send = comment.getByRole("button", { name: "Send", exact: true });
    await expect(send).toBeEnabled();
    await owner.setViewportSize({ width: 390, height: 844 });
    await owner.addStyleTag({ content: ":root {font-size:32px!important}" });
    await app.moreMenu("Share");
    await owner.getByRole("button", { name: /^Who can see it/ }).press("Enter");
    await owner.getByRole("button", { name: /^Mai/ }).press("Enter");
    await owner.getByRole("radio", { name: "Can view" }).click();
    await expect(page.locator(".cz-member-line")).toContainText("you can view");
    await expect(send).toBeHidden();
    await owner.getByRole("radio", { name: "Can edit" }).click();
    await expect(page.locator(".cz-member-line")).toContainText("you can edit");
    await page.reload();
    await page.locator(".cz-slot img").first().click();
    await page.locator(".cz-over").getByRole("button", { name: "Comment", exact: true }).click();
    await page.getByRole("button", { name: "Whole picture" }).click();
    await expect(comment.getByRole("textbox")).toHaveValue("Move the pin");
  } finally {
    await second.close();
  }
});
