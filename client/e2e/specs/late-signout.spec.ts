// A tab asks who is signed in, and hears "nobody" only after somebody signed in in another tab.
import { expect, test } from "@playwright/test";
import { alone } from "../src/profile.ts";

test("a tab that was still opening signs out nobody who signed in in another tab", async ({ browser }) => {
  const { server } = await alone();
  const context = await browser.newContext({ baseURL: server.url });
  try {
    const opening = await context.newPage();
    let answer: (() => void) | undefined;
    await opening.route(
      /\/api\/v1\/me$/,
      async (route) => {
        const response = await route.fetch();
        await new Promise<void>((go) => (answer = go));
        await route.fulfill({ response });
      },
      { times: 1 },
    );
    await opening.goto("/");
    await expect.poll(() => !!answer).toBe(true);

    const tab = await context.newPage();
    await tab.goto("/");
    await tab.getByLabel("Password").fill("e2e owner password, not a secret");
    await tab.getByRole("button", { name: "Sign in with the password" }).click();
    const inside = { name: "Skip to content" };
    await expect(tab.getByRole("link", inside)).toBeAttached({ timeout: 15_000 });

    answer?.();
    await expect(opening.getByRole("link", inside)).toBeAttached({ timeout: 15_000 });
    await expect(tab.getByLabel("Password")).toHaveCount(0);
    expect(await tab.evaluate(() => localStorage.getItem("cadenza.signedIn"))).toBeTruthy();
  } finally {
    await context.close();
    await server.stop();
  }
});
