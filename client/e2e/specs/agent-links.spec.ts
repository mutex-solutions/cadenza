import { sessions } from "../src/scenario.ts";
import { expect, test } from "../src/fixtures.ts";
import { exampleData } from "../src/seed.ts";

test("an agent publishes what it can open, and you remove the link in Settings", async ({ page, app, cadenza }) => {
  const m = cadenza.seed.machines.vm0;
  const title = "Made by another agent";
  const data = JSON.stringify(await exampleData("data-report"));
  const post = ["post", "--new", "--title", title, "--summary", "first", "--template", "data-report", "--data", data];
  const { thread } = await m.json<{ thread: string }>(sessions.s1, post);
  const r = await m.run(sessions.s2, ["share", thread, "--to", "Mutex share"]);
  expect(r.code, r.stderr).toBe(0);
  const link = /https?:\/\/\S+\/p\/[a-z0-9]+/.exec(r.stdout)?.[0] ?? "";
  // Anyone opens it, and it says nothing about who made it.
  const opened = await fetch(link);
  expect(opened.status).toBe(200);
  const html = await opened.text();
  expect(html).toContain(title);
  expect(html).not.toMatch(/Gemini|Claude/);

  await app.settings("sources");
  const row = page.getByRole("listitem").filter({ hasText: title }).filter({ hasText: "on vm0" });
  await expect(row).toContainText("Mutex share · version 1");
  await row.getByRole("button", { name: `Remove the link to ${title}` }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Remove link" }).click();
  await expect(row).toHaveCount(0);
  expect((await fetch(link)).status).not.toBe(200);
});
