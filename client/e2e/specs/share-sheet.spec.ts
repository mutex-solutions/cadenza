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
  await app.dialog("Make a new address?").getByRole("button", { name: "Make a new address" }).click();
  await expect(one.getByRole("textbox", { name: "Address" })).not.toHaveValue(first);
  const second = await one.getByRole("textbox", { name: "Address" }).inputValue();
  expect([await visit(page, first), await visit(page, second)]).toEqual([404, 200]);

  await one.getByRole("button", { name: /^Unpublish/ }).click();
  await app.dialog("Unpublish this page?").getByRole("button", { name: "Unpublish" }).click();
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

test("at phone width the two buttons of Publish keep their place after the first page, and + opens a sheet on the screen", async ({
  app,
  page,
  cadenza,
}) => {
  await named(page, ["several-links", "give"]);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await share(app, page, cadenza, "Offer for Mai");
  const sheet = app.dialog("Offer for Mai");
  await sheet.getByRole("radio", { name: "Publish" }).click();
  const buttons = () =>
    sheet
      .locator(".share-two > .btn")
      .evaluateAll((all) => all.map((el) => el.getBoundingClientRect()).map((r) => [r.x, r.width].map(Math.round)));
  await expect(sheet.getByRole("button", { name: "Publish and send" })).toBeVisible();
  const before = await buttons();
  expect(before[0]).toEqual(before[1]);
  await sheet.getByRole("button", { name: "Publish and copy link" }).click();
  await expect(sheet).toContainText("Version 1 is public");
  expect(await buttons()).toEqual(before);

  await page.goto("/");
  await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
  await page.getByRole("button", { name: "Add a canvas or files" }).click();
  const menu = await page.getByRole("menu").boundingBox();
  expect([menu!.x, menu!.width, menu!.y + menu!.height].map(Math.round)).toEqual([0, 390, 844]);
  for (const item of await page.getByRole("menuitem").all()) {
    await item.scrollIntoViewIfNeeded();
    await expect(item).toBeInViewport({ ratio: 1 });
  }
});

test("each share request says who sent it at the left under its label, however long the @name", async ({ page, cadenza }) => {
  for (const handle of ["le.thi.huong", "nguyen.thi.minh.khai"]) {
    const { client } = await cadenza.people!.join(handle, handle);
    const id = await makeCanvas(client, "Prices", "# Prices");
    await client.call("copy-send", { params: { id }, body: { to: "@yuki" } });
  }
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 844 });
    await page.goto("/");
    const cards = page.locator(".share-req").filter({ hasText: /@(le\.thi\.huong|nguyen\.thi\.minh\.khai) on/ });
    await expect(cards).toHaveCount(2);
    const at = await cards.evaluateAll((all) =>
      all.map((card) => {
        const box = (q: string) => card.querySelector(q)!.getBoundingClientRect();
        return [box(".share-who .mono").x - box(".share-who").x, Number(box(".share-who .mono").y >= box(".share-who svg").bottom)];
      }),
    );
    expect(at, `${width} px`).toEqual([
      [0, 1],
      [0, 1],
    ]);
  }
});

test("each page in the list takes one line for its name, and with large text the switch of a copy goes under its words", async ({
  app,
  page,
  cadenza,
}) => {
  await named(page, ["several-links", "give"]);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ reducedMotion: "reduce" });
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Prices", "# Prices");
  const host = await client.call("share-host-here");
  for (const name of ["Customers in both cities, with the prices for December", "Press"])
    await client.call("copy-publish", { params: { id }, body: { host_id: host.id, name } });
  await client.call("copy-send", { params: { id }, body: { to: "late@else.example" } });
  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  await app
    .dialog("Prices")
    .getByRole("button", { name: /^Copies sent/ })
    .click();
  const box = async (q: string) => (await page.locator(q).first().boundingBox())!;
  const words = ".share-sync > span";
  const onOne = [await box(words), await box(".share-sync [role=switch]")] as const;
  expect(onOne[1].x).toBeGreaterThan(onOne[0].x + onOne[0].width - 1);
  await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
  const under = [await box(words), await box(".share-sync [role=switch]")] as const;
  expect(under[1].y).toBeGreaterThan(under[0].y + under[0].height - 1);
  await page.evaluate(() => document.documentElement.style.removeProperty("font-size"));

  await page.getByRole("button", { name: "Back", exact: true }).click();
  await app.dialog("Prices").getByRole("radio", { name: "Publish" }).click();
  await page.getByRole("button", { name: /^Public pages/ }).click();
  const rows = page.locator(".share-page");
  await expect(rows).toHaveCount(2);
  const heights = await rows.evaluateAll((all) =>
    all.map((el) => Math.round(el.querySelector(".tx > span")!.getBoundingClientRect().height)),
  );
  expect(heights[0]).toBe(heights[1]);
});
