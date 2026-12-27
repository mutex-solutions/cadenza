import { test, expect } from "../src/fixtures.ts";
import { sessions } from "../src/scenario.ts";
import { expectSaved } from "../src/canvas.ts";

const block = {
  name: "week-card",
  use_for: "Monday",
  fields: [{ type: "text", name: "day", required: true }],
  html: "<b>{{day}}</b>",
  sample: { day: "Monday" },
};
const tpl = {
  name: "week-report",
  use_for: "Weekly reports",
  guide: "Add a day",
  slots: [{ block: block.name, name: "weekly", required: true }],
  example: { weekly: { day: "Monday" } },
};

test("agent blocks and owner pages survive deletion", async ({ page, cadenza }) => {
  const machine = cadenza.seed.machines.vm0;
  const session = sessions.extra;
  async function add(definition: object) {
    await machine.json(session, ["add-template", await machine.file(session, "weekly.json", JSON.stringify(definition))]);
  }
  await add(block);
  await add(tpl);
  const { thread } = await machine.json<{ thread: string }>(session, [
    "post",
    "--title",
    "Agent report",
    "--template",
    tpl.name,
    "--data",
    JSON.stringify({ weekly: { day: "Tuesday" } }),
  ]);
  await add({ ...block, html: "<strong>{{day}}</strong>" });
  const item = "/templates/item/block/week-card";
  const button = (name: string) => page.getByRole("button", { name, exact: true });
  const text = (name: string) => page.getByText(name, { exact: true });
  const day = page.getByRole("textbox", { name: "Day" });
  await page.goto(item);
  await expect(text("Sample · Version 1")).toBeVisible();
  await button("Use version 2").click();
  await expect(text("Sample · Version 2")).toBeVisible();
  await page.goto("/templates/new/template/week-report");
  await expect(day).toHaveValue("");
  await page.locator("#new-title").fill("My report");
  await day.fill("Wednesday");
  await button("Create").click();
  await page.waitForURL("**/a/*");
  const mine = page.url();
  async function insert(value: string, note = false) {
    if (note) await button("Add a block").click();
    else {
      await button("Edit").click();
      await button("Add a block here").last().click();
    }
    await text("Week card").click();
    await day.fill(value);
    await button(note ? "Insert block" : "Save version").click();
    await expect(
      page
        .frameLocator(note ? ".cm-content iframe" : ".cz-webpage iframe")
        .last()
        .locator("strong"),
    ).toHaveText(value);
  }
  await insert("Thursday");
  await page.goto(`/a/${thread}`);
  await insert("Friday");
  await page.goto("/new");
  await insert("Saturday", true);
  await expectSaved(page);
  const note = page.url();
  await page.goto("/templates/paste");
  await page.getByLabel("Template", { exact: true }).fill(JSON.stringify({ ...tpl, name: "other-report" }));
  await button("Save template").click();
  await page.waitForURL("**/item/template/other-report");
  await page.goto(item);
  await button("Delete").click();
  await page.waitForURL("**/templates");
  await page.goto(mine);
  // The template keeps the version of the block it was made with.
  await expect(page.frameLocator(".cz-webpage iframe").first().locator("b")).toHaveText("Wednesday");
  await expect(page.frameLocator(".cz-webpage iframe").last().locator("strong")).toHaveText("Thursday");
  await page.goto(`/a/${thread}`);
  await expect(page.frameLocator(".cz-webpage iframe").first().locator("b")).toHaveText("Tuesday");
  await expect(page.frameLocator(".cz-webpage iframe").last().locator("strong")).toHaveText("Friday");
  await page.goto(note);
  await expect(page.frameLocator(".cm-content iframe").locator("strong")).toHaveText("Saturday");
});
