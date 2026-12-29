// A tab asks who is signed in, and hears "nobody" only after somebody signed in in another tab.
import { expect, test } from "@playwright/test";
import { signInOwner } from "../src/owner.ts";
import { alone } from "../src/profile.ts";
import { startSplit } from "../src/split.ts";

const servers = {
  "one address": async () => {
    const { server } = await alone();
    return { url: server.url, stop: () => server.stop() };
  },
  // There the page can't read the session's cookie.
  "the API on another host": async () => {
    const stack = await startSplit();
    await signInOwner(stack.apiLocal, stack.log());
    return { url: stack.web, stop: () => stack.stop() };
  },
};

for (const [where, start] of Object.entries(servers))
  test(`a tab that was still opening signs out nobody who signed in in another tab: ${where}`, async ({ browser }) => {
    const server = await start();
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
      const password = tab.getByLabel("Password");
      const unfold = tab.getByRole("button", { name: /password/i });
      await expect(password.or(unfold).first()).toBeVisible();
      if (!(await password.isVisible())) await unfold.click();
      await password.fill("e2e owner password, not a secret");
      await tab.getByRole("button", { name: "Sign in with the password" }).click();
      const inside = { name: "Skip to content" };
      // The library can briefly offer its own Not now. Only the @name screen blocks entry.
      const name = tab.getByRole("heading", { level: 1, name: "Your @name" });
      await expect(tab.getByRole("link", inside).or(name).first()).toBeAttached({ timeout: 15_000 });
      if (await name.isVisible()) await tab.getByRole("button", { name: "Not now", exact: true }).click();
      await expect(tab.getByRole("link", inside)).toBeAttached({ timeout: 15_000 });
      const mark = () => tab.evaluate(() => localStorage.getItem("cadenza.signedIn"));
      const signedIn = await mark();
      expect(signedIn).toBeTruthy();

      answer?.();
      await expect(opening.getByRole("link", inside)).toBeAttached({ timeout: 15_000 });
      await expect(password).toHaveCount(0);
      expect(await mark()).toBe(signedIn);
    } finally {
      await context.close().finally(() => server.stop());
    }
  });
