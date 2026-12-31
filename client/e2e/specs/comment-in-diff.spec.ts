// A comment on a line of a diff with several files: every file counts its lines from 1.
import { expect, test } from "../src/fixtures.ts";
import { greyPng } from "../src/png.ts";
import { sessions } from "../src/scenario.ts";

const file = (name: string, word: string) => `--- a/${name}\n+++ b/${name}\n@@ -1 +1 @@\n-old\n+${word}\n`;

test("a comment on line 1 of the second file is pinned there, and the agent reads which file it is", async ({ cadenza, page }) => {
  const diff = file("web/index.ts", "same") + file("phone/index.ts", "same");
  const { extra } = sessions;
  const agent = cadenza.seed.machines[extra.machine];
  const after = { file: await agent.file(extra, "after.png", greyPng(80, 40)) };
  const id = await cadenza.seed.post("diff2", {
    session: "extra",
    title: "Two files",
    template: "ui-change",
    data: { after, diff: { diff } },
  });
  await page.goto(`/a/${id}`);
  const part = page.locator('[data-slot="diff"]');
  const added = part.locator(".cz-diff-add");
  await expect(added).toHaveCount(2);
  // Pointing begins at a picture, and may end on any part.
  await page.locator('[data-slot="after"] > .cz-comment').click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Point at a spot" }).click();
  await added.nth(1).locator(".cz-line-text").click();
  await expect(dialog).toContainText("On line 1 of phone/index.ts in Diff");
  await dialog.getByRole("textbox").fill("Why this one?");
  await dialog.getByRole("button", { name: "Send", exact: true }).click();
  await expect(added.nth(1).locator(".cz-marker")).toBeVisible();
  await expect(added.nth(0).locator(".cz-marker")).toHaveCount(0);

  const inbox = await agent.json<{ items: { text: string; spot: object }[] }>(extra, ["inbox"]);
  expect(inbox.items.find((i) => i.text === "Why this one?")?.spot).toMatchObject({ line: 1, side: "new", file: "phone/index.ts" });

  // Read again from the server, the pin and the words stay with that file.
  await page.reload();
  await expect(added.nth(1).locator(".cz-marker")).toBeVisible();
  await expect(page.getByText("on line 1 of phone/index.ts in Diff").first()).toBeVisible();
});
