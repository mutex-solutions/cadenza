// Somebody else signs in while a canvas with unsaved text is open in another tab.
import { canvasText, notSaved } from "../src/canvas.ts";
import { expect, peopleTest } from "../src/fixtures.ts";
import { sessionCookie } from "../src/owner.ts";

// Requests must reach page.route, not the service worker.
peopleTest.use({ serviceWorkers: "block" });

peopleTest("words that weren't saved never reach the account of who signs in next", async ({ cadenza, context }) => {
  const { sink, join } = cadenza.people!;
  const ann = await join("ann", "Ann");
  await context.addCookies([{ name: sessionCookie, value: ann.token, url: cadenza.server.url }]);
  const editor = await context.newPage();
  editor.on("dialog", (d) => void d.accept());
  // One window: a tab behind another one is hidden, which saves its text first. Here that save finds no server.
  await editor.addInitScript(() => {
    let now = "visible";
    Object.defineProperty(document, "visibilityState", { get: () => now });
    Object.assign(window, { hide: () => ((now = "hidden"), document.dispatchEvent(new Event("visibilitychange"))) });
  });
  await editor.goto("/new");
  await editor.route("**/api/v1/drafts", (r) => (r.request().method() === "POST" ? r.abort() : r.continue()));
  await canvasText(editor).click();
  await editor.keyboard.insertText("Ann's private words");
  await expect(notSaved(editor)).toBeVisible();
  await editor.evaluate(() => (window as unknown as { hide(): void }).hide());

  const from = sink.mail.length;
  const tab = await context.newPage();
  await tab.goto("/");
  await tab.evaluate(async () => {
    const body = JSON.stringify({ email: "binh@acme.dev" });
    await fetch("/api/v1/auth/email", { method: "POST", headers: { "content-type": "application/json" }, body });
  });
  const link = await sink.linkFor("binh@acme.dev", "#token=", from);
  const reloaded = editor.waitForEvent("load");
  await tab.goto(link);
  // A new account is asked for its @name first. The library after it is what sends words a closed tab left.
  await expect(tab.getByRole("heading", { level: 1, name: "Your @name" })).toBeVisible({ timeout: 15_000 });
  expect(await tab.evaluate(() => JSON.stringify(Object.entries(localStorage)))).not.toContain("Ann's private words");
  // The server is back only now: before, the editor could still save the words for Ann, and none would be left to leak.
  await editor.unroute("**/api/v1/drafts");
  await tab.getByRole("button", { name: "Not now", exact: true }).click();
  await expect(tab.getByRole("link", { name: "Skip to content" })).toBeAttached({ timeout: 15_000 });
  await reloaded;
  await expect(canvasText(editor)).toBeVisible();
  await expect(canvasText(editor)).not.toContainText("Ann's");
  // A canvas that saves itself is a version at once: words sent for Binh would be in the library, not in the drafts.
  const kept = await tab.evaluate(async () => {
    const get = async (path: string) => (await fetch(`/api/v1/${path}`)).json() as Promise<Record<string, unknown>>;
    return { email: (await get("me")).email, drafts: (await get("drafts")).drafts, items: (await get("library")).items };
  });
  expect(kept).toEqual({ email: "binh@acme.dev", drafts: [], items: [] });
});
