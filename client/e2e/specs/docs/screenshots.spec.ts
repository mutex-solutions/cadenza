import { spawn, type ChildProcess } from "node:child_process";
import { mkdtemp, writeFile } from "node:fs/promises";
import { join } from "node:path";
import type { BrowserContext, Locator, Page } from "@playwright/test";
import { expect, test } from "../../src/fixtures.ts";
import { cliBin, scratchDir, serverBin } from "../../src/paths.ts";

// The docs' screenshots (<page>-<what>.webp, for the company site's docs), taken from the
// seeded Local stack: scripts/docs-screenshots.sh runs this file alone with
// CADENZA_E2E_DOCS set to the folder to write, once per theme
// (CADENZA_E2E_THEME light or dark; dark files end in -dark). Web only,
// 1280×800, each cropped to the element the page talks about.

const out = process.env.CADENZA_E2E_DOCS ?? "";
const theme = process.env.CADENZA_E2E_THEME === "dark" ? "dark" : "light";

test.use({ colorScheme: theme, viewport: { width: 1280, height: 800 } });

/** Saves a WebP of the element (or of the whole window), encoded by the browser: Playwright writes PNG and JPEG only. */
async function shot(context: BrowserContext, target: Locator | Page, name: string): Promise<void> {
  const page = "page" in target ? target.page() : target;
  // The hidden toast sits below the window; an element taller than the window would show it.
  await page.addStyleTag({ content: ".toast:not(.on) { visibility: hidden; }" });
  if ("page" in target) await target.scrollIntoViewIfNeeded();
  const png = await target.screenshot({ animations: "disabled", caret: "hide" });
  const blank = await context.newPage();
  try {
    const webp = await blank.evaluate(async (b64) => {
      const img = new Image();
      img.src = `data:image/png;base64,${b64}`;
      await img.decode();
      const canvas = document.createElement("canvas");
      canvas.width = img.naturalWidth;
      canvas.height = img.naturalHeight;
      canvas.getContext("2d")!.drawImage(img, 0, 0);
      return canvas.toDataURL("image/webp", 0.9).split(",")[1]!;
    }, png.toString("base64"));
    await writeFile(join(out, `${name}${theme === "dark" ? "-dark" : ""}.webp`), Buffer.from(webp, "base64"));
  } finally {
    await blank.close();
  }
}

/** Starts `cadenza login` on a new, unpaired machine and returns its pairing code. */
async function pendingLogin(server: string, name: string): Promise<{ code: string; proc: ChildProcess }> {
  const home = await mkdtemp(join(scratchDir, "docs-login-"));
  const proc = spawn(cliBin(), ["login", server, "--name", name, "--no-browser"], {
    env: { PATH: process.env.PATH, HOME: home, CADENZA_CONFIG_DIR: join(home, "config") },
  });
  const code = await new Promise<string>((resolve, reject) => {
    let stderr = "";
    proc.stderr?.on("data", (b: Buffer) => {
      stderr += b.toString();
      const found = /Pairing code: (\S+)/.exec(stderr);
      if (found?.[1]) resolve(found[1]);
    });
    proc.once("exit", (c) => reject(new Error(`cadenza login exited with ${c}: ${stderr}`)));
  });
  return { code, proc };
}

/** A fresh server with no owner yet, for the first-run page. */
async function freshServer(port: number): Promise<ChildProcess> {
  const data = await mkdtemp(join(scratchDir, "docs-fresh-"));
  const url = `http://127.0.0.1:${port}`;
  const proc = spawn(serverBin(), [], {
    env: {
      PATH: process.env.PATH,
      CADENZA_ADDR: `127.0.0.1:${port}`,
      CADENZA_PUBLIC_URL: url,
      CADENZA_DATA_DIR: data,
      CADENZA_PUSH_RELAY: "off",
      CADENZA_DISCOVERY: "off",
    },
    stdio: "ignore",
  });
  try {
    await expect.poll(async () => (await fetch(`${url}/healthz`).catch(() => null))?.ok ?? false, { timeout: 15_000 }).toBe(true);
  } catch (e) {
    proc.kill();
    throw e;
  }
  return proc;
}

async function settingsSection(page: Page, name: string): Promise<Locator> {
  await page.goto(`/settings/${name.toLowerCase()}`);
  const section = page.getByRole("region", { name, exact: true }).first();
  await section.waitFor();
  return section;
}

test.skip(!out, "run through scripts/docs-screenshots.sh");

test("library overview", async ({ app, page, context }) => {
  await app.gotoLibrary();
  await expect(app.row("Checkout redesign").first()).toBeVisible();
  await shot(context, page, "index-library");
  await shot(context, app.library, "your-first-post-library");
});

test("library filtered to what needs you", async ({ app, page, context }) => {
  await app.gotoLibrary();
  await app.chip("Needs you").first().click();
  await app.pickFilter("vm0");
  await page.keyboard.press("Escape");
  await expect(app.resultLine).toBeVisible();
  await shot(context, app.library, "find-things-in-the-library-filtered");
});

test("an agent's post", async ({ app, context }) => {
  await app.open("a1");
  await shot(context, app.artifact, "your-first-post-artifact");
});

test("a review card", async ({ app, context }) => {
  await app.open("a4");
  await shot(context, app.card(/wants your OK/), "review-a-plan-card");
});

test("Claude Code's plan, waiting for review", async ({ app, context, cadenza }) => {
  const plan = await cadenza.owner.client.call("template", { params: { name: "plan" } });
  const posted = await app
    .agent("s1")
    .json<{ thread: string }>([
      "post",
      "--new",
      "--title",
      "Plan: Move checkout to the payments v2 API",
      "--template",
      "plan",
      "--data",
      JSON.stringify(plan.example),
    ]);
  await app.page.goto(`/a/${posted.thread}`);
  await shot(context, app.card(/wants your OK/), "claude-code-plan-review");
});

test("a post from a custom template", async ({ app, context }) => {
  const def = {
    name: "api-change",
    use_for: "A change to the public HTTP API: what changed, who must act, how to migrate.",
    guide: "Use this for any change to a public endpoint.",
    slots: [
      { name: "summary", block: "text", required: true, hint: "What changed and why, in two sentences" },
      { name: "endpoints", block: "table", required: true, hint: "Method, path, change", max: 20 },
      { name: "breaking", block: "callout", hint: "Tone warning when clients must change" },
      { name: "migration", block: "checklist", hint: "Steps a client takes, in order" },
      { name: "latency", block: "metrics", hint: "p95 before and after" },
    ],
    review: true,
    example: {
      summary: "Orders now page with a cursor instead of an offset, so long lists stay fast.",
      endpoints: { columns: ["Method", "Path", "Change"], rows: [["GET", "/api/v1/orders", "`offset` replaced by `cursor`"]] },
      breaking: { tone: "warning", text: "Clients that send `offset` get a 400 after 1 March." },
      migration: [
        { text: "Read `next_cursor` from each response", done: false },
        { text: "Send it as `cursor` on the next call", done: false },
      ],
      latency: [{ label: "p95, page 50", value: 80, before: 910, unit: "ms", good: "down" }],
    },
  };
  const agent = app.agent("s3");
  const file = join(await mkdtemp(join(scratchDir, "docs-template-")), "api-change.json");
  await writeFile(file, JSON.stringify(def));
  await agent.json(["add-template", file]);
  const posted = await agent.json<{ thread: string }>([
    "post",
    "--new",
    "--title",
    "Cursor paging for orders",
    "--template",
    "api-change",
    "--data",
    JSON.stringify(def.example),
  ]);
  await app.page.goto(`/a/${posted.thread}`);
  await expect(app.page.getByText("Clients that send").first()).toBeVisible();
  await shot(context, app.page.locator("article").first(), "custom-templates-api-change-post");
});

test("the Share dialog", async ({ app, context }) => {
  await app.open("a1");
  await app.moreMenu(/^Share/);
  await shot(context, app.dialog(), "share-an-artifact-dialog");
});

test("Who can read this", async ({ app, context }) => {
  await app.open("u1");
  await app.moreMenu(/Who can read/);
  await shot(context, app.dialog(), "control-what-agents-can-read-dialog");
});

test("the canvas editor", async ({ app, page, context }) => {
  await app.gotoLibrary();
  await app.add("New canvas");
  await page.getByRole("textbox", { name: "Title" }).fill("Checkout notes");
  await page
    .getByRole("textbox", { name: "Body" })
    .fill(
      "# Checkout notes\n\nThe promo field stays **open** on desktop.\n\n- Say *Promo code*, never Coupon\n- Keep the total above the fold",
    );
  await expect(page.getByText("Draft saved")).toBeVisible();
  await shot(context, app.artifact, "your-own-work-canvas");
  await page.getByRole("button", { name: "Discard draft" }).click();
});

test("Pair a CLI, with a computer waiting on the network", async ({ page, context, cadenza }) => {
  const login = await pendingLogin(cadenza.server.url, "vm-03");
  try {
    const machines = await settingsSection(page, "Clients");
    await shot(context, machines, "pair-a-machine-machines");
    await page.getByRole("button", { name: "Pair a CLI" }).first().click();
    const dialog = page.getByRole("dialog");
    // One address adds at most 3 rows every 10 minutes, so a rerun may show an earlier vm-03.
    await expect(dialog.getByRole("listitem").filter({ hasText: "vm-03" }).first()).toBeVisible();
    await shot(context, dialog, "pair-a-machine-dialog");
  } finally {
    login.proc.kill();
  }
});

test("a phone asking to connect", async ({ page, context, cadenza }) => {
  const asked = await fetch(`${cadenza.server.url}/api/v1/trusted-devices/requests`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ name: "Pixel 8" }),
  });
  expect(asked.ok).toBe(true);
  const req = (await asked.json()) as { request_id: string; code: string };
  await page.goto("/settings/clients");
  await page.getByRole("button", { name: /Connect a phone or browser/ }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByText(req.code)).toBeVisible();
  await shot(context, dialog, "connect-your-phone-approve");
  await dialog.getByRole("button", { name: "Deny" }).first().click();
});

test("notification settings", async ({ page, context }) => {
  await shot(context, await settingsSection(page, "Notifications"), "notifications-settings");
});

test("connecting a source by code", async ({ page, context }) => {
  await shot(context, await settingsSection(page, "Sharing"), "share-host-connect");
});

test("the Company SSO sheet", async ({ page, context }) => {
  await page.goto("/settings/server");
  const sso = page.getByRole("button", { name: /Company SSO/ }).first();
  // Company SSO is a Public-mode setting; this stack may be Local.
  test.skip(!(await sso.isVisible().catch(() => false)), "no Company SSO on this stack");
  await sso.click();
  const sheet = page.getByRole("dialog");
  await sheet.getByLabel("Name on the button").fill("Acme SSO");
  await sheet.getByLabel("Issuer URL").fill("https://id.acme.dev/realms/acme");
  await sheet.getByLabel("Client ID").fill("cadenza");
  await shot(context, sheet, "company-sign-in-sso-sheet");
  await page.keyboard.press("Escape");
});

test("the first-run page", async ({ browser }) => {
  const server = await freshServer(18496);
  const context = await browser.newContext({ colorScheme: theme, viewport: { width: 1280, height: 800 } });
  try {
    const page = await context.newPage();
    await page.goto("http://127.0.0.1:18496/");
    await expect(page.getByRole("heading", { name: "Set your password" })).toBeVisible();
    await shot(context, page.getByRole("main"), "deploy-for-yourself-setup");
  } finally {
    await context.close();
    server.kill();
  }
});
