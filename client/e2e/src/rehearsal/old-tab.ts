import { chromium, type BrowserContext, type Page } from "@playwright/test";
import { createInterface } from "node:readline";

// The web app of an earlier release in open tabs while its server is replaced by a newer one. tools/rehearsal starts
// this script and talks to it in lines: it opens the tabs and says so, waits for "go", then uses each tab without
// loading it again and prints one line of JSON per step.
//
//   old-tab.ts <server url> <artifact with a question> <canvas> <text for the canvas>

const [server, artifact, canvas, text] = process.argv.slice(2);
const token = process.env.CADENZA_REHEARSAL_TOKEN;
if (!server || !artifact || !canvas || !text || !token) throw new Error("run it through scripts/upgrade-rehearsal.sh");

const patience = 45_000;

const say = (line: { step: string; ok?: boolean; detail?: string }) => process.stdout.write(`${JSON.stringify(line)}\n`);

/** Runs one step and says how it went, with the first line of what went wrong. */
async function step(name: string, page: Page, run: () => Promise<string | void>): Promise<void> {
  try {
    say({ step: name, ok: true, detail: (await run()) ?? "" });
  } catch (e) {
    const shows = (
      await page
        .locator("body")
        .innerText()
        .catch(() => "")
    ).slice(0, 300);
    say({ step: name, ok: false, detail: `${(e as Error).message.split("\n")[0]}; the page shows: ${shows.replace(/\s+/g, " ")}` });
  }
}

/** Opens one tab and counts how often it loads again from then on. */
async function open(context: BrowserContext, path: string): Promise<{ page: Page; loads: () => number }> {
  const page = await context.newPage();
  page.setDefaultTimeout(patience);
  await page.goto(server + path);
  await page.getByRole("heading", { level: 1 }).first().waitFor();
  let n = 0;
  page.on("load", () => n++);
  return { page, loads: () => n };
}

const browser = await chromium.launch();
const context = await browser.newContext({ viewport: { width: 1280, height: 800 } });
await context.addCookies([{ name: "cadenza_session", value: token, url: server }]);
const question = await open(context, `/t/${encodeURIComponent(artifact)}`);
const editor = await open(context, `/t/${encodeURIComponent(canvas)}`);
const library = await open(context, "/");

// Up to v0.3.6 a canvas is a form with Publish; from v0.3.7 on it is one text that saves itself, its title in the first line.
const form = editor.page.getByRole("textbox", { name: "Body" });
// That text is called "Canvas text" up to v0.3.14 and "Note text" from v0.3.15 on.
const note = editor.page.getByRole("textbox", { name: /^(Canvas|Note) text$/ });
await editor.page.getByRole("button", { name: "Edit", exact: true }).click();
await form.or(note).first().waitFor();
const savesItself = await note.isVisible();

/** Adds words at the end of a canvas that saves itself, and waits until the server has them. */
async function typeOn(words: string): Promise<void> {
  await note.click();
  await editor.page.keyboard.press("ControlOrMeta+End");
  await editor.page.keyboard.insertText(words);
  await editor.page
    .getByRole("status")
    .filter({ hasText: /^Saving/ })
    .waitFor({ timeout: 5_000 })
    .catch(() => {}); // it may have been quicker
  await editor.page
    .getByRole("status")
    .filter({ hasText: /^Saved$/ })
    .waitFor();
}

if (savesItself) await typeOn(`\n\n${text}`);
else {
  await form.fill(text);
  await editor.page.getByText(/^Draft saved/).waitFor();
}
await question.page.getByRole("radio", { name: "Phải" }).click();
say({ step: "open" });

for await (const line of createInterface({ input: process.stdin })) if (line === "go") break;

await step("sends the answer picked before the upgrade", question.page, async () => {
  await question.page.getByRole("button", { name: "Send" }).click();
  await question.page.getByRole("button", { name: "Send" }).waitFor({ state: "detached" });
  return `(loaded again ${question.loads()} times)`;
});
await step("saves and publishes canvas text typed on both sides of it", editor.page, async () => {
  if (savesItself) {
    await typeOn(" Và sau đó.");
    await editor.page.getByRole("button", { name: /Back/ }).click();
    await note.waitFor({ state: "detached" });
  } else {
    await form.fill(`${text} Và sau đó.`);
    await editor.page.getByRole("button", { name: "Publish", exact: true }).click();
    await form.waitFor({ state: "detached" });
  }
  await editor.page.getByRole("main").getByText("Và sau đó.").waitFor();
  return `(loaded again ${editor.loads()} times)`;
});
await step("opens a part of the app it had not loaded yet", library.page, async () => {
  await library.page.getByRole("button", { name: "More", exact: true }).first().click();
  await library.page.getByRole("menuitem", { name: /^Settings/ }).click();
  await library.page
    .getByRole("heading", { name: /Settings|Appearance|General/ })
    .first()
    .waitFor();
  return `(loaded again ${library.loads()} times)`;
});
await step("opens an artifact from the library", library.page, async () => {
  await library.page.goBack();
  await library.page
    .getByRole("link", { name: /Tab cũ hỏi/ })
    .first()
    .click();
  await library.page.getByRole("heading", { level: 1, name: /Tab cũ hỏi/ }).waitFor();
});
say({ step: "end" });
await browser.close();
process.exit(0);
