import type { Page } from "@playwright/test";
import { expect, peopleTest, test } from "../src/fixtures.ts";

// Requests must reach page.route, not the service worker.
peopleTest.use({ serviceWorkers: "block" });

test("a link to a failed sign-in shows our words, not its own, and the lines stand apart", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/signin?error=Your+account+is+locked.+Call+555+0100.");
  const error = page.getByRole("alert");
  await expect(error).toHaveText("Try again.");
  const above = (await error.boundingBox())!;
  const below = (await page.getByText("You're still signed in.").boundingBox())!;
  expect(below.y).toBeGreaterThanOrEqual(above.y + above.height);
  expect((await page.getByRole("button", { name: "Back to Cadenza" }).boundingBox())!.y).toBeGreaterThanOrEqual(below.y + below.height);
});

const codes = [
  ...["sso_refused", "sso_failed", "sso_away", "sso_off", "sso_other_answer", "sso_may_not_join", "sso_no_email", "sso_account_exists"],
  ...["sso_not_company", "sso_elsewhere", "sso_sign_in_again", "sso_only"],
  ...["signin_used", "signin_expired", "signin_elsewhere", "suspended", "another"],
];

peopleTest("why a sign-in failed stands clear of the form below", async ({ page }) => {
  await page.context().clearCookies();
  await page.goto("/signin?error=sso_refused");
  const said = (await page.getByRole("alert").boundingBox())!;
  const label = (await page.getByText("Email", { exact: true }).boundingBox())!;
  expect(label.y - said.y - said.height).toBeGreaterThanOrEqual(14);
});

test("why a sign-in failed takes one line on a computer", async ({ page }) => {
  const long: string[] = [];
  for (const code of codes) {
    await page.goto(`/signin?error=${code}`);
    const error = page.getByRole("alert");
    await expect(error).toBeVisible();
    const lines = await error.evaluate((el) =>
      document.fonts.ready.then(() => el.getBoundingClientRect().height / parseFloat(getComputedStyle(el).lineHeight)),
    );
    if (lines > 1.5) long.push(code);
  }
  expect(long).toEqual([]);
});

for (const width of [390, 1280]) {
  peopleTest(`a refused Google account's company domain is plain text that stays inside the page at ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await page.context().clearCookies();
    for (const domain of ["acme.org", "a".repeat(96) + ".org"]) {
      await page.goto(`/signin?error=sso_not_company&company=${domain}`);
      const error = page.getByRole("alert");
      await expect(error).toHaveText(`Your Google account belongs to ${domain}. An admin can add that domain.`);
      await expect(error.locator("*")).toHaveCount(0);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
    }
  });
}

/** Company sign-in is on, and connecting it asks for a newer sign-in. */
async function asksForNewSignIn(page: Page) {
  const sso = { on: true, name: "Acme SSO", issuer: "https://id.acme.dev", client_id: "cadenza" };
  await page.route("**/api/v1/auth/settings", async (r) => {
    const response = await r.fetch();
    await r.fulfill({ response, json: { ...((await response.json()) as object), sso } });
  });
  const error = {
    kind: "forbidden",
    reason: "sso_sign_in_again",
    message: "Connecting it needs a sign-in from the last 10 minutes.",
    fix: "Sign in again.",
  };
  await page.route("**/api/v1/auth/sso/start", (r) => r.fulfill({ status: 403, json: { error } }));
}

peopleTest("Test sign-in with an old sign-in shows what to do and its button, clear of the sheet's edge", async ({ page }) => {
  await asksForNewSignIn(page);
  await page.goto("/admin/signin");
  await page.getByRole("button", { name: /Company SSO/ }).click();
  const sheet = page.getByRole("dialog", { name: "Company SSO" });
  await sheet.getByRole("button", { name: "Test sign-in" }).click();
  const again = sheet.getByRole("button", { name: "Sign in again" });
  await expect(again).toBeInViewport({ ratio: 1 });
  await expect(sheet.getByText("Sign in again, then choose Test sign-in within 10 minutes.")).toBeInViewport({ ratio: 1 });
  const [button, edge] = [(await again.boundingBox())!, (await sheet.boundingBox())!];
  // 1rem, 15 px on a computer.
  expect(edge.y + edge.height - button.y - button.height).toBeGreaterThanOrEqual(14);
});

for (const [width, height] of [
  [1280, 800],
  [390, 844],
] as const) {
  for (const text of ["100%", "200%"]) {
    peopleTest(`after Test sign-in the sheet's buttons stay where they are at ${width}, text ${text}`, async ({ page }) => {
      await page.setViewportSize({ width, height });
      await asksForNewSignIn(page);
      await page.goto("/admin/signin");
      const base = await page.evaluate(() => parseFloat(getComputedStyle(document.documentElement).fontSize));
      await page.evaluate(
        (px) => document.documentElement.style.setProperty("font-size", px, "important"),
        `${(base * parseInt(text)) / 100}px`,
      );
      await page.getByRole("button", { name: /Company SSO/ }).click();
      const sheet = page.getByRole("dialog", { name: "Company SSO" });
      const buttons = ["Cancel", "Test sign-in", "Save"].map((name) => sheet.getByRole("button", { name, exact: true }));
      await buttons[1]!.scrollIntoViewIfNeeded();
      await sheet.evaluate((el) => Promise.all(el.getAnimations().map((a) => a.finished)).then(() => true));
      const again = sheet.getByRole("button", { name: "Sign in again" });
      const tops = () => Promise.all(buttons.map(async (b) => Math.round((await b.boundingBox())!.y)));
      // At the sheet's end, and a little above it with the buttons still in view.
      for (const up of [0, 10]) {
        await sheet.locator(".dlg-b").evaluate((el, by) => el.scrollTo({ top: el.scrollHeight - el.clientHeight - by }), up);
        const before = await tops();
        const box = (await buttons[1]!.boundingBox())!;
        const at = [box.x + box.width / 2, box.y + box.height / 2] as const;
        const answered = page.waitForResponse("**/api/v1/auth/sso/start");
        await page.mouse.click(...at);
        await answered;
        await expect(again).toBeInViewport({ ratio: 1 });
        await expect(buttons[1]!).toBeEnabled();
        expect(await tops(), `${up} px above the end`).toEqual(before);
        expect(await page.evaluate(([x, y]) => document.elementFromPoint(x, y)?.closest("button")?.textContent, at)).toBe("Test sign-in");
      }
    });
  }
}

peopleTest("the button to sign in again starts where its sentence starts", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await asksForNewSignIn(page);
  await page.route("**/api/v1/auth/passkeys", (r) => r.fulfill({ json: { passkeys: [], sso: { name: "Acme SSO", connected: false } } }));
  await page.goto("/settings/account");
  await page.getByRole("button", { name: "Connect Acme SSO" }).click();
  const note = page.getByRole("alert").filter({ hasText: "To connect it" });
  await expect(note).toBeVisible();
  const [sentence, button] = await note.evaluate((el) =>
    [el, el.querySelector("button")!].map((of) => {
      const range = document.createRange();
      range.selectNodeContents(document.createTreeWalker(of, NodeFilter.SHOW_TEXT).nextNode()!);
      return range.getBoundingClientRect();
    }),
  );
  expect(button!.top).toBeGreaterThan(sentence!.bottom - 2);
  expect(button!.left).toBeCloseTo(sentence!.left, 0);
});

peopleTest("the security log stands apart from the company account", async ({ page }) => {
  await page.route("**/api/v1/auth/passkeys", (r) => r.fulfill({ json: { passkeys: [], sso: { name: "Acme SSO", connected: false } } }));
  await page.goto("/settings/account");
  const [above, log] = [page.getByRole("list").filter({ hasText: "Acme SSO" }), page.getByRole("list").filter({ hasText: "Security log" })];
  await expect(above.last()).toBeVisible();
  const [a, b] = [(await above.last().boundingBox())!, (await log.last().boundingBox())!];
  expect(b.y - a.y - a.height).toBeGreaterThanOrEqual(22);
});
