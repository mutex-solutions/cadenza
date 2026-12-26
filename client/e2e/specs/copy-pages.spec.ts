import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test, type Page } from "@playwright/test";
import { uploadFiles, type Client } from "@cadenza/app-transport";
import { Machine, type Session } from "../src/agent.ts";
import { signInOwner, sessionCookie, type Owner } from "../src/owner.ts";
import { repoRoot } from "../src/paths.ts";
import { greyPng } from "../src/png.ts";
import { exampleData } from "../src/seed.ts";
import { signUpPerson } from "../src/seed-people.ts";
import { startServer, startShareHost, type RunningServer } from "../src/server.ts";
import { startSmtpSink, type SmtpSink } from "../src/smtp-sink.ts";

// Every built-in template, posted by an agent, read on its server-rendered
// pages: the public copy on a share host (/p/, signed out) and the copy
// sent to a person (/s/, as them). The pages draw with the app's viewer, so
// the key values show as the app shows them, never as a field dump.

interface Slot {
  name: string;
  block: string;
}
interface Definition {
  name: string;
  slots: Slot[];
  example: Record<string, unknown>;
  /** Set when posting the template also asks its question. */
  question?: unknown;
}

/** A post of these is a question to you, not work to show: alone in an artifact, there is nothing to share. */
const asksOnly = (def: Definition) => def.name === "decision" || def.question !== undefined;

const builtinDir = join(repoRoot, "internal", "template", "builtin");
const templates: Definition[] = readdirSync(builtinDir)
  .filter((f) => f.endsWith(".json"))
  .sort()
  .map((f) => JSON.parse(readFileSync(join(builtinDir, f), "utf8")) as Definition);

// A valid 1×1 PNG for the image and gallery slots.
const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==", "base64");

const session: Session = { agent: "claude-code", id: "copy-pages", repo: "cadenza" };

let sink: SmtpSink;
let server: RunningServer;
let host: RunningServer;
let owner: Owner;
let hostId: string;
let bao: { client: Client; token: string };
let machine: Machine;

test.describe.configure({ mode: "default" });

test.beforeAll(async () => {
  test.setTimeout(90_000);
  sink = await startSmtpSink();
  server = await startServer({
    CADENZA_MODE: "",
    CADENZA_SMTP_URL: sink.url,
    CADENZA_SMTP_FROM: "Cadenza <cadenza@e2e.test>",
    CADENZA_SIGNUP: "open",
    CADENZA_WEB_SOURCES: "off",
  });
  host = await startShareHost();
  owner = await signInOwner(server.url);
  await owner.client.call("server-mode-set", { body: { mode: "public" } });
  await owner.client.call("people-set", { body: { handle: "yuki", name: "You" } });
  const hostOwner = await signInOwner(host.url, host.log());
  const key = await hostOwner.client.call("host-key-add", { body: { label: "e2e share host" } });
  hostId = (await owner.client.call("share-host-add", { body: { name: "Share host", url: host.url, key: key.key } })).id;
  bao = await signUpPerson(server.url, sink, "bao", { name: "Bao Nguyen", email: "bao@acme.dev" });
  machine = await Machine.pair(server.url, owner, "copy-pages", server.dir);
});

test.afterAll(async () => {
  await server?.stop();
  await host?.stop();
  await sink?.stop();
});

/** The example data with files the CLI can attach: a PNG for images, a small web page, no videos. */
async function postData(def: Definition): Promise<Record<string, unknown>> {
  const data: Record<string, unknown> = { ...(await exampleData(def.name)) };
  const image = await machine.file(session, "shot.png", png);
  const webPage = await machine.file(session, "page.html", "<!doctype html><title>Page</title><h1>Shipped on time</h1>");
  for (const s of def.slots) {
    if (s.block === "webpage") data[s.name] = { file: webPage };
    if (s.block === "image") data[s.name] = { file: image };
    if (s.block === "gallery") data[s.name] = [{ file: image, caption: "Shot" }];
  }
  return data;
}

/** Bao accepts what waits for him, always: later ones from you then arrive accepted. */
async function acceptAll(): Promise<void> {
  const shared = await bao.client.call("shared", {});
  for (const it of shared.items.filter((i) => i.state === "request")) {
    await bao.client.call("shared-decide", { params: { id: it.id }, body: { decision: "always" } });
  }
}

/** Posts the template as a new artifact. */
async function post(def: Definition): Promise<string> {
  const title = `Copy of ${def.name}`;
  const data = await postData(def);
  const out = await machine.json<{ thread: string }>(session, [
    "post",
    "--new",
    "--title",
    title,
    "--template",
    def.name,
    "--data",
    JSON.stringify(data),
  ]);
  return out.thread;
}

/** Posts the template, publishes it to the share host and sends it to Bao, who accepts. */
async function share(def: Definition): Promise<{ publicLink: string; personLink: string }> {
  const thread = await post(def);
  const published = await owner.client.call("copy-publish", { params: { id: thread }, body: { host_id: hostId } });
  const sent = await owner.client.call("copy-send", { params: { id: thread }, body: { to: "@bao" } });
  await acceptAll();
  if (!published.link || !sent.link) throw new Error(`no links: ${JSON.stringify({ published, sent })}`);
  return { publicLink: new URL(published.link, host.url).href, personLink: new URL(sent.link, server.url).href };
}

/** What a reader must see of a slot's example value, drawn by the viewer. */
async function expectSlot(page: Page, def: Definition, slot: Slot): Promise<void> {
  const value = def.example[slot.name];
  const box = page.locator(`#cz-view .cz-slot[data-slot="${slot.name}"]`);
  if (value === undefined || value === null || slot.block === "video") return;
  await box.scrollIntoViewIfNeeded();
  await expect(box, `${def.name}.${slot.name}`).toBeVisible();
  switch (slot.block) {
    case "metrics": {
      const first = (value as { label: string; value: unknown }[])[0]!;
      await expect(box.locator(".cz-metrics")).toContainText(first.label);
      const shown =
        typeof first.value === "number" && Number.isInteger(first.value) ? first.value.toLocaleString("en-US") : String(first.value);
      await expect(box.locator(".cz-metrics")).toContainText(shown);
      break;
    }
    case "table": {
      const t = value as { columns: string[]; rows: unknown[][] };
      await expect(box.locator("table.cz-table th").first()).toHaveText(t.columns[0]!);
      await expect(box.locator("table.cz-table tbody tr").first()).toContainText(String(t.rows[0]![0]));
      break;
    }
    case "chart":
      await expect(box.locator(".cz-chart-canvas svg, .cz-chart-canvas canvas").first()).toBeVisible({ timeout: 15_000 });
      break;
    case "diagram":
      await expect(box.locator(".cz-diagram-canvas svg").first()).toBeVisible({ timeout: 20_000 });
      break;
    case "list":
      await expect(box.locator("ul.cz-list li")).toHaveCount((value as unknown[]).length);
      break;
    case "checklist":
      await expect(box.locator("ul.cz-checklist li")).toHaveCount((value as unknown[]).length);
      break;
    case "callout":
      await expect(box.locator(".cz-callout")).toBeVisible();
      break;
    case "code":
      await expect(box.locator(".cz-code")).toBeVisible();
      break;
    case "diff":
      await expect(box.locator(".cz-diff .cz-line").first()).toBeVisible();
      break;
    case "links": {
      const first = (value as { url: string }[])[0]!;
      await expect(box.locator(".cz-links a[href]").first()).toHaveAttribute("href", first.url);
      break;
    }
    case "choices": {
      const first = (value as { title: string }[])[0]!;
      await expect(box.locator(".cz-choice h4").first()).toHaveText(first.title);
      break;
    }
    case "image":
    case "gallery": {
      const img = box.locator("img").first();
      await expect(img).toBeVisible();
      await expect.poll(() => img.evaluate((el) => (el as HTMLImageElement).naturalWidth)).toBeGreaterThan(0);
      break;
    }
    case "webpage":
      await expect(box.locator("iframe").contentFrame().getByRole("heading", { name: "Shipped on time" })).toBeVisible();
      break;
    case "text": {
      // The first word as the reader sees it, without Markdown marks.
      const words = String((value as string) ?? "")
        .replace(/[*_`#>[\]]/g, "")
        .split(/\s+/)
        .find(Boolean);
      if (words) await expect(box.locator(".cz-md")).toContainText(words);
      break;
    }
  }
}

async function expectDrawn(page: Page, def: Definition): Promise<void> {
  await expect(page.locator("#cz-view")).toBeVisible();
  await expect(page.locator("#cz-fallback")).toHaveCount(0);
  await expect(page.locator("main")).not.toContainText("block:");
  await expect(page.locator("main")).not.toContainText("md:");
  for (const slot of def.slots) await expectSlot(page, def, slot);
}

for (const def of templates.filter(asksOnly)) {
  test(`${def.name} alone is a question, so it has no copy to share`, async () => {
    const id = await post(def);
    const nothing = /nothing to share yet/;
    await expect(owner.client.call("copy-publish", { params: { id }, body: { host_id: hostId } })).rejects.toThrow(nothing);
    await expect(owner.client.call("copy-send", { params: { id }, body: { to: "@bao" } })).rejects.toThrow(nothing);
  });
}

for (const def of templates.filter((d) => !asksOnly(d))) {
  test(`${def.name} reads on its public and shared pages`, async ({ browser }) => {
    test.setTimeout(60_000);
    const { publicLink, personLink } = await share(def);
    const errors: string[] = [];

    const anon = await browser.newContext();
    const reader = await anon.newPage();
    reader.on("console", (m) => m.type() === "error" && errors.push(m.text()));
    await reader.goto(publicLink);
    await expect(reader.getByRole("heading", { level: 1 })).toHaveText(`Copy of ${def.name}`);
    await expectDrawn(reader, def);
    await anon.close();

    const signedIn = await browser.newContext();
    await signedIn.addCookies([{ name: sessionCookie, value: bao.token, url: server.url }]);
    const recipient = await signedIn.newPage();
    recipient.on("console", (m) => m.type() === "error" && errors.push(m.text()));
    await recipient.goto(personLink);
    await expect(recipient.getByRole("heading", { level: 1 })).toHaveText(`Copy of ${def.name}`);
    await expectDrawn(recipient, def);
    await signedIn.close();

    expect(errors.filter((e) => /Content Security Policy|Refused/.test(e))).toEqual([]);
  });
}

test("the bar of a public page with pages has the colour of the page, light and dark", async ({ browser }) => {
  const data = JSON.stringify({
    $pages: [
      { id: "first", title: "First page", blocks: [{ name: "intro", block: "text", value: "One." }] },
      { id: "second", title: "Second page", blocks: [{ name: "steps", block: "text", value: "Two." }] },
    ],
  });
  const out = await machine.json<{ thread: string }>(session, ["post", "--new", "--title", "Two pages", "--data", data]);
  const published = await owner.client.call("copy-publish", { params: { id: out.thread }, body: { host_id: hostId } });
  for (const colorScheme of ["light", "dark"] as const) {
    const ctx = await browser.newContext({ colorScheme });
    const page = await ctx.newPage();
    await page.goto(new URL(published.link!, host.url).href);
    const bar = page.locator(".cz-pagebar");
    await expect(bar).toBeVisible();
    const behind = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
    await expect(bar, colorScheme).toHaveCSS("background-color", behind);
    await ctx.close();
  }
});

test("a picture in the text of a public page is drawn in its own size, and one below the text keeps the page still", async ({
  browser,
}) => {
  const { client } = owner;
  const item = (name: string, w: number, h: number, width: number, height: number) => {
    return { data: new Blob([new Uint8Array(greyPng(w, h))]), name, type: "image/png", width, height };
  };
  const files = await uploadFiles(client, [item("wrong.png", 60, 40, 700, 500), item("right.png", 400, 1400, 400, 1400)]);
  const body = "![Wrong](wrong.png)\n\nAfter";
  const draft = await client.call("draft-save", { body: { title: "Public sizes", body, files } });
  const { artifact_id } = await client.call("draft-publish", { params: { id: draft.id } });
  const published = await client.call("copy-publish", { params: { id: artifact_id }, body: { host_id: hostId } });
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  let come = () => {};
  const held = new Promise<void>((done) => (come = done));
  await page.route("**/files/**", async (route) => {
    await held;
    await route.fallback();
  });
  await page.goto(new URL(published.link!, host.url).href, { waitUntil: "domcontentloaded" });
  const right = page.locator("#cz-view").getByRole("button", { name: "Open picture: right.png" });
  await right.scrollIntoViewIfNeeded();
  const height = () => right.evaluate((i) => Math.round(i.getBoundingClientRect().height));
  await expect.poll(height).toBeGreaterThan(1300);
  const before = await height();
  come();
  const wrong = page.getByRole("button", { name: "Open picture: Wrong" });
  await expect.poll(() => wrong.evaluate((i: HTMLImageElement) => [i.naturalWidth, i.clientWidth])).toEqual([60, 60]);
  await expect.poll(() => right.evaluate((i: HTMLImageElement) => [i.naturalWidth, i.getAttribute("width")])).toEqual([400, null]);
  expect(await height()).toBe(before);
  // The box a pin is placed in ends where the picture does.
  expect(await right.evaluate((i) => i.closest(".cz-pick-area")!.clientWidth)).toBe(400);
  await ctx.close();
});

test("a web page with buttons says on its copies that they work only in Cadenza", async ({ browser }) => {
  test.setTimeout(60_000);
  const copies = async (title: string, html: string) => {
    const file = await machine.file(session, "page.html", `<!doctype html><h1>${title}</h1>${html}`);
    const { thread } = await machine.json<{ thread: string }>(session, ["post", "--new", "--title", title, file]);
    const published = await owner.client.call("copy-publish", { params: { id: thread }, body: { host_id: hostId } });
    const sent = await owner.client.call("copy-send", { params: { id: thread }, body: { to: "@bao" } });
    await acceptAll();
    return [new URL(published.link!, host.url).href, new URL(sent.link!, server.url).href];
  };
  const button = `<button onclick="this.textContent='Ran'">Press</button><script>document.body.append("Ran")</script>`;
  const [scripted, plain] = [await copies("With a button", button), await copies("Only text", "<p>Read me</p>")];

  const ctx = await browser.newContext();
  await ctx.addCookies([{ name: sessionCookie, value: bao.token, url: server.url }]);
  const page = await ctx.newPage();
  const note = page.getByText("Parts of this page work only in Cadenza.");
  const frame = page.frameLocator("#cz-view iframe");
  for (const link of scripted) {
    await page.goto(link);
    await expect(note).toBeVisible();
    await frame.getByRole("button", { name: "Press" }).click();
    await expect(frame.locator("body")).not.toContainText("Ran");
  }
  for (const link of plain) {
    await page.goto(link);
    await expect(frame.getByText("Read me")).toBeVisible();
    await expect(note).toHaveCount(0);
  }
  await ctx.close();
});

test("an open shared page drops the copy when it is taken back", async ({ browser }) => {
  const def = templates.find((d) => d.name === "progress")!;
  const out = await machine.json<{ thread: string }>(session, [
    "post",
    "--new",
    "--title",
    "Taken back soon",
    "--template",
    def.name,
    "--data",
    JSON.stringify(await postData(def)),
  ]);
  const sent = await owner.client.call("copy-send", { params: { id: out.thread }, body: { to: "@bao" } });
  await acceptAll();
  const ctx = await browser.newContext();
  await ctx.addCookies([{ name: sessionCookie, value: bao.token, url: server.url }]);
  const page = await ctx.newPage();
  const streaming = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/v1/events/stream");
  await page.goto(new URL(sent.link!, server.url).href);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Taken back soon");
  await expect(page.locator("#cz-view .cz-slot").first()).toBeVisible();
  // The page follows the reader's changes once its stream answers.
  expect((await streaming).ok()).toBe(true);
  await owner.client.call("copy-remove", { params: { id: sent.id } });
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("This was taken back", { timeout: 10_000 });
  await expect(page.locator("#cz-view")).toHaveCount(0);
  await ctx.close();
});

test("a link sent to you opens after signing in from it", async ({ browser }) => {
  const def = templates.find((d) => d.name === "progress")!;
  const data = JSON.stringify(await postData(def));
  const post = ["post", "--new", "--title", "Read me signed out", "--template", def.name, "--data", data];
  const out = await machine.json<{ thread: string }>(session, post);
  const sent = await owner.client.call("copy-send", { params: { id: out.thread }, body: { to: "@bao" } });
  await acceptAll();
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(new URL(sent.link!, server.url).href);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Sign in to see this");
  await page.getByRole("link", { name: "Sign in", exact: true }).click();
  await page.getByRole("textbox", { name: "Email" }).fill("bao@acme.dev");
  const before = sink.mail.length;
  await page.getByRole("button", { name: "Email me a sign-in code" }).click();
  await page.getByRole("textbox", { name: "Code" }).fill(await sink.codeFor("bao@acme.dev", before));
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Read me signed out", { timeout: 10_000 });
  await expect(page.locator("#cz-view .cz-slot").first()).toBeVisible();
  await ctx.close();
});

test("without scripts a wide table and long words stay inside a phone's screen", async ({ browser }) => {
  const word = "A".repeat(145);
  const columns = Array.from({ length: 12 }, (_, i) => `Measurement${i}`);
  const row = (cells: string[]) => `| ${cells.join(" | ")} |`;
  const table = [row(columns), row(columns.map(() => "---")), row(columns.map(() => "1240"))].join("\n");
  const def = templates.find((d) => d.slots.some((s) => s.block === "checklist") && d.slots.some((s) => s.block === "text"))!;
  const data = await postData(def);
  data[def.slots.find((s) => s.block === "text")!.name] = table;
  data[def.slots.find((s) => s.block === "checklist")!.name] = [{ text: word, done: true }];
  const args = ["post", "--new", "--title", "No scripts", "--template", def.name, "--data", JSON.stringify(data)];
  const { thread } = await machine.json<{ thread: string }>(session, args);
  const { link } = await owner.client.call("copy-publish", { params: { id: thread }, body: { host_id: hostId } });
  const ctx = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 390, height: 900 } });
  const page = await ctx.newPage();
  await page.goto(new URL(link!, host.url).href);
  await expect(page.locator(".checklist")).toContainText(word);
  const wide = page.locator(".md table");
  await expect(wide).toBeVisible();
  expect(await wide.evaluate((el) => el.scrollWidth)).toBeGreaterThan(390);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
  await ctx.close();
});

test("with scripts a table in the summary fills its box, with no empty strip", async ({ browser }) => {
  const note = await machine.file(session, "note.txt", "hello");
  const table = "| Name | Count |\n|---|---|\n| Mai | 12 |";
  const { thread } = await machine.json<{ thread: string }>(session, ["post", "--new", "--title", "Boxed", "--summary", table, note]);
  const { link } = await owner.client.call("copy-publish", { params: { id: thread }, body: { host_id: hostId } });
  const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
  await page.goto(new URL(link!, host.url).href);
  await expect(page.locator(".summary .cz-md-scroll table")).toBeVisible();
  const strip = await page.locator(".summary .table").evaluate((box) => {
    const inner = box.querySelector("table")!.getBoundingClientRect();
    return Math.round(inner.top - box.getBoundingClientRect().top - box.clientTop);
  });
  expect(strip).toBe(0);
  await page.close();
});
