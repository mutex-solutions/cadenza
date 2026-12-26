/** Changes made before a device's live connection opens, or while it catches up, show without a reload. */
import type { Page } from "@playwright/test";
import { Machine } from "../agent.ts";
import { expect, test } from "./fixtures.ts";

/** Holds the page's live connection until open is called. */
async function holdStream(page: Page): Promise<{ open: () => void; asked: Promise<unknown> }> {
  let open = () => {};
  const held = new Promise<void>((go) => (open = go));
  const asked = page.waitForRequest("**/api/v1/events/stream*");
  await page.route("**/api/v1/events/stream*", async (route) => {
    await held;
    await route.continue().catch(() => undefined);
  });
  return { open, asked };
}
const libraryRead = (page: Page) => page.waitForResponse((r) => new URL(r.url()).pathname === "/api/v1/library");
const versions = (page: Page) => page.getByRole("tablist", { name: "Versions" }).getByRole("tab");

const vietnamese = "Kế hoạch thanh toán: khách hàng nhập mã giảm giá ở bước nào";

test("a version posted before the live connection opened shows on the open artifact, and typed words stay", async ({ claude, laptop }) => {
  const first = await claude.post(vietnamese, "Bản một.");
  await claude.ask("Ô mã giảm giá nằm ở đâu?", first.post, "Behind a link", "Always open");
  const { page } = laptop;
  const stream = await holdStream(page);
  await laptop.read(first.thread);
  await page.getByRole("radio", { name: "Behind a link" }).click();
  const note = page.getByRole("textbox", { name: /note/i });
  await note.fill("Như trang cũ, đừng đổi");
  await claude.post(vietnamese, "Bản hai.", "--artifact", first.thread);
  stream.open();
  await expect(versions(page)).toHaveCount(2);
  await expect(note).toHaveValue("Như trang cũ, đừng đổi");
});

test("the missed version shows also when another agent posts while the app catches up", async ({ claude, codex, laptop }) => {
  const { thread } = await claude.post("Checkout plan", "Version one.");
  const { page } = laptop;
  const stream = await holdStream(page);
  await laptop.read(thread);
  await stream.asked;
  await claude.post("Checkout plan", "Version two.", "--artifact", thread);
  // The web library skips the inbox. Hold the open artifact’s catch-up response instead.
  let go = () => {};
  const posted = new Promise<void>((done) => (go = done));
  let held = () => {};
  const catchingUp = new Promise<void>((done) => (held = done));
  await page.route(
    (url) => url.pathname === `/api/v1/threads/${thread}`,
    async (route) => {
      const response = await route.fetch();
      held();
      await posted;
      await route.fulfill({ response });
    },
    { times: 1 },
  );
  stream.open();
  await catchingUp;
  const heard = page.waitForResponse(
    async (r) => new URL(r.url()).pathname === "/api/v1/library" && (await r.text()).includes("Retry plan"),
  );
  await codex.post("Retry plan", "From the macbook.");
  await heard; // the change has arrived, and the library has followed it
  await expect(page.getByRole("tablist", { name: "Versions" })).toBeHidden();
  go();
  await expect(versions(page), "version two, posted before the connection opened").toHaveCount(2);
});

test("a computer connected before the live connection opened shows in the settings", async ({ cadenza, laptop }) => {
  const { page } = laptop;
  const stream = await holdStream(page);
  const read = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/v1/machines");
  await laptop.settings("clients");
  await read;
  await stream.asked;
  await Machine.pair(cadenza.server.url, cadenza.owner, "máy-của-Lan", cadenza.server.dir);
  await expect(page.getByText("máy-của-Lan")).toHaveCount(0);
  stream.open();
  await expect(page.getByText("máy-của-Lan").first()).toBeVisible();
});

test("a computer connected while the settings are still loading shows once the live connection is open", async ({ cadenza, laptop }) => {
  const { page } = laptop;
  const stream = await holdStream(page);
  // A slow line: the first list of computers left the server, but has not arrived when the connection opens.
  let arrive = () => {};
  const slow = new Promise<void>((go) => (arrive = go));
  let read = () => {};
  const left = new Promise<void>((go) => (read = go));
  let asked = 0;
  await page.route("**/api/v1/machines", async (route) => {
    if (++asked > 1) return route.continue();
    const response = await route.fetch();
    read();
    await slow;
    await route.fulfill({ response });
  });
  const first = libraryRead(page);
  await laptop.settings("clients");
  await Promise.all([first, left]);
  await Machine.pair(cadenza.server.url, cadenza.owner, "máy-của-Lan", cadenza.server.dir);
  // The library asks again when the screens are told: the settings have been told by then too.
  const told = libraryRead(page);
  stream.open();
  await told;
  arrive();
  await expect(page.getByText("máy-của-Lan").first()).toBeVisible();
});
