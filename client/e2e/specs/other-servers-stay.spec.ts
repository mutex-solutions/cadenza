// A new database at the home address leaves two independent sources signed out, with work waiting on each.
import { expect, test, type Page } from "@playwright/test";
import { canvasText, canvasTexts, makeCanvas, notSaved, replaceCanvas } from "../src/canvas.ts";
import { signInOwner } from "../src/owner.ts";
import { alone, type Alone } from "../src/profile.ts";
import { startServer, type OwnServer } from "../src/server.ts";

const slow = { timeout: 20_000 };
const box = (page: Page) => page.getByRole("region", { name: / asks: / }).getByRole("textbox");
const band = (page: Page, name: string) => page.getByRole("region", { name, exact: true });

async function login(page: Page) {
  const field = page.getByLabel("Password");
  const toggle = page.getByRole("button", { name: /password/i }).first();
  await expect(field.or(toggle).first()).toBeVisible(slow);
  if (!(await field.isVisible())) await toggle.click();
  await field.fill("e2e owner password, not a secret");
  await page.getByRole("button", { name: "Sign in with the password" }).click();
}
async function openHome(page: Page, home: OwnServer) {
  await page.goto(home.url);
  await login(page);
  await expect(page.getByRole("link", { name: "Skip to content" })).toBeAttached(slow);
}

async function source(home: OwnServer, name: string, fixture: Alone) {
  const { server, owner } = fixture;
  const host = new URL(server.url).host;
  const root = `${home.url}/sources/${encodeURIComponent(host)}/a/`;
  const note = await makeCanvas(owner.client, name, "Original");
  const { thread } = await fixture.ask(fixture.claude, name, "Where next?");
  const text = `Waiting for ${name}`;
  const answer = `Only answer ${name} by hand`;
  const written = async () => (await canvasTexts(owner.client)).join();
  async function finish(page: Page) {
    await page.waitForURL(`${server.url}/**`);
    const approve = page.getByRole("button", { name: "Sign in the app" });
    await expect(approve.or(page.getByRole("button", { name: /password/i })).first()).toBeVisible(slow);
    if (!(await approve.isVisible())) await login(page);
    await approve.click();
    await expect(page).toHaveURL(`${home.url}/`, slow);
  }
  async function add(page: Page) {
    await page.goto(`${home.url}/settings/web-sources`);
    await page.getByRole("button", { name: "Add server" }).click();
    await page.getByRole("textbox", { name: "Address" }).fill(server.url);
    await page.getByRole("button", { name: "Continue" }).click();
    await page.getByRole("button", { name: "Add and sign in" }).click();
    await finish(page);
    await page.goto(`${home.url}/settings/web-sources`);
    await page.getByRole("button").filter({ hasText: host }).click();
    await page.getByRole("dialog").getByRole("textbox", { name: "Name" }).fill(name);
    await page.getByRole("button", { name: "Rename" }).click();
    await expect(page.getByText(`Renamed to ${name}`)).toBeVisible();
  }
  async function leaveWork(page: Page, next: () => Promise<void>) {
    await page.goto(root + thread);
    await box(page).fill(answer);
    await page.goto(`${root}${note}/edit`);
    await expect(canvasText(page)).toContainText("Original", slow);
    await server.outage(async () => {
      await replaceCanvas(page, `${name}\n${text}`);
      await expect(notSaved(page)).toBeVisible(slow);
      await page.reload();
      await expect(canvasText(page)).toContainText(text, slow);
      await page.close();
      await next();
    });
  }
  async function signBackIn(page: Page) {
    await page.goto(home.url);
    await band(page, name).getByRole("button", { name: "Sign in" }).click();
    await finish(page);
    await expect.poll(written, slow).toContain(text);
    await page.goto(root + thread);
    await expect(box(page)).toHaveValue(answer, slow);
  }
  return { add, leaveWork, signBackIn, written, name, host, text, root, note };
}

for (const scenario of ["recorded ids", "no recorded source ids", "original home returns"]) {
  test(`both servers stay listed but wait for separate sign-ins: ${scenario}`, async ({ context }) => {
    test.setTimeout(180_000);
    const home = await startServer({}, "localhost");
    const running = [home];
    try {
      await signInOwner(home.url);
      const add = async (name: string) => {
        const fixture = await alone();
        running.push(fixture.server);
        return source(home, name, fixture);
      };
      const clinic = await add("Clinic");
      const studio = await add("Studio");
      const first = await context.newPage();
      await openHome(first, home);
      await clinic.add(first);
      await studio.add(first);
      await first.close();
      const restore = await home.keep();
      await clinic.leaveWork(await context.newPage(), async () => {
        await studio.leaveWork(await context.newPage(), async () => {
          await home.anew();
          await signInOwner(home.url);
        });
      });
      const page = await context.newPage();
      if (scenario === "no recorded source ids") {
        await page.goto(`${home.url}/api/v1/version`);
        await page.evaluate(
          (ids) => {
            for (const id of ids) localStorage.removeItem(`cadenza.server/${id}`);
          },
          [clinic.host, studio.host],
        );
      }
      await openHome(page, home);
      for (const item of [clinic, studio]) await expect(band(page, item.name)).toContainText("Signed out", slow);
      if (scenario === "original home returns") {
        await restore();
        await openHome(page, home);
      }
      await page.goto(`${home.url}/settings/web-sources`);
      for (const item of [clinic, studio]) {
        const row = page.getByRole("button").filter({ hasText: item.host });
        await expect(row).toContainText(item.name);
        await expect(row).toContainText("Signed out");
        expect(await item.written()).not.toContain(item.text);
      }
      await page.goto(`${clinic.root}${clinic.note}/edit`);
      await expect(page.getByText("Sign in to Clinic to open this.")).toBeVisible();
      await expect(page.locator("body")).not.toContainText(clinic.text);
      await clinic.signBackIn(page);
      expect(await studio.written()).not.toContain(studio.text);
      await studio.signBackIn(page);
      expect(await studio.written()).not.toContain(clinic.text);
      expect(await clinic.written()).not.toContain(studio.text);
    } finally {
      await Promise.all(running.map((s) => s.stop()));
    }
  });
}
