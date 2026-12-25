import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";

// An agent can't archive work while words wait in any tab. Tabs of one browser share its sign-in, not their words.

const field = (page: Page) => page.getByRole("textbox", { name: "Your answer" });

async function write(page: Page, words: string): Promise<void> {
  const told = page.waitForResponse((r) => r.url().endsWith("/unsent"));
  await field(page).fill(words);
  await told;
}

test("words in one tab stop an agent after another tab's words are gone", async ({ app, page, context }) => {
  const id = await app.arrive("two-tabs", {
    session: "s1",
    template: "release-notes",
    title: "Two tabs",
    ask: { text: "Ship it on Friday?", choices: [] },
  });
  await page.goto(`/t/${id}`);
  await write(page, "Wait for the audit");
  const other = await context.newPage();
  await other.goto(`/t/${id}`);
  await write(other, "Hm");
  const again = page.waitForResponse((r) => r.url().endsWith("/unsent"), { timeout: 10_000 });
  await write(other, "");
  await again;
  await expect(field(page)).toHaveValue("Wait for the audit");
  const r = await app.agent("s1").run(["archive", id]);
  expect(r.code, r.stdout + r.stderr).not.toBe(0);
});
