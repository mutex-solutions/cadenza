import { execFile } from "node:child_process";
import { generateKeyPairSync } from "node:crypto";
import { writeFile } from "node:fs/promises";
import { createServer } from "node:http";
import { join } from "node:path";
import { chromium, expect, test, type Browser, type BrowserContext, type Page } from "@playwright/test";
import { Machine } from "../src/agent.ts";
import { sessionCookie, signInOwner, type Owner } from "../src/owner.ts";
import { scratchDir, serverBin } from "../src/paths.ts";
import { postArtifact } from "../src/seed.ts";
import { startPeopleServer } from "../src/seed-people.ts";
import { startServer, type OwnServer, type RunningServer } from "../src/server.ts";
import { startSplit } from "../src/split.ts";

// Three promises as a person meets them: who can read what a notification shows, a web app on an unrelated
// domain, and what to do without a passkey (docs/reference/server-commands.md).

const VI = "Đề xuất chuyển hàng đợi công việc sang River: những rủi ro cần quyết định trước khi phát hành phiên bản mới";

const choice = (page: Page, name: "No names" | "Who and where" | "Everything") => page.getByRole("radio", { name: new RegExp(`^${name}`) });
const readers = (page: Page) => page.getByText(/can read what a notification shows\.$/);

async function signedIn(browser: Browser, server: RunningServer, token: string, options = {}): Promise<BrowserContext> {
  const ctx = await browser.newContext(options);
  await ctx.addCookies([{ name: sessionCookie, value: token, url: server.url }]);
  return ctx;
}

async function openSettings(ctx: BrowserContext, server: RunningServer, configStatus?: number): Promise<Page> {
  const page = await ctx.newPage();
  const [config] = await Promise.all([
    configStatus === undefined ? undefined : page.waitForResponse(`${server.url}/api/v1/push/config`),
    page.goto(`${server.url}/settings/notifications`),
  ]);
  if (configStatus !== undefined) expect(config?.status()).toBe(configStatus);
  await expect(choice(page, "No names")).toBeVisible();
  return page;
}

/** A Google service account file that is never used: nothing is sent. */
async function serviceAccount(): Promise<string> {
  const { privateKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
  const path = join(scratchDir, `fcm-${process.pid}-${Date.now()}.json`);
  await writeFile(
    path,
    JSON.stringify({
      type: "service_account",
      project_id: "p",
      private_key_id: "1",
      private_key: privateKey.export({ type: "pkcs8", format: "pem" }),
      client_email: "a@p.iam.gserviceaccount.com",
      token_uri: "http://127.0.0.1:9/token",
    }),
  );
  return path;
}

const setups: { name: string; env: () => Promise<Record<string, string>>; carriers: string }[] = [
  { name: "official relay", env: async () => ({}), carriers: "Our relay and Apple or Google" },
  {
    name: "own relay",
    env: async () => ({ CADENZA_PUSH_RELAY: "https://push.example.com" }),
    carriers: "This server's relay and Apple or Google",
  },
  { name: "browsers only", env: async () => ({ CADENZA_PUSH_RELAY: "off" }), carriers: "" },
  { name: "expo", env: async () => ({ CADENZA_PUSH_RELAY: "off", CADENZA_EXPO: "1" }), carriers: "Expo and Apple or Google" },
  {
    name: "firebase",
    env: async () => ({ CADENZA_PUSH_RELAY: "off", CADENZA_FCM_SERVICE_ACCOUNT_FILE: await serviceAccount() }),
    carriers: "Google",
  },
];
for (const s of setups) {
  test(`Preview names who can read it: ${s.name}`, async ({ browser }) => {
    const server = await startServer(await s.env());
    try {
      const owner = await signInOwner(server.url);
      const ctx = await signedIn(browser, server, owner.token);
      const page = await openSettings(ctx, server, 200);
      const named = () =>
        s.carriers
          ? expect(readers(page)).toHaveText(`${s.carriers} can read what a notification shows.`)
          : expect(readers(page)).toHaveCount(0);
      await expect(choice(page, "Everything")).toBeEnabled();
      await named();
      await choice(page, "Everything").click();
      await expect(page.getByText("Notifications show everything")).toBeVisible();
      await page.reload();
      await expect(choice(page, "Everything")).toBeChecked();
      await named();
      await ctx.close();
    } finally {
      await server.stop();
    }
  });
}

test("a relay gets who and where by default, no name with No names, and a title only with everything", async () => {
  const got: string[] = [];
  const relay = createServer((req, res) => {
    let body = "";
    req.on("data", (b: Buffer) => (body += b.toString("utf8")));
    req.on("end", () => {
      got.push(body);
      res.end("{}");
    });
  });
  await new Promise<void>((r) => relay.listen(0, "127.0.0.1", r));
  const { port } = relay.address() as { port: number };
  const server = await startServer({ CADENZA_PUSH_RELAY: `http://127.0.0.1:${port}` });
  try {
    const owner = await signInOwner(server.url);
    const machines = {
      vm0: await Machine.pair(server.url, owner, "vm0", server.dir),
      macbook: await Machine.pair(server.url, owner, "macbook", server.dir),
    };
    await owner.client.call("device-register", { body: { provider: "relay", token: { handle: "h" }, name: "Phone" } });
    // Two sessions of two agents: Claude Code and Codex.
    const post = async (round: string) => {
      const from = got.length;
      await postArtifact(machines, { session: "s1", title: `${round}: ${VI}`, template: "plan" });
      await postArtifact(machines, { session: "s3", title: `Payment retry ${round}`, template: "plan" });
      await expect.poll(() => got.length, { timeout: 15_000 }).toBeGreaterThanOrEqual(from + 2);
      return got.slice(from);
    };
    // Nobody chose yet.
    const named = (await post("who")).join("\n");
    expect(named).toMatch(/Claude Code[^"]*","body":"On “vm0”\./);
    expect(named).not.toMatch(/Đề xuất|Payment/);
    await owner.client.call("notification-settings-change", { body: { shows: "nothing" } });
    const hidden = await post("one");
    for (const b of hidden) expect(b).not.toMatch(/title|Đề xuất|Payment|claude|codex|vm0|macbook/i);
    // As an app that knows only private titles turns them off.
    const prefs = await owner.client.call("notification-settings");
    await owner.client.call("notification-settings-set", { body: { ...prefs, private_titles: false } });
    const shown = (await post("two")).join("\n");
    expect(shown).toContain("Đề xuất chuyển hàng đợi");
    expect(shown).toContain("Payment retry");
  } finally {
    await server.stop();
    relay.close();
  }
});

test.describe("doing it wrong", () => {
  let server: RunningServer;
  let owner: Owner;
  test.beforeEach(async () => {
    server = await startServer();
    owner = await signInOwner(server.url);
  });
  test.afterEach(() => server.stop());

  test("offline: it says so, the choice stays, and it works again online; back and forward keep it", async ({ browser }) => {
    const ctx = await signedIn(browser, server, owner.token, { viewport: { width: 390, height: 844 } });
    const page = await openSettings(ctx, server);
    await ctx.setOffline(true);
    await choice(page, "Everything").click();
    await expect(page.getByRole("alert").first()).toBeVisible();
    await expect(choice(page, "Who and where")).toBeChecked();
    await ctx.setOffline(false);
    await choice(page, "Everything").click();
    await expect(choice(page, "Everything")).toBeChecked();
    await expect(page.getByText("Saving…")).toHaveCount(0);
    await page.goto(`${server.url}/settings/clients`);
    await page.goBack();
    await expect(choice(page, "Everything")).toBeChecked();
    await ctx.close();
  });

  const CHANGE = "**/api/v1/notifications/settings/change";
  const stored = async () => (await owner.client.call("notification-settings")).shows;

  test("a choice arrives though the page is left at once", async ({ browser }) => {
    const ctx = await signedIn(browser, server, owner.token);
    const page = await openSettings(ctx, server);
    await expect(choice(page, "Everything")).toBeEnabled();
    // Whatever the page would read first now never gets an answer.
    await ctx.route("**/api/v1/notifications/settings", () => {});
    await choice(page, "Everything").click();
    await expect(choice(page, "Everything")).toBeChecked();
    await page.goto("about:blank");
    await expect.poll(stored).toBe("everything");
    await ctx.close();
  });

  test("who leaves while Everything still waits has the older choice, and the page says so", async ({ browser }) => {
    const ctx = await signedIn(browser, server, owner.token, { serviceWorkers: "block" });
    const page = await openSettings(ctx, server);
    await expect(choice(page, "Everything")).toBeEnabled();
    // No names never gets an answer, so Everything, chosen after it, waits.
    const first = page.waitForRequest(CHANGE);
    const sent: (string | null)[] = [];
    await page.route(CHANGE, (r) => void sent.push(r.request().postData()));
    await choice(page, "No names").click();
    await first;
    await choice(page, "Everything").click();
    await expect(choice(page, "Everything")).toBeChecked();
    await expect(page.getByText("Saving…")).toBeVisible();
    await page.goto("about:blank");
    await page.unroute(CHANGE);
    await page.goto(`${server.url}/settings/notifications`);
    await expect(choice(page, "No names")).toBeChecked();
    await expect(page.getByText("Saving…")).toHaveCount(0);
    await expect.poll(stored).toBe("nothing");
    expect(sent.join()).not.toContain("everything");
    await ctx.close();
  });

  for (const start of ["who", "nothing"])
    test(`Everything that arrives after No names is refused, starting from ${start}`, async ({ browser }) => {
      await owner.client.call("notification-settings-change", { body: { shows: start } });
      const ctx = await signedIn(browser, server, owner.token, { serviceWorkers: "block" });
      const page = await openSettings(ctx, server);
      let release = () => {};
      const held = new Promise<void>((r) => (release = r));
      const first = page.waitForRequest(CHANGE);
      await page.route(CHANGE, (r) => held.then(() => r.continue()), { times: 1 });
      await choice(page, "Everything").click();
      const late = (await first).response();
      await choice(page, "No names").click();
      await expect(page.getByText("Notifications show no names")).toBeVisible();
      release();
      expect((await late)?.status()).toBe(409);
      expect(await stored()).toBe("nothing");
      await expect(choice(page, "No names")).toBeChecked();
      await page.reload();
      await expect(choice(page, "No names")).toBeChecked();
      await ctx.close();
    });

  test("a page that is behind another device can't show more than that one chose", async ({ browser }) => {
    const [phone, laptop] = [await signedIn(browser, server, owner.token), await signedIn(browser, server, owner.token)];
    const behind = await openSettings(laptop, server);
    await expect(choice(behind, "Everything")).toBeEnabled();
    const ahead = await openSettings(phone, server);
    await choice(ahead, "No names").click();
    await expect(ahead.getByText("Notifications show no names")).toBeVisible();
    await choice(behind, "Everything").click();
    await expect(behind.getByText("Not saved. Try again.")).toBeVisible();
    await expect(choice(behind, "No names")).toBeChecked();
    expect(await stored()).toBe("nothing");
    await choice(behind, "Everything").click();
    await expect(behind.getByText("Notifications show everything")).toBeVisible();
    expect(await stored()).toBe("everything");
    await Promise.all([phone.close(), laptop.close()]);
  });

  test("No names that never got through holds in this browser and goes when the app opens again", async ({ browser }) => {
    await owner.client.call("notification-settings-change", { body: { shows: "everything" } });
    const ctx = await signedIn(browser, server, owner.token, { serviceWorkers: "block" });
    const page = await openSettings(ctx, server);
    const holds = (p: Page) => p.evaluate(() => caches.has("cadenza-shows-less"));
    await page.route(CHANGE, (r) => r.abort());
    await choice(page, "No names").click();
    await expect(page.getByText(/^Not saved on the server yet/)).toBeVisible();
    await expect(choice(page, "No names")).toBeChecked();
    expect(await holds(page)).toBe(true);
    await page.close();
    expect(await stored()).toBe("everything");
    const next = await ctx.newPage();
    await next.goto(server.url);
    await expect.poll(stored).toBe("nothing");
    await expect.poll(() => holds(next)).toBe(false);
    await ctx.close();
  });

  test("the server doesn't say who can read them: the choice still works and names our relay", async ({ browser }) => {
    // In WebKit the service worker can bypass the route and the real 200 names the same relay.
    const ctx = await signedIn(browser, server, owner.token, { serviceWorkers: "block" });
    await ctx.route("**/api/v1/push/config", (r) => r.fulfill({ status: 500, body: "{}" }));
    const page = await openSettings(ctx, server, 500);
    await expect(readers(page)).toContainText("Our relay and Apple or Google");
    await expect(page.getByRole("alert")).toHaveCount(0);
    await choice(page, "Everything").click();
    await expect(choice(page, "Everything")).toBeChecked();
    await ctx.close();
  });

  test("a second tab that is behind doesn't turn titles on again when it changes something else", async ({ browser }) => {
    const ctx = await signedIn(browser, server, owner.token);
    const prefs = await owner.client.call("notification-settings");
    await owner.client.call("notification-settings-set", { body: { ...prefs, private_titles: false } });
    const behind = await openSettings(ctx, server);
    const ahead = await openSettings(ctx, server);
    await choice(ahead, "No names").click();
    await expect(choice(ahead, "No names")).toBeChecked();
    await behind.getByRole("switch", { name: "Quiet hours" }).click();
    await expect(behind.getByRole("switch", { name: "Quiet hours" })).toBeChecked();
    expect((await owner.client.call("notification-settings")).private_titles).toBe(true);
    await ctx.close();
  });
});

test("a choice that waits in this browser is never another account's", async ({ browser }) => {
  const { owner, server, join, stop } = await startPeopleServer();
  try {
    const other = await join("other", "Other");
    await other.client.call("notification-settings-change", { body: { shows: "everything" } });
    const ctx = await signedIn(browser, server, owner.token, { serviceWorkers: "block" });
    const page = await openSettings(ctx, server);
    await page.route("**/api/v1/notifications/settings/change", (r) => r.abort());
    await choice(page, "No names").click();
    await expect(page.getByText(/^Not saved on the server yet/)).toBeVisible();
    await page.close();
    await ctx.addCookies([{ name: sessionCookie, value: other.token, url: server.url }]);
    const next = await openSettings(ctx, server);
    await expect(choice(next, "Everything")).toBeChecked();
    await expect.poll(() => next.evaluate(() => caches.has("cadenza-shows-less"))).toBe(false);
    expect(await next.evaluate(() => localStorage.getItem("cadenza.notify-shows"))).toBeNull();
    expect((await other.client.call("notification-settings")).shows).toBe("everything");
    await ctx.close();
  } finally {
    await stop();
  }
});

const warning = "nobody can sign in to the web app";

test("a web app on an unrelated domain: the server warns, and a browser really can't sign in", async () => {
  const stack = await startSplit({ api: "api.cadenza-one.test", web: "cadenza-two.test" });
  const browser = await chromium.launch({ args: ["--host-resolver-rules=MAP *.test 127.0.0.1, MAP cadenza-two.test 127.0.0.1"] });
  try {
    const owner = await signInOwner(stack.apiLocal, stack.log());
    const warned = stack
      .log()
      .split("\n")
      .filter((l) => l.includes(warning));
    expect(warned).toHaveLength(1);
    expect(warned[0]).toContain(stack.web);
    expect(warned[0]).toContain(stack.api);
    // Agents keep working.
    const vm0 = await Machine.pair(stack.apiLocal, owner, "vm0", stack.dir);
    await postArtifact({ vm0, macbook: vm0 }, { session: "s1", title: "Still arrives", template: "plan" });
    const page = await browser.newPage();
    await page.goto(`${stack.web}/`);
    // The page learns from the server how to sign in: the password's field, or a button that unfolds it, comes after the title.
    const password = page.getByLabel("Password");
    const fold = page.getByRole("button", { name: /password/i });
    await expect(password.or(fold).first()).toBeVisible();
    if (!(await password.isVisible())) await fold.first().click();
    await password.fill("e2e owner password, not a secret");
    const answer = page.waitForResponse((r) => r.url().endsWith("/auth/login"));
    await page.getByRole("button", { name: "Sign in with the password" }).click();
    expect((await answer).status()).toBe(200);
    await page.waitForLoadState("networkidle");
    await expect(page.getByText("Still arrives")).toHaveCount(0);
    const me = await page.evaluate(async (u) => (await fetch(`${u}/api/v1/me`, { credentials: "include" })).status, stack.api);
    expect(me).toBe(401);
  } finally {
    await browser.close();
    await stack.stop();
  }
});

test("two addresses under one parent, and one address, give no warning", async () => {
  // Names from the public internet; the server starts without looking them up, and no browser opens them.
  const [split, one] = await Promise.all([startSplit({ api: "api.example.com", web: "app.example.com" }), startServer()]);
  expect(split.log()).not.toContain(warning);
  expect(one.log()).not.toContain(warning);
  await Promise.all([split.stop(), one.stop()]);
});

test("two home names under one parent are told apart: only Safari and iPhones can't sign in", async () => {
  const split = await startSplit();
  expect(split.log()).toContain(`${warning} with Safari or on an iPhone`);
  expect(split.log()).not.toContain("on another domain");
  await split.stop();
});

/** Runs a server command on the server's own computer, as its owner would. */
function onServer(server: RunningServer, args: string[], input: string): Promise<{ code: number; out: string }> {
  return new Promise((resolve) => {
    const p = execFile(
      serverBin(),
      args,
      {
        env: {
          ...process.env,
          CADENZA_ADDR: new URL(server.url).host.replace("localhost", "127.0.0.1"),
          CADENZA_PUBLIC_URL: server.url,
          CADENZA_DATA_DIR: join(server.dir, "data"),
          CADENZA_DATABASE: `sqlite:${join(server.dir, "data", "cadenza.db")}`,
        },
      },
      (err, stdout, stderr) => resolve({ code: err ? 1 : 0, out: stdout + stderr }),
    );
    p.stdin?.end(input);
  });
}

/** A passkey device in the browser that always says yes. */
const authenticator = {
  protocol: "ctap2" as const,
  transport: "internal" as const,
  hasResidentKey: true,
  hasUserVerification: true,
  isUserVerified: true,
  automaticPresenceSimulation: true,
};

/** Adds the owner's first passkey, loses it, and returns the recovery codes. */
async function losePasskey(ctx: BrowserContext, server: RunningServer): Promise<string[]> {
  const page = await ctx.newPage();
  const cdp = await ctx.newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  const { authenticatorId } = await cdp.send("WebAuthn.addVirtualAuthenticator", { options: authenticator });
  await page.goto(`${server.url}/settings/account`);
  await page.getByRole("button", { name: "Add a passkey" }).last().click();
  await expect(page.getByRole("button", { name: "I saved them" })).toBeVisible();
  const text = await page.getByRole("dialog").innerText();
  const codes = text.match(/\b(?:[a-z2-7]{5}-){4}[a-z2-7]{6}\b/g) ?? [];
  expect(codes).toHaveLength(10);
  await page.getByRole("button", { name: "I saved them" }).click();
  // The passkey is lost.
  await cdp.send("WebAuthn.removeVirtualAuthenticator", { authenticatorId });
  return codes;
}

/** The owner's console command needs the server stopped, and doesn't replace the passkey. */
async function resetDoesNotReplaceIt(server: OwnServer): Promise<void> {
  const reset = () => onServer(server, ["owner", "reset-password"], "a brand new password 1\n");
  expect((await reset()).out).toContain("another Cadenza server is using this database");
  await server.outage(async () => {
    expect((await reset()).code).toBe(0);
  });
  const refused = await fetch(`${server.url}/api/v1/auth/login`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ password: "a brand new password 1" }),
  });
  expect(refused.status).toBe(403);
}

/** A device that is still signed in lets a new browser in: the sign-in page offers it. */
async function codeFromSignedInDevice(browser: Browser, server: RunningServer, owner: Owner): Promise<void> {
  const other = await browser.newContext();
  const fresh = await other.newPage();
  await fresh.goto(`${server.url}/`);
  await fresh.getByRole("button", { name: "Use a code from a signed-in device" }).click();
  const code = (await fresh.locator(".ob-code b").innerText()).trim();
  await owner.client.call("trusted-device-approve", { body: { code } });
  await expect(fresh.getByRole("heading", { name: /^Library/ })).toBeVisible({ timeout: 15_000 });
  const viaDevice = await fresh.evaluate(async () => (await fetch("/api/v1/me")).status);
  expect(viaDevice).toBe(200);
  // That sign-in is not a recent one, and can still export the account.
  expect(await fresh.evaluate(async () => (await fetch("/api/v1/account/export")).status)).toBe(200);
  const add = await fresh.evaluate(async () => {
    const csrf = /cadenza_csrf=([^;]+)/.exec(document.cookie)?.[1] ?? "";
    const headers = { "content-type": "application/json", "X-Cadenza-CSRF": csrf };
    const r = await fetch("/api/v1/auth/passkeys/start", { method: "POST", headers, body: '{"name":"x"}' });
    return r.status;
  });
  expect(add).toBe(403);
  await other.close();
}

/** A recovery code: once, then a new passkey, the lost one removed and new codes. */
async function recover(browser: Browser, server: RunningServer, recovery: string): Promise<void> {
  const third = await browser.newContext({ viewport: { width: 390, height: 844 } });
  const back = await third.newPage();
  const cdp2 = await third.newCDPSession(back);
  await cdp2.send("WebAuthn.enable");
  await cdp2.send("WebAuthn.addVirtualAuthenticator", { options: authenticator });
  await back.goto(`${server.url}/`);
  await back.getByRole("button", { name: "Use a recovery code" }).click();
  await back.getByLabel("Recovery code").fill("aaaaa-aaaaa");
  await back.getByRole("button", { name: "Sign in with the code" }).click();
  await expect(back.getByRole("alert")).toContainText("each recovery code works once");
  await back.getByLabel("Recovery code").fill(recovery);
  await back.getByRole("button", { name: "Sign in with the code" }).click();
  await expect(back.getByRole("heading", { name: "Sign in" })).toHaveCount(0);
  const again = await fetch(`${server.url}/api/v1/auth/recovery`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ code: recovery }),
  });
  expect(again.status).toBe(401);
  await back.goto(`${server.url}/settings/account`);
  const list = back.getByRole("list", { name: "Passkeys" });
  await expect(list.getByRole("button", { name: /^Remove / })).toHaveCount(1);
  await list.getByRole("button", { name: /^Remove / }).click();
  await back.getByRole("dialog").getByRole("button", { name: "Remove" }).click();
  await expect(list.getByRole("button", { name: /^Remove / })).toHaveCount(0);
  await list.getByRole("button", { name: "Add a passkey" }).click();
  await expect(back.getByRole("button", { name: "I saved them" })).toBeVisible();
  await back.getByRole("button", { name: "I saved them" }).click();
  await expect(list.getByRole("button", { name: /^Remove / })).toHaveCount(1);
  await list.getByRole("button", { name: /New recovery codes/ }).click();
  await expect(back.getByRole("button", { name: "I saved them" })).toBeVisible();
  await third.close();
}

test("a lost passkey on a Public server: what the docs say, step by step", async ({ browser, browserName }) => {
  test.skip(browserName !== "chromium", "only Chromium lends a test a passkey (DevTools' virtual authenticator)");
  test.setTimeout(90_000);
  const server = await startServer({ CADENZA_MODE: "", CADENZA_WEB_SOURCES: "off" }, "localhost");
  try {
    const owner = await signInOwner(server.url);
    await owner.client.call("server-mode-set", { body: { mode: "public" } });
    const ctx = await signedIn(browser, server, owner.token);
    const codes = await losePasskey(ctx, server);
    await codeFromSignedInDevice(browser, server, owner);
    await recover(browser, server, codes[0]!);
    // A password reset signs out all devices and cancels the recovery codes.
    await resetDoesNotReplaceIt(server);
    await ctx.close();
  } finally {
    await server.stop();
  }
});
