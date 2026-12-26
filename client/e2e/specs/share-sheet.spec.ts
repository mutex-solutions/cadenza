// Share in the new form: a public page from Publish to Unpublish, as its visitors see it, and how the sheet fits.
import type { Page } from "@playwright/test";
import { makeCanvas } from "../src/canvas.ts";
import { expect, peopleTest as test, type Cadenza } from "../src/fixtures.ts";
import type { App } from "../src/app.ts";
import { axeProblems } from "../src/ui/axe.ts";

/** The new form, also while the server has it but does not name it yet. */
async function named(page: Page, features = ["several-links"]) {
  await page.route("**/api/v1/version", async (route) => {
    const response = await route.fetch();
    const version = (await response.json()) as { features?: string[] };
    await route.fulfill({ response, json: { ...version, features: [...(version.features ?? []), ...features] } });
  });
}

async function share(app: App, page: Page, { owner }: Cadenza, title: string) {
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  const id = await makeCanvas(owner.client, title, `# ${title}`);
  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  await expect(app.dialog(title)).toBeVisible();
  return id;
}

const copied = (page: Page) => page.evaluate(() => navigator.clipboard.readText());
/** What somebody without an account gets at an address. */
const visit = async (page: Page, link: string) => (await page.request.get(link, { headers: { cookie: "" } })).status();

test("a page is published with an end, switched off and on, moved to a new address and unpublished", async ({ app, page, cadenza }) => {
  await named(page);
  await share(app, page, cadenza, "Offer for Lan");
  const sheet = app.dialog("Offer for Lan");
  await sheet.getByRole("radio", { name: "Publish" }).click();
  await sheet.getByRole("button", { name: "Change the end and more" }).click();
  const change = app.dialog("Change");
  await change.getByRole("radio", { name: "7 days" }).click();
  await change.getByRole("textbox", { name: "Name, only you see it" }).fill("Customer");
  await change.getByRole("button", { name: "Done" }).click();
  await expect(sheet).toContainText("Ends in 7 days");
  await sheet.getByRole("button", { name: "Publish and copy link" }).click();
  await expect(sheet).toContainText("Version 1 is public“Customer”");
  const first = await copied(page);
  expect(await visit(page, first)).toBe(200);

  await sheet.getByRole("button", { name: /^Public pages/ }).click();
  await app
    .dialog("Public pages")
    .getByRole("button", { name: /^Customer/ })
    .click();
  const one = app.dialog("Customer");
  const open = one.getByRole("switch", { name: "Anybody can open it" });
  await app.setSwitch(open, false);
  await expect(one).toContainText("Nobody can open it.");
  expect(await visit(page, first)).toBe(403);
  await app.setSwitch(open, true);
  expect(await visit(page, first)).toBe(200);

  await one.getByRole("button", { name: /^New address/ }).click();
  await app.dialog("New address for “Customer”?").getByRole("button", { name: "Make a new address" }).click();
  await expect(one.getByRole("textbox", { name: "Address" })).not.toHaveValue(first);
  const second = await one.getByRole("textbox", { name: "Address" }).inputValue();
  expect([await visit(page, first), await visit(page, second)]).toEqual([404, 200]);

  await one.getByRole("button", { name: /^Unpublish/ }).click();
  await app.dialog("Unpublish “Customer”?").getByRole("button", { name: "Unpublish" }).click();
  await expect(app.dialog("Public pages")).toBeVisible();
  await expect(page.getByRole("button", { name: /^Customer/ })).toHaveCount(0);
  expect(await visit(page, second)).not.toBe(200);
});

for (const colorScheme of ["light", "dark"] as const)
  test(`each view fits a phone, also with text at 200 %, without accessibility problems, ${colorScheme}`, async ({
    app,
    page,
    cadenza,
  }) => {
    await named(page);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    const title = `Fits ${colorScheme}`;
    await share(app, page, cadenza, title);
    const check = async () => {
      expect(await axeProblems(page)).toEqual([]);
      for (const size of ["", "32px"]) {
        await page.evaluate((s) => document.documentElement.style.setProperty("font-size", s, "important"), size);
        const wide = await app.dialog().evaluateAll((all) =>
          all.flatMap((el) => {
            const edge = el.getBoundingClientRect().right;
            return Array.from(el.querySelectorAll("*"))
              .filter((x) => !x.closest(".sr-only, svg") && x.getBoundingClientRect().right > edge + 1)
              .map((x) => x.outerHTML.slice(0, 80));
          }),
        );
        expect(wide).toEqual([]);
      }
      await page.evaluate(() => document.documentElement.style.removeProperty("font-size"));
    };
    await check();
    await app.dialog(title).getByRole("radio", { name: "Publish" }).click();
    await check();
    await page.getByRole("button", { name: "Change the end and more" }).click();
    await check();
    await app.dialog("Change").getByRole("button", { name: "Done" }).click();
    await page.getByRole("button", { name: "Publish and copy link" }).click();
    await page.getByRole("button", { name: /^Public pages/ }).click();
    await check();
    await page.getByRole("button", { name: /^Page on / }).click();
    await expect(page.getByRole("switch", { name: "Anybody can open it" })).toBeVisible();
    await check();
  });

for (const features of [["several-links"], ["several-links", "give"]])
  test(`with a long title and large text the tabs stay in reach, no row is squeezed and no button jumps, ${features.join(" and ")}`, async ({
    app,
    page,
    cadenza,
  }) => {
    await named(page, features);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.emulateMedia({ reducedMotion: "reduce" });
    await share(
      app,
      page,
      cadenza,
      "The plan for the launch in the fourth quarter, for customers in both cities, with the prices we agreed on last week and the questions still open, third draft",
    );
    const copy = page.getByRole("radio", { name: "Send a copy" });
    const publish = page.getByRole("radio", { name: "Publish" });
    const before = await publish.boundingBox();
    await publish.click();
    await expect(page.getByRole("button", { name: "Change the end and more" })).toBeVisible();
    expect.soft(await publish.boundingBox()).toEqual(before);
    const lines = await page.getByRole("button", { name: "Publish and copy link" }).evaluate((el) => {
      const text = document.createRange();
      text.selectNodeContents(el);
      return new Set(Array.from(text.getClientRects(), (r) => r.top)).size;
    });
    expect.soft(lines).toBe(1);

    await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
    await expect.soft(copy).toBeInViewport({ ratio: 1 });
    await page.getByRole("button", { name: "Change the end and more" }).click();
    const overlaps = await app
      .dialog("Change")
      .locator(".dlg-b")
      .evaluate((body) => {
        const parts = Array.from(body.children, (el) => ({
          top: el.getBoundingClientRect().top,
          end: el.getBoundingClientRect().top + el.scrollHeight,
        }));
        return parts.slice(1).filter((p, i) => p.top < parts[i]!.end - 1).length;
      });
    expect.soft(overlaps).toBe(0);
  });
