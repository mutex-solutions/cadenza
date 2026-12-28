import { readFile } from "node:fs/promises";
import { expect, test, type BrowserContext, type CDPSession, type Download, type Page } from "@playwright/test";
import { Machine } from "../src/agent.ts";
import { signInOwner, type Owner } from "../src/owner.ts";
import { sessions } from "../src/scenario.ts";
import { postArtifact } from "../src/seed.ts";
import { startSplit, type SplitStack } from "../src/split.ts";

// A split deployment end to end: the web app on its own host calls the API
// on another host of the same site with the API's cookies. One browser
// signs in with the password, adds a passkey and signs in with it, gets a
// live update over the event stream, answers, uploads and opens files, and
// signs out; another signs in with an emailed link.

const agent = sessions.s1;
const email = "owner@cadenza.localhost";
const sessionCookie = "cadenza_session";

let stack: SplitStack;
let owner: Owner;
let vm: Machine;
let question = "";
const machines = () => ({ vm0: vm, macbook: vm });

// One browser for the signed-in flow, with a virtual passkey authenticator.
let context: BrowserContext;
let page: Page;
let cdp: CDPSession;
let authenticatorId = "";

test.describe.configure({ mode: "serial" });
test.skip(({ browserName }) => browserName !== "chromium", "only Chromium lends a test a passkey (DevTools' virtual authenticator)");

test.beforeAll(async ({ browser }) => {
  stack = await startSplit();
  owner = await signInOwner(stack.apiLocal, stack.log());
  vm = await Machine.pair(stack.apiLocal, owner, "vm0", stack.dir);
  const asked = await postArtifact(machines(), {
    session: "s1",
    title: "Split checkout",
    template: "release-notes",
    ask: { text: "Which queue?", choices: ["River", "Asynq"] },
  });
  question = asked.question!;
  await verifyOwnerEmail();
  context = await browser.newContext();
  page = await context.newPage();
  cdp = await context.newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  ({ authenticatorId } = await cdp.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      transport: "internal",
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  }));
});

test.afterAll(async () => {
  await context?.close();
  await stack?.stop();
});

test.afterEach(async ({}, info) => {
  if (info.status !== info.expectedStatus) await info.attach("server.log", { body: stack.log() });
});

/** Gives the owner a verified email, for the emailed link; the verification link opens the web app. */
async function verifyOwnerEmail(): Promise<void> {
  await owner.client.call("email-address", { body: { email } });
  const verify = await stack.mail.link(email, "/account/verify-email");
  expect(verify.startsWith(`${stack.web}/account/verify-email#`)).toBe(true);
  const token = new URLSearchParams(new URL(verify).hash.slice(1)).get("token") ?? "";
  await owner.client.call("email-verify", { body: { token } });
}

async function sessionHosts(ctx: BrowserContext): Promise<string[]> {
  return (await ctx.cookies()).filter((c) => c.name === sessionCookie).map((c) => c.domain);
}

/** Drops one file on the library, as dragging it in does, and adds it with Done. */
async function dropFile(name: string): Promise<void> {
  await page.goto(`${stack.web}/`);
  const dt = await page.evaluateHandle(async (n) => {
    const d = new DataTransfer();
    if (n.endsWith(".png")) {
      const canvas = new OffscreenCanvas(2, 2);
      canvas.getContext("2d")!.fillRect(0, 0, 2, 2);
      d.items.add(new File([await canvas.convertToBlob({ type: "image/png" })], n, { type: "image/png" }));
    } else d.items.add(new File(["hello from the web host"], n, { type: "text/plain" }));
    return d;
  }, name);
  await page.dispatchEvent("body", "dragenter", { dataTransfer: dt });
  await page.dispatchEvent("body", "drop", { dataTransfer: dt });
  await page.getByRole("dialog", { name: "Upload 1 file" }).getByRole("button", { name: "Done" }).click();
  // A picture's title has no ending, a text file's has.
  await page
    .getByRole("link", { name: new RegExp(name.replace(/\.\w+$/, "")) })
    .first()
    .click();
}

async function signOut(): Promise<void> {
  await page.goto(`${stack.web}/settings/account`);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  expect(await sessionHosts(context)).toEqual([]);
}

test("signs in with the password; the session cookie is the API host's alone", async () => {
  await page.goto(`${stack.web}/`);
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  // The password form is folded under a link when other ways in exist.
  const fold = page.getByRole("button", { name: /password/i });
  if (await fold.count()) await fold.first().click();
  await page.getByLabel("Password").fill("e2e owner password, not a secret");
  await page.getByRole("button", { name: "Sign in with the password" }).click();
  // The owner's first sign-in: their @name is asked for once.
  await expect(page.getByRole("heading", { level: 1, name: "Your @name" })).toBeVisible();
  await page.getByRole("button", { name: "Not now", exact: true }).click();
  await expect(page.getByText("Split checkout").first()).toBeVisible();
  expect(await sessionHosts(context)).toEqual(["api.cadenza.localhost"]);
  expect(await page.evaluate(() => document.cookie)).toBe("");
});

test("adds a passkey for the web app's host, then signs out", async () => {
  await page.goto(`${stack.web}/settings/account`);
  await page.getByRole("button", { name: "Add a passkey" }).last().click();
  await page.getByRole("button", { name: "I saved them" }).click();
  // The list also holds its Add a passkey and New recovery codes rows: count the passkeys.
  const passkeys = page
    .getByRole("list", { name: "Passkeys" })
    .getByRole("listitem")
    .filter({ has: page.getByRole("button", { name: /^Remove / }) });
  await expect(passkeys).toHaveCount(1);
  const { credentials } = await cdp.send("WebAuthn.getCredentials", { authenticatorId });
  expect(credentials.map((c) => c.rpId)).toEqual(["app.cadenza.localhost"]);
  await signOut();
});

test("signs in with the passkey; a new artifact arrives over the event stream", async () => {
  let polls = 0;
  page.on("request", (r) => {
    if (new URL(r.url()).pathname === "/api/v1/events") polls++;
  });
  const streamed = page.waitForResponse(
    (r) =>
      r.url().startsWith(`${stack.api}/api/v1/events/stream`) &&
      r.status() === 200 &&
      (r.headers()["content-type"] ?? "").startsWith("text/event-stream"),
  );
  await page.getByRole("button", { name: "Continue with a passkey" }).click();
  // Signing in returns to the page you signed out from (Settings); the library is one step back.
  await page.getByRole("link", { name: "Library" }).first().click();
  await expect(page.getByText("Split checkout").first()).toBeVisible();
  await streamed;
  await postArtifact(machines(), { session: "s1", title: "Arrived live", template: "release-notes" });
  await page.getByRole("button", { name: /^1 new (or changed )?artifact\. Show it\.$/ }).click();
  await expect(page.getByText("Arrived live").first()).toBeVisible();
  expect(polls).toBe(0);
});

test("answers a question; the agent gets the answer", async () => {
  await page.getByText("Split checkout").first().click();
  const card = page.getByRole("region").filter({ hasText: "Which queue?" }).last();
  await card.getByRole("radio", { name: /Asynq/ }).click();
  await card.getByRole("button", { name: /^Send/ }).click();
  await expect(
    page
      .getByRole("region")
      .filter({ hasText: /You answered/ })
      .last(),
  ).toContainText("Asynq");
  const got = await vm.json<{ status: string }>(agent, ["wait", question, "--timeout", "5s"]);
  expect(got.status).toBe("answered");
});

test("uploads an image and shows it from the API host", async () => {
  await dropFile("split-dot.png");
  const img = page.getByRole("main").locator("img").first();
  await expect(img).toBeVisible();
  await expect.poll(() => img.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth)).toBe(2);
  expect(await img.getAttribute("src")).toMatch(new RegExp(`^(${stack.api}/|blob:)`));
});

test("uploads a file and downloads it from the API host", async () => {
  await dropFile("split-notes.txt");
  const downloaded = new Promise<Download>((resolve) => {
    page.on("download", resolve);
    context.on("page", (p) => p.on("download", resolve));
  });
  await page.getByRole("button", { name: "Download" }).click();
  const file = await downloaded;
  expect(file.url().startsWith(`${stack.api}/`)).toBe(true);
  expect(await readFile(await file.path(), "utf8")).toBe("hello from the web host");
});

test("signs out; the API no longer knows the browser", async () => {
  await signOut();
  const me = await page.evaluate(async (url) => (await fetch(`${url}/api/v1/me`, { credentials: "include" })).status, stack.api);
  expect(me).toBe(401);
});

test("an emailed link opens the web app and signs in there", async ({ page: other, context: otherContext }) => {
  await other.goto(`${stack.web}/signin`);
  await other.getByLabel("Email").fill(email);
  await other.getByRole("button", { name: "Email me a sign-in code" }).click();
  await expect(other.getByRole("status").filter({ hasText: email })).toBeVisible();
  const link = await stack.mail.link(email, "/signin/email");
  expect(link.startsWith(`${stack.web}/signin/email#token=`)).toBe(true);
  await other.goto(link);
  await expect(other.getByText("Split checkout").first()).toBeVisible();
  expect(await sessionHosts(otherContext)).toEqual(["api.cadenza.localhost"]);
});

test("the API answers no other origin of the same site", async ({ page: other }) => {
  // other.cadenza.localhost is the same site as the web app, not its origin.
  await other.goto(`http://other.cadenza.localhost:${new URL(stack.web).port}/config.js`);
  const statuses = await other.evaluate(async (url) => {
    const status = (r: Promise<globalThis.Response>) =>
      r.then(
        (x) => x.status,
        () => 0,
      );
    return [
      await status(fetch(`${url}/api/v1/version`, { credentials: "include" })),
      await status(fetch(`${url}/api/v1/auth/logout`, { method: "POST", credentials: "include" })),
    ];
  }, stack.api);
  expect(statuses).toEqual([0, 0]); // the browser blocks both: no CORS headers for that origin
});
