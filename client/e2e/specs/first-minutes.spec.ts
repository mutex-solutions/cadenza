import { DatabaseSync } from "node:sqlite";
import { expect, test, type Page } from "@playwright/test";
import { signInOwner, type Owner } from "../src/owner.ts";
import { startServer, type RunningServer } from "../src/server.ts";
import { startSmtpSink, type SmtpSink } from "../src/smtp-sink.ts";

// The first minutes of somebody new: an invite link or an email opens the browser, and pages get reloaded or opened
// again on the way. How a reload repeats a form and what a tab keeps is each engine's own: runs in all three.

let server: RunningServer;
let sink: SmtpSink;
let owner: Owner;

test.beforeAll(async () => {
  sink = await startSmtpSink();
  server = await startServer({
    CADENZA_MODE: "",
    CADENZA_SIGNUP: "open",
    CADENZA_SMTP_URL: sink.url,
    CADENZA_SMTP_FROM: "Cadenza <cadenza@e2e.test>",
    CADENZA_TERMS_VERSION: "2026-01",
    CADENZA_TERMS_URL: "https://example.com/terms",
  });
  // The owner accepts the terms with the password.
  const setup = await fetch(`${server.url}/api/v1/auth/setup`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ password: "e2e owner password, not a secret", accept_terms: "2026-01" }),
  });
  expect(setup.status, await setup.text()).toBe(200);
  owner = await signInOwner(server.url);
  await owner.client.call("server-mode-set", { body: { mode: "public" } });
  await owner.client.call("people-set", { body: { handle: "yuki", name: "Yuki" } });
});

test.afterAll(async () => {
  await server?.stop();
  await sink?.stop();
});

/** Set CADENZA_E2E_LOOK to a folder to look at each step on a phone: light, dark and with text at 200 %. */
async function look(page: Page, name: string) {
  const dir = process.env.CADENZA_E2E_LOOK;
  await page.setViewportSize({ width: 390, height: 844 });
  for (const [how, scheme, size] of [
    ["light", "light", ""],
    ["dark", "dark", ""],
    ["large", "light", "32px"],
  ] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    // The app draws its mode itself; a page of the server has none to wait for.
    await page.waitForFunction((mode) => (document.documentElement.dataset.mode ?? mode) === mode, scheme);
    // A page of the server allows no style of its own; its root element's text size is set from here all the same.
    await page.evaluate((px) => (document.documentElement.style.fontSize = px), size);
    await page.evaluate(() => document.fonts.ready.then(() => true));
    expect.soft(await page.evaluate(() => document.documentElement.scrollWidth), `${name}, ${how}`).toBeLessThanOrEqual(390);
    if (dir)
      await page.screenshot({ path: `${dir}/${name}-${test.info().project.name}-${how}.png`, fullPage: true, animations: "disabled" });
  }
  await page.evaluate(() => (document.documentElement.style.fontSize = ""));
}

test("Join this server outlasts a reload, in its own tab", async ({ page, context }) => {
  const { link } = await owner.client.call("invite-link-create", { body: { people: 1, days: 7 } });
  const token = link.split("#token=")[1]!;
  await page.goto(link);
  const title = page.getByRole("heading", { name: "Join this server" });
  await expect(title).toBeVisible();
  await expect(page).not.toHaveURL(/token/);
  await page.reload();
  await expect(title).toBeVisible();
  await expect(page).not.toHaveURL(/token/);
  await look(page, "join-reloaded");
  expect(await page.evaluate(() => JSON.stringify({ ...localStorage }))).not.toContain(token);

  const other = await context.newPage();
  await other.goto(page.url());
  await expect(other.getByLabel("Your name")).toHaveCount(0);
  await other.close();

  await page.getByLabel("Your name").fill("Mai");
  await page.getByRole("checkbox").check();
  await page.getByRole("button", { name: "Join as a member" }).click();
  await expect(page.getByRole("heading", { name: "Your recovery codes" })).toBeVisible();
  await look(page, "recovery-codes");
  expect(await page.evaluate(() => JSON.stringify({ ...sessionStorage }))).not.toContain(token);
  await page.reload();
  await expect(page.getByRole("heading", { name: "Your @name" })).toBeVisible();
});

test("two tabs with the same invite link make one account, and another browser reads that the link was used", async ({
  page,
  context,
  browser,
}) => {
  const { link } = await owner.client.call("invite-link-create", { body: { people: 1, days: 7 } });
  const second = await context.newPage();
  for (const tab of [page, second]) {
    await tab.goto(link);
    await tab.getByLabel("Your name").fill("Bo");
    await tab.getByRole("checkbox").check();
  }
  await Promise.all([page, second].map((tab) => tab.getByRole("button", { name: "Join as a member" }).click()));
  // One of them made the account and shows its codes; the other opens it.
  const codes = (tab: Page) => tab.getByRole("heading", { name: "Your recovery codes" });
  for (const tab of [page, second]) await tab.getByRole("heading", { name: /^Your (recovery codes|@name)$/ }).waitFor();
  const [first, other] = (await codes(page).isVisible()) ? [page, second] : [second, page];
  await expect(other.getByRole("heading", { name: "Your @name" })).toBeVisible();
  await expect(codes(first)).toBeVisible();
  const { accounts } = await owner.client.call("accounts", {});
  expect(accounts.filter((a) => a.name === "Bo")).toHaveLength(1);

  const late = await context.newPage();
  await late.goto(link);
  await expect(late.getByRole("heading", { name: /^Library/ })).toBeVisible();
  await expect(codes(first)).toBeVisible();

  const stranger = await (await browser.newContext()).newPage();
  await stranger.goto(link);
  await expect(stranger.getByText("If you already joined, sign in.")).toHaveCount(1);
  await expect(stranger.getByLabel("Your name")).toHaveCount(0);
  await look(stranger, "used-invite-link");
  await stranger.context().close();
});

test("a new link pasted over a used or expired one opens, the same link keeps the name typed, and Back leaves the new one", async ({
  page,
  browser,
}) => {
  const make = () => owner.client.call("invite-link-create", { body: { people: 1, days: 7 } });
  const [used, expired, fresh] = [await make(), await make(), await make()];
  const join = async (tab: Page, name: string) => {
    await tab.getByLabel("Your name").fill(name);
    await tab.getByRole("checkbox").check();
    await tab.getByRole("button", { name: "Join as a member" }).click();
    await expect(tab.getByRole("heading", { name: "Your recovery codes" })).toBeVisible();
  };
  const first = await (await browser.newContext()).newPage();
  await first.goto(used.link);
  await join(first, "Kim");
  await first.context().close();
  const db = new DatabaseSync(`${server.dir}/data/cadenza.db`, { timeout: 10_000 });
  db.prepare("UPDATE invite_links SET expires_at = 1 WHERE id = ?").run(expired.id);
  db.close();

  // An address that differs only after # goes the way a pasted one does: the browser itself loads nothing.
  const name = page.getByLabel("Your name");
  await page.goto(used.link);
  await expect(page.getByText("If you already joined, sign in.")).toBeVisible();
  await page.goto(expired.link);
  await expect(page.getByText("If you already joined, sign in.")).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Back to sign in" })).toBeVisible();
  await page.goto(fresh.link);
  await expect(name).toBeVisible();
  await expect(page).not.toHaveURL(/token/);

  await name.fill("Lan");
  await page.goto(fresh.link);
  await expect(page).not.toHaveURL(/token/);
  await expect(name).toHaveValue("Lan");

  await page.goBack();
  await expect(name).toBeVisible();
  await expect(page).not.toHaveURL(/token/);
  await join(page, "Lan");
  const { accounts } = await owner.client.call("accounts", {});
  expect(accounts.filter((a) => a.name === "Lan")).toHaveLength(1);
});

test("a new link pasted over the page that verifies an address is the one that is used", async ({ page }) => {
  const sent: unknown[] = [];
  page.on("request", (r) => void (r.url().endsWith("/auth/email/verify") && sent.push(r.postDataJSON())));
  for (const token of ["one", "two"]) {
    await page.goto(`${server.url}/account/verify-email#token=${token}`);
    await expect.poll(() => sent.at(-1)).toEqual({ token });
    await expect(page).not.toHaveURL(/token/);
  }
});

test("an invitation's email is sent once, its link works after a reload, and later the invitation leads to sign-in", async ({
  page,
  browserName,
}) => {
  const email = `mai-${browserName}@acme.dev`;
  const made = await owner.client.call("invite-create", { body: { email, role: "member" } });
  const before = sink.mail.length;
  await page.goto(made.link);
  await page.getByRole("button", { name: "Email me a sign-in link" }).click();
  const sent = page.getByRole("heading", { name: "Check your email" });
  await expect(sent).toBeVisible();
  const link = await sink.linkFor(email, "/signin/email", before);
  await page.reload();
  await expect(sent).toBeVisible();
  await look(page, "check-your-email");
  // Back at the invitation, and the button once more.
  await page.goBack();
  await page.getByRole("button", { name: "Email me a sign-in link" }).click();
  await expect(sent).toBeVisible();

  await page.goto(link);
  await expect(page.getByRole("heading", { name: "Your @name" })).toBeVisible();
  expect(sink.mail.slice(before).filter((m) => m.to.includes(email))).toHaveLength(1);

  await page.context().clearCookies();
  await page.goto(link);
  await expect(page.getByRole("heading", { name: "Couldn't sign you in" })).toBeVisible();
  await look(page, "used-link");
  await page.getByRole("link", { name: "Request a new link" }).click();
  await expect(page.getByRole("heading", { name: "This invite doesn't work any more" })).toBeVisible();
  await expect(page.getByText("If you already joined, sign in.")).toHaveCount(1);
  await expect(page.getByText("Ask whoever invited you")).toHaveCount(0);
  await look(page, "used-invitation");
  await page.getByRole("link", { name: "Sign in" }).click();
  await expect(page.getByRole("textbox", { name: "Email" })).toBeVisible();
});

test("a new member is asked for the terms in words for a member, and the code screen outlasts a reload", async ({ page, browserName }) => {
  const email = `new-${browserName}@acme.dev`;
  const before = sink.mail.length;
  await page.goto(`${server.url}/`);
  await page.getByRole("textbox", { name: "Email" }).fill(email);
  const ask = page.getByRole("button", { name: "Email me a sign-in code" });
  await ask.click();
  await expect(page.getByRole("alert")).toHaveText("Accept the terms to continue.");
  await look(page, "terms");
  await page.getByRole("checkbox").check();
  await ask.click();
  await page.getByLabel("Code").waitFor();
  await page.reload();
  await expect(page.getByText(`Enter the code we sent to ${email}.`)).toBeVisible();
  await look(page, "code-reloaded");
  await page.getByLabel("Code").fill(await sink.codeFor(email, before));
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Your @name" })).toBeVisible();
});
