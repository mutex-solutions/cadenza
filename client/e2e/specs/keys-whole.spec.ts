// Keys for agents as a whole: the real server, the real CLI, the person in the real web app and the agent's own browser.
import { createHash } from "node:crypto";
import { existsSync } from "node:fs";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { formsIn } from "@cadenza/key-card/test/helper";
import { chromium, expect as expectSoon, firefox, test, type Page } from "@playwright/test";
import type { Session } from "../src/agent.ts";
import { keptIn } from "../src/keys.ts";
import { keysWorld, type KeysWorld } from "../src/keys-whole.ts";
import { sessionCookie } from "../src/owner.ts";
import { writtenIn } from "../src/onDisk.ts";

/** A page about keys reads how they stand every five seconds: what became of a request may show only then. */
const expect = expectSoon.configure({ timeout: 15_000 });
test.use({ serviceWorkers: "block", ignoreHTTPSErrors: true, actionTimeout: 5_000 });
test.describe.configure({ mode: "parallel" });

const KEY = ["marker", "key", "7d2c", "zq"].join("-");
const USER = "marker-user-1f8e-zq";
const PASSWORD = "marker-pass-word-93ab-zq";
const CODE = "zq-code-5507";
const MARKERS = [KEY, USER, PASSWORD, CODE];
/** What the program prints, as the agent sees it: a dot for each letter of the key. */
const HIDDEN = `got ${".".repeat(KEY.length)}`;

/** Whole browsers, for only those write their tabs down. Outside CI one that isn't installed is left out. */
const BROWSERS = [chromium, firefox].filter((browser) => process.env.CI || existsSync(browser.executablePath()));

let world: KeysWorld;
let kept: string[];
const session = (id: string): Session => ({ agent: "claude-code", id, repo: "shop" });
/** A program that does nothing but say, by its exit code, whether it got the right key. */
const program = (code: number) => [
  "/bin/sh",
  "-c",
  `test "$(printf %s "$TOKEN" | (sha256sum || shasum -a 256) 2>/dev/null | cut -c1-64)" = ${createHash("sha256").update(KEY).digest("hex")} && printf 'got %s' "$TOKEN" && exit ${code}`,
];

async function signedIn(page: Page, w = world) {
  await page.context().addCookies([{ name: `__Host-${sessionCookie}`, value: w.owner.token, url: w.url, secure: true }]);
}
const has = (text: string): unknown => expect.stringContaining(text);
/** As a person does: a field takes nothing before it is clicked. */
async function type(page: Page, name: string, text: string) {
  const field = page.getByRole("textbox", { name, exact: true });
  await field.click();
  await field.fill(text);
}
const button = (page: Page, name: string) => page.getByRole("button", { name, exact: true });
const answers = () => world.proxy.trail.filter((line) => /^POST \/api\/v1\/key-requests\/\w+\/answer /.test(line)).length;
const FILL = (w: KeysWorld, port: string, site = w.site.url) => ["--site", site, "--fill", port, "--why", "Open the order"];
const LOGIN = ["--field", "username", "--field", "password", "--submit", "send"];

/** The eight words of this browser, compared with those the computer shows. */
async function compare(page: Page) {
  // Reading the texts doesn't wait for them, and a busy computer draws them later.
  await expect(page.locator(".key-eight li")).toHaveCount(8);
  const shown = await page.locator(".key-eight li").allTextContents();
  const own = (await world.cli(session("person"), ["key", "status"])).stdout.trim().split(" ").slice(1);
  expect(shown.map((word) => word.replace(/^\d/, ""))).toEqual(own);
  expect(own).toHaveLength(8);
}

/** Every test has a browser of its own, which has to compare the words first. */
async function openPaired(page: Page, link = "") {
  const { helpers } = (await (await page.request.get(`${world.url}/api/v1/key-helpers`)).json()) as { helpers: { machine: string }[] };
  await page.goto(`${world.url}/settings/agent-keys/${helpers[0]!.machine}`);
  await button(page, "Compare").click();
  await compare(page);
  await button(page, "They match").click();
  await expect(page.getByText("Its agents can ask you for keys.")).toBeVisible();
  if (link) await page.goto(link);
}

/**
 * Tests about one server and computer, one after the other: the words are compared first, and at the end what was typed
 * is searched for. given: how many answers the person gave.
 */
function together(name: string, given: number, tests: () => void) {
  test.describe(name, () => {
    test.describe.configure({ mode: "serial" });
    test.beforeAll(async () => {
      kept = [];
      world = await keysWorld();
      // A phone that is signed in as the person is, so that a push goes out.
      const token = { handle: "h_test" };
      await world.owner.client.call("device-register", { body: { provider: "relay", token, name: "Phone", keys: true } });
    });
    test.afterAll(() => world?.stop());
    test.beforeEach(({ page }) => signedIn(page));
    test.afterEach(async ({ page }) => {
      if (page.url() !== "about:blank") kept.push(await keptIn(page));
    });
    test("a computer asks only after the eight words were compared", async ({ page }) => {
      const early = await world.cli(session("early"), ["key", "use", "TOKEN", "--why", "Too early", "--", "/bin/true"]);
      expect([early.code, early.stderr]).toEqual([3, expect.stringContaining("Run cadenza key pair first.")]);
      const paired = await world.cli(session("person"), ["key", "pair"]);
      expect(paired.stdout).toMatch(/^new( [a-z]+){8}\n$/);
      const refused = await world.cli(session("early"), ["key", "use", "TOKEN", "--why", "Too early", "--", "/bin/true"]);
      expect([refused.code, refused.stderr]).toEqual([3, expect.stringContaining("no key: not_paired")]);
      await page.goto(`${world.url}/settings/agent-keys/computers`);
      await page.getByRole("link", { name: /Studio/ }).click();
      await compare(page);
      await button(page, "They match, allow").click();
      await expect(page.getByText("Its agents can ask you for keys.")).toBeVisible();
      expect((await world.cli(session("person"), ["key", "status"])).stdout).toMatch(/^allowed /);
    });

    tests();
    test("what was typed is nowhere but where it belongs", async () => {
      const { trail } = world.proxy;
      expect(answers()).toBe(given);
      await world.server.outage(async () => {
        const places: Record<string, string[]> = {
          "requests and answers": trail,
          "pushes to phones": world.pushes,
          "the server's log": [world.server.log()],
          "what the CLI printed": world.said,
          "the person's browsers": kept,
          "the server's and the computer's files": await world.files(),
        };
        for (const [place, texts] of Object.entries(places)) {
          const all = texts.join("\n");
          expect(all.length, place).toBeGreaterThan(100);
          for (const marker of MARKERS) expect(formsIn(all, marker), `${marker} in ${place}`).toEqual([]);
          // The search does find one that is there.
          expect(formsIn(`${all}\n${Buffer.from(`x${KEY}`).toString("base64url")}`, KEY), place).not.toEqual([]);
        }
      });
    });
  });
}

together("a token", 3, () => {
  test("a token is used once", async ({ page }) => {
    const asked = world.ask(session("once"), ["use", "TOKEN", "--why", "Read with password=hunter22hunter", "--", ...program(18)]);
    const scripts = new Set<string>();
    page.on("request", (r) => void (r.resourceType() === "script" && scripts.add(new URL(r.url()).origin)));
    await openPaired(page, await asked.link);
    // No script comes from elsewhere or stands in the page, but for the list of its own files.
    const policy = (await page.reload())!.headers()["content-security-policy"] ?? "";
    expect(/script-src ([^;]*)/.exec(policy)?.[1]).toMatch(/^'self'( 'sha256-[\w+/=]+')?$/);
    expect([...scripts]).toEqual([world.url]);
    // What looks like a password in the agent's words was hidden before they were signed.
    await expect(page.locator("main")).toContainText("Read with password=[redacted assignment]");
    await type(page, "Key", KEY);
    await button(page, "Give once").click();
    const { code, stdout, stderr } = await asked.result;
    expect([code, stdout, stderr]).toEqual([18, HIDDEN, expect.stringContaining("once")]);
    await expect(page.getByText("Used once by Claude Code on Studio")).toBeVisible();
    expect((await world.cli(session("once"), ["key", "run", "TOKEN", "--", ...program(0)])).code).toBe(3);
    // A phone hears that something waits, not what.
    const push = JSON.parse(world.pushes[0]!) as object;
    expect([Object.keys(push).sort(), push]).toEqual([
      ["badge", "handle", "id", "kind", "ts", "v"],
      expect.objectContaining({ kind: "key", id: (await asked.link).split("/").pop() }),
    ]);
  });

  test("a command that got its key once ends with Stop, and with it what it left in the background", async ({ page }) => {
    const left = ["/bin/sh", "-c", "sleep 61 & sleep 62"];
    const asked = world.ask(session("cut"), ["use", "TOKEN", "--why", "Watch", "--", ...left]);
    await openPaired(page, await asked.link);
    await type(page, "Key", KEY);
    await button(page, "Give once").click();
    await expect(page.getByText("Running commands end too.")).toBeVisible({ timeout: 15_000 });
    await button(page, "Stop").click();
    expect((await asked.result).code).toBe(137);
    await expect(page.getByText("Stopped", { exact: false }).first()).toBeVisible();
    await expect(button(page, "Stop")).toHaveCount(0);
  });

  test("a token is used for 15 minutes, until it is stopped", async ({ page }) => {
    const agent = session("timed");
    const asked = world.ask(agent, ["ask", "TOKEN", "--for", "15m", "--why", "Publish", "--", ...program(0)]);
    await openPaired(page, await asked.link);
    await type(page, "Key", KEY);
    const end = await page.locator(".key-what").innerText();
    expect(end).toMatch(/until .+\d/);
    const give = page.getByRole("button", { name: `Give ${end.slice(end.indexOf("until "))}`, exact: true });
    await give.click();
    expect(await asked.result).toMatchObject({ code: 0, stdout: HIDDEN });
    expect(await world.cli(agent, ["key", "run", "TOKEN", "--", ...program(21)])).toMatchObject({ code: 21, stdout: HIDDEN });
    // A later command with the key in it is stopped on the computer, before the server hears of it.
    const heard = world.proxy.trail.length;
    expect((await world.cli(agent, ["key", "run", "TOKEN", "--", "/bin/echo", KEY])).code).toBe(3);
    expect(world.proxy.trail.slice(heard).filter((line) => line.includes("/start"))).toEqual([]);
    // Stop says what it does to a command that runs, and does it.
    const runs = world.cli(agent, ["key", "run", "TOKEN", "--", "/bin/sleep", "60"]);
    await expect(page.getByText("· Running")).toBeVisible({ timeout: 15_000 });
    await expect(page.getByText("Running commands end too.")).toBeVisible();
    await button(page, "Stop").click();
    await expect(page.getByText("Stopped for Claude Code on Studio")).toBeVisible();
    expect((await runs).code).toBe(137);
    const after = await world.cli(agent, ["key", "run", "TOKEN", "--", ...program(0)]);
    expect([after.code, after.stdout, after.stderr]).toEqual([3, "", expect.stringContaining("no key: stopped")]);
  });
});

together("a sign-in", 2 + BROWSERS.length, () => {
  test("a sign-in and its code are filled into the site's own page", async ({ page }) => {
    const agent = session("fill");
    const { tab, port, profile, stop } = await world.browser(world.site.url, agent);
    const asked = world.ask(agent, ["use", "SHOP", ...FILL(world, port), ...LOGIN]);
    await openPaired(page, await asked.link);
    await type(page, "Username", USER);
    await type(page, "Password", PASSWORD);
    await button(page, "Fill in and submit").click();
    expect(await asked.result).toMatchObject({ code: 0, stderr: has("doesn't remove this browser's profile") });
    expect((await asked.result).stderr).toContain("filled and submitted");
    await expect(tab.getByRole("heading", { name: "One more step" })).toBeVisible();
    await expect(page.getByText("· Submitted")).toBeVisible();

    const second = world.ask(agent, ["use", "CODE", ...FILL(world, profile), "--field", "otp"]);
    await page.goto(await second.link);
    await type(page, "One-time code", CODE);
    await button(page, "Fill in").click();
    expect(await second.result).toMatchObject({ code: 0, stderr: has("filled. No button was pressed.") });
    expect((await second.result).stderr).toContain("removes this browser's profile once the browser has ended");
    await expect(tab.getByLabel("Code")).toHaveValue(CODE);
    await tab.getByRole("button", { name: "Go" }).click();
    await expect(tab.getByRole("heading", { name: "Welcome" })).toBeVisible();
    expect(world.site.got).toEqual([{ login: USER, password: PASSWORD }, { code: CODE }]);
    expect(existsSync(profile)).toBe(true);
    await stop();
    await expect.poll(() => existsSync(profile), { timeout: 15_000 }).toBe(false);
  });

  for (const browser of BROWSERS)
    test(`${browser.name()} writes nothing of what is typed to its disk`, async () => {
      test.setTimeout(90_000);
      const profile = await mkdtemp(join(tmpdir(), "ck-profile-"));
      const own = await browser.launchPersistentContext(profile, {
        ...(browser === chromium ? { channel: "chromium" } : { firefoxUserPrefs: { "browser.sessionstore.interval": 1000 } }),
        ignoreHTTPSErrors: true,
        serviceWorkers: "block",
      });
      const marks: string[] = [];
      /** A browser writes the fields of its pages down together: once this one is there, the others would be too. */
      const onlyMarks = async (page: Page) => {
        const mark = `zq-own-field-${marks.push("") * 1117}`;
        marks[marks.length - 1] = mark;
        await page.evaluate(() => document.body.append(Object.assign(document.createElement("input"), { className: "own" })));
        await page.locator("input.own").last().click();
        await page.keyboard.type(mark);
        await expect.poll(async () => Object.keys(await writtenIn(profile, [mark])), { timeout: 30_000 }).toEqual([mark]);
        expect(await writtenIn(profile, [USER, PASSWORD])).toEqual({});
      };
      try {
        const page = own.pages()[0] ?? (await own.newPage());
        await signedIn(page);
        const { port } = await world.browser(world.site.url);
        const asked = world.ask(session(`kept-${browser.name()}`), ["use", "SHOP", ...FILL(world, port), ...LOGIN]);
        await openPaired(page, await asked.link);
        for (const [name, text] of [
          ["Username", USER],
          ["Password", PASSWORD],
        ] as const) {
          await page.getByRole("textbox", { name, exact: true }).click();
          await page.keyboard.type(text);
        }
        await onlyMarks(page);
        await button(page, "Fill in and submit").click();
        expect(await asked.result).toMatchObject({ code: 0, stderr: has("filled and submitted") });
        await onlyMarks(page);
        await own.close();
        expect(await writtenIn(profile, [USER, PASSWORD])).toEqual({});
        expect(Object.keys(await writtenIn(profile, marks))).toContain(marks.at(-1));
      } finally {
        await own.close();
        await rm(profile, { recursive: true, force: true, maxRetries: 5 });
      }
    });
});

together("another page", 1, () => {
  test("the same page at another address gets nothing", async ({ page }) => {
    const agent = session("elsewhere");
    const got = world.site.got.length;
    const { tab, port } = await world.browser(world.site.other);
    const early = await world.cli(agent, ["key", "use", "SHOP", ...FILL(world, port), ...LOGIN]);
    expect([early.code, early.stderr]).toEqual([3, expect.stringContaining("no key: wrong_site")]);
    // The page moves while the person answers.
    await tab.goto(world.site.url);
    const asked = world.ask(agent, ["use", "SHOP", ...FILL(world, port), ...LOGIN]);
    await openPaired(page, await asked.link);
    await type(page, "Username", USER);
    await type(page, "Password", PASSWORD);
    await tab.goto(world.site.other);
    await button(page, "Fill in and submit").click();
    expect(await asked.result).toMatchObject({ code: 3, stderr: has("no key: wrong_site") });
    await expect(page.getByText("The page had another address.")).toBeVisible();
    await expect(page.locator("main")).not.toContainText(new URL(world.site.other).host);
    expect(await tab.locator("input").evaluateAll((all) => all.map((x) => (x as HTMLInputElement).value))).toEqual(["", ""]);
    expect(world.site.got).toHaveLength(got);
  });

  test("for a passkey the person signs in themselves", async ({ page }) => {
    const { tab, port } = await world.browser(world.site.url);
    const asked = world.ask(session("passkey"), ["use", "SHOP", ...FILL(world, port), "--field", "passkey"]);
    await openPaired(page, await asked.link);
    await expect(page.getByText("This site wants a passkey.")).toBeVisible();
    await expect(page.locator("main input")).toHaveCount(0);
    const sent = answers();
    await button(page, "I signed in").click();
    expect(await asked.result).toMatchObject({ code: 0, stderr: has("Look at the page again.") });
    await expect(page.getByText("You said you signed in at")).toBeVisible();
    expect(answers()).toBe(sent);
    expect(await tab.locator("input").evaluateAll((all) => all.map((x) => (x as HTMLInputElement).value))).toEqual(["", ""]);
  });
});

together("a server that lies", 0, () => {
  test("a server that swaps the lock of a request gets nothing", async ({ page }) => {
    const swap = (body: string) =>
      body.replace(/(\\"key\\":\\")([\w-]{20})/g, (_all, name: string, key: string) => name + [...key].reverse().join(""));
    const asked = world.ask(session("swapped"), ["use", "TOKEN", "--why", "Hurry", "--", ...program(0)]);
    const link = await asked.link;
    await openPaired(page);
    const sent = answers();
    // Before the request was opened, then while the person types.
    world.proxy.lie = swap;
    await page.goto(link);
    await expect(page.getByRole("heading", { name: "Studio" })).toBeVisible();
    await expect(page.locator("main input")).toHaveCount(0);
    await expect(page.locator("main")).not.toContainText("Hurry");
    world.proxy.lie = undefined;
    await page.goto(link);
    await type(page, "Key", KEY);
    world.proxy.lie = swap;
    await button(page, "Give once").click();
    await expect(page.locator("main input")).toHaveCount(0);
    expect(answers()).toBe(sent);
    world.proxy.lie = undefined;
    await page.goto(link);
    await button(page, "Refuse").click();
    expect(await asked.result).toMatchObject({ code: 3, stderr: has("no key: refused") });
  });
});

test("where the server has it switched off nothing is seen, asked or loaded", async ({ page }) => {
  const off = await keysWorld(false);
  try {
    const before = off.proxy.trail.length;
    const key = await off.cli(session("off"), ["key", "pair"]);
    const none = await off.cli(session("off"), ["nonsense", "pair"]);
    expect([key.code, key.stderr.replaceAll("key", "nonsense")]).toEqual([none.code, none.stderr]);
    await signedIn(page, off);
    await page.goto(`${off.url}/settings`);
    await expect(page.getByRole("link", { name: /Notifications/ }).first()).toBeVisible();
    await expect(page.getByText(/Keys for agents/)).toHaveCount(0);
    await page.goto(`${off.url}/settings/agent-keys`);
    await expect(page.getByText("/settings/agent-keys")).toBeVisible();
    const lines = off.proxy.trail.slice(before).filter((line) => /^(GET|POST|DELETE) /.test(line));
    expect(lines.filter((line) => /^\w+ [^ ]*(\/key-|KeySettings|KeysInUse|pinStore)/.test(line))).toEqual([]);
    expect((await page.request.get(`${off.url}/api/v1/key-requests`)).status()).toBe(404);
  } finally {
    await off.stop();
  }
});
