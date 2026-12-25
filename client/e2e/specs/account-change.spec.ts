// Somebody else signs in while a canvas with unsaved text is open in another tab.
import { canvasText, notSaved } from "../src/canvas.ts";
import { expect, peopleTest } from "../src/fixtures.ts";
import { sessionCookie } from "../src/owner.ts";

const plain = (data: string) =>
  data.replace(/=\r?\n/g, "").replace(/=([0-9A-F]{2})/g, (_, h: string) => String.fromCharCode(parseInt(h, 16)));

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
  let link = "";
  await expect
    .poll(
      () => {
        const mail = sink.mail.slice(from).findLast((m) => m.to.includes("binh@acme.dev"));
        return (link = (mail && /http:\/\/\S+#token=\S+/.exec(plain(mail.data))?.[0]) ?? "");
      },
      { timeout: 15_000 },
    )
    .not.toBe("");
  await editor.unroute("**/api/v1/drafts"); // the server is back
  const reloaded = editor.waitForEvent("load");
  await tab.goto(link);
  await expect(tab.getByRole("link", { name: "Skip to content" })).toBeAttached({ timeout: 15_000 });
  await reloaded;
  await expect(canvasText(editor)).toBeVisible();
  await expect(canvasText(editor)).not.toContainText("Ann's");
  const kept = await tab.evaluate(async () => {
    const me = (await (await fetch("/api/v1/me")).json()) as { email?: string };
    return { email: me.email, drafts: await (await fetch("/api/v1/drafts")).text() };
  });
  expect(kept.email).toBe("binh@acme.dev");
  const { drafts } = JSON.parse(kept.drafts) as { drafts?: unknown[] };
  expect(drafts ?? [], kept.drafts).toEqual([]);
});
