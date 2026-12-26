import { expect, guideCase } from "../src/fixtures.ts";
import { artifacts } from "../src/scenario.ts";

// Test guide group "When an agent asks".

guideCase("ask-q", "Answer a question", ["artifact"], async ({ app, page, cadenza }) => {
  // Its own question: the agent picks the answer up, so it can't be taken back for other cases.
  await app.arrive("ask-q", { ...artifacts.a3, title: "Queue for refunds" });
  await app.open("ask-q");
  await page.keyboard.press("r");
  await page.keyboard.press("2");
  await page.getByRole("textbox", { name: /note/i }).fill("Redis is already on the roadmap");
  // The note is a text area: ctrl Enter sends it.
  await page.keyboard.press("Control+Enter");
  const card = app.card(/You answered/);
  await expect(card).toContainText(/You answered.*Asynq \(Redis\)/);
  const got = await app.agent("s3").json<{ status: string }>(["wait", cadenza.seed.questions["ask-q"]!, "--timeout", "5s"]);
  expect(got.status).toBe("answered");
  await expect(card).toContainText(/Codex has it/);
  await card.getByRole("button", { name: "Answer again" }).click();
  const choice = card.getByRole("radio", { name: /River/ });
  await expect(choice).toBeVisible();
  await page.setViewportSize({ width: 768, height: 1024 });
  await page.addStyleTag({ content: ":root { font-size: 200% !important; }" });
  const edge = await card.evaluate((el) => el.getBoundingClientRect().right);
  for (const control of [choice, card.getByRole("button", { name: /^Send/ })]) {
    expect.soft(await control.evaluate((el) => el.getBoundingClientRect().right)).toBeLessThanOrEqual(edge);
  }
});

guideCase("ask-ok", "Approve and undo", ["artifact", "library"], async ({ app, page }) => {
  await app.open("a2");
  const review = app.card(/wants your OK/);
  await expect(review.getByRole("button", { name: "Approve" })).toBeVisible();
  await page.keyboard.press("a");
  await expect(app.toast("Approved. Sent to Claude Code")).toBeVisible();
  await page.keyboard.press("Control+Z");
  await expect(review.getByRole("button", { name: "Approve" })).toBeVisible();
  await app.button("Approve").click();
  await expect(app.toast("Approved. Sent to Claude Code")).toBeVisible();
  await app.gotoLibrary();
  await app.pickFilter("Approved");
  await expect(app.row(/Checkout tests/)).toBeVisible();
});

guideCase("ask-change", "Ask for changes on a block", ["artifact"], async ({ app, page }) => {
  await app.open("a1");
  await page.keyboard.press("c");
  await app
    .dialog()
    .getByRole("button", { name: /Before and after|Summary/ })
    .first()
    .click();
  await app.dialog().getByRole("textbox").fill("Say Promo code, not Coupon.");
  await app.dialog().getByRole("button", { name: "Send" }).click();
  await expect(app.artifact.getByText("Say Promo code, not Coupon.")).toBeVisible();
});

guideCase("ask-read", "Access request", ["artifact", "library"], async ({ app }) => {
  await app.open("a1");
  const card = app.card(/wants to read/);
  await expect(card).toContainText("Codex");
  await expect(card).toContainText("payments-api");
  await expect(card).toContainText("The agent's own words, not checked.");
  await expect(card).toContainText("I want the checkout dates");
  await expect(card.getByRole("button", { name: /Allow on macbook/ })).toBeVisible();
  await expect(card.getByRole("button", { name: "Only this session" })).toBeVisible();
  await expect(card.getByRole("button", { name: "Don't allow", exact: true })).toBeVisible();
  await card.getByRole("button", { name: "Only this session" }).click();
  await expect(app.toast(/can read it/)).toBeVisible();
  await app.undo();
  await expect(card.getByRole("button", { name: "Only this session" })).toBeVisible();
});

guideCase("ask-pub", "Publish request", ["artifact", "sharing", "canvas"], async ({ app }) => {
  await app.asksToShare("u2", "s1", ["--to", "Mutex share"], "The finance team wants the Q4 refunds as a link.");
  await app.open("u2");
  const card = app.card(/Claude Code wants to publish/);
  await expect(card).toContainText("A public page on Mutex share. Anybody with the address can read it.");
  await expect(card).toContainText("The finance team wants the Q4 refunds as a link.");
  await expect(card).toContainText("The agent's own words, not checked.");
  await card.getByRole("button", { name: "Don't allow" }).click();
  await expect(app.toast("Not published. Claude Code is told no")).toBeVisible();
  await expect(card).toBeHidden();
  await app.undo();
  await expect(card.getByRole("button", { name: "Allow publishing" })).toBeVisible();
  await card.getByRole("button", { name: "Don't allow" }).click();
  await expect(card).toBeHidden();
});
