import type { Browser, BrowserContext, Page } from "@playwright/test";
import { expect, test } from "../../src/fixtures.ts";

// Public mode only (CADENZA_E2E_MODE=public; scripts/modes/public.sh): the
// three ways to sign in on a fresh browser. Mailpit catches the email,
// Keycloak is the company SSO, Chromium's virtual authenticator holds the passkey.

const mailpit = process.env.CADENZA_E2E_MAILPIT ?? "http://localhost:18494";
const ownerEmail = "owner@acme.dev";

/** Who the browser is signed in as, asked from inside the page with its own cookies. */
function whoAmI(page: Page, api: string): Promise<string> {
  return page.evaluate(async (url) => {
    const res = await fetch(url, { credentials: "include" });
    return res.ok ? ((await res.json()) as { email: string }).email : `HTTP ${res.status}`;
  }, `${api}/api/v1/me`);
}

async function freshPage(browser: Browser): Promise<[BrowserContext, Page]> {
  const ctx = await browser.newContext();
  return [ctx, await ctx.newPage()];
}

test("company SSO: bob signs in through Keycloak", async ({ browser, cadenza }) => {
  const [ctx, page] = await freshPage(browser);
  try {
    await page.goto(cadenza.stack!.web);
    await page.getByRole("button", { name: "Continue with Acme SSO" }).click();
    await page.locator("#username").fill("bob");
    await page.locator("#password").fill(cadenza.stack!.creds["KEYCLOAK_BOB_PASSWORD"]!);
    await page.locator("#kc-login").click();
    await expect(page).toHaveURL(new RegExp(`^${cadenza.stack!.web}`));
    await expect.poll(() => whoAmI(page, cadenza.server.url)).toBe("bob@acme.dev");
  } finally {
    await ctx.close();
  }
});

test("company SSO: somebody new sees the @name made from the company account", async ({ browser, cadenza }) => {
  const [ctx, page] = await freshPage(browser);
  const { client } = cadenza.owner;
  try {
    await page.goto(cadenza.stack!.web);
    await page.getByRole("button", { name: "Continue with Acme SSO" }).click();
    await page.locator("#username").fill("alice");
    await page.locator("#password").fill(cadenza.stack!.creds["KEYCLOAK_ALICE_PASSWORD"]!);
    await page.locator("#kc-login").click();
    await expect(page.getByRole("heading", { level: 1, name: "Your @name" })).toBeVisible();
    await expect(page.getByText("Made from your company account.")).toBeVisible();
    await expect(page.getByRole("textbox", { name: "@name" })).toHaveValue(/^alice/);
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    await expect(page.getByRole("heading", { level: 1, name: /^Library/ })).toBeVisible();
    await expect.poll(() => whoAmI(page, cadenza.server.url)).toBe("alice@acme.dev");
  } finally {
    await ctx.close();
    // The stack is kept between runs, and she is new in each.
    const { accounts } = await client.call("accounts");
    const alice = accounts.find((a) => a.email === "alice@acme.dev");
    if (alice) await client.call("account-remove", { params: { id: alice.id }, body: { confirm: alice.email } });
  }
});

test("email link: the owner signs in with the link Mailpit caught", async ({ browser, cadenza }) => {
  const [ctx, page] = await freshPage(browser);
  try {
    const since = Date.now();
    await page.goto(cadenza.stack!.web);
    await page.getByLabel("Email").fill(ownerEmail);
    await page.getByRole("button", { name: "Email me a sign-in code" }).click();
    await expect.poll(() => latestLink(ownerEmail, since), { timeout: 15_000 }).not.toBe("");
    await page.goto(await latestLink(ownerEmail, since));
    await expect.poll(() => whoAmI(page, cadenza.server.url)).toBe(ownerEmail);
  } finally {
    await ctx.close();
  }
});

test("email code: the owner types the code Mailpit caught", async ({ browser, cadenza }) => {
  const [ctx, page] = await freshPage(browser);
  try {
    const since = Date.now();
    await page.goto(cadenza.stack!.web);
    await page.getByLabel("Email").fill(ownerEmail);
    await page.getByRole("button", { name: "Email me a sign-in code" }).click();
    await expect(page.getByText(`Enter the code we sent to ${ownerEmail}.`)).toBeVisible();
    await expect.poll(() => latestCode(ownerEmail, since), { timeout: 15_000 }).not.toBe("");
    await page.getByLabel("Code").fill(await latestCode(ownerEmail, since));
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect.poll(() => whoAmI(page, cadenza.server.url)).toBe(ownerEmail);
  } finally {
    await ctx.close();
  }
});

test("passkey: add one in Settings, then sign in with it on a fresh browser", async ({ page, browser, cadenza }) => {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  const options = {
    protocol: "ctap2",
    transport: "internal",
    hasResidentKey: true,
    hasUserVerification: true,
    isUserVerified: true,
    automaticPresenceSimulation: true,
  } as const;
  const { authenticatorId } = await cdp.send("WebAuthn.addVirtualAuthenticator", { options });
  const before = await cadenza.owner.client.call("passkeys");

  await page.goto("/settings/account");
  await page.getByRole("button", { name: "Add a passkey" }).last().click();
  const saved = page.getByRole("button", { name: "I saved them" });
  await expect.poll(async () => (await cadenza.owner.client.call("passkeys")).passkeys.length).toBe(before.passkeys.length + 1);
  if (await saved.isVisible()) await saved.click();
  const { credentials } = await cdp.send("WebAuthn.getCredentials", { authenticatorId });
  expect(credentials.length).toBe(1);

  const [ctx, fresh] = await freshPage(browser);
  try {
    const cdp2 = await ctx.newCDPSession(fresh);
    await cdp2.send("WebAuthn.enable");
    const second = await cdp2.send("WebAuthn.addVirtualAuthenticator", { options });
    await cdp2.send("WebAuthn.addCredential", { authenticatorId: second.authenticatorId, credential: credentials[0]! });
    await fresh.goto(cadenza.stack!.web);
    await fresh.getByRole("button", { name: "Continue with a passkey" }).click();
    await expect.poll(() => whoAmI(fresh, cadenza.server.url)).toBe(ownerEmail);
  } finally {
    await ctx.close();
    const after = await cadenza.owner.client.call("passkeys");
    const added = after.passkeys.filter((p) => !before.passkeys.some((b) => b.id === p.id));
    for (const p of added) await cadenza.owner.client.call("passkey-remove", { params: { id: p.id } });
  }
});

/** The text of the newest email to `to` since `since`, or "". */
async function latestMail(to: string, since: number): Promise<string> {
  const list = (await (await fetch(`${mailpit}/api/v1/search?query=${encodeURIComponent(`to:${to}`)}`)).json()) as {
    messages: { ID: string; Created: string }[];
  };
  const recent = list.messages.find((m) => Date.parse(m.Created) >= since - 1000);
  if (!recent) return "";
  return ((await (await fetch(`${mailpit}/api/v1/message/${recent.ID}`)).json()) as { Text: string }).Text;
}

/** The sign-in link in the newest email to `to` since `since`, or "". */
async function latestLink(to: string, since: number): Promise<string> {
  return /https?:\/\/\S+\/signin\/email\S*/.exec(await latestMail(to, since))?.[0] ?? "";
}

/** The 6-digit code in the newest email to `to` since `since`, or "". */
async function latestCode(to: string, since: number): Promise<string> {
  return /^\s+(\d{6})$/m.exec(await latestMail(to, since))?.[1] ?? "";
}
