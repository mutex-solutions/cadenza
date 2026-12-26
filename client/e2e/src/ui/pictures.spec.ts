// Pictures opened over an artifact in the app and over a public page, with the real server, sizes and stylesheets.
import { join } from "node:path";
import { createClient } from "@cadenza/app-transport";
import { expect, type Locator, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { axeProblems } from "./axe.ts";
import { layoutProblems } from "./layout.ts";
import { test, type World } from "./world.ts";

const viewer = (page: Page) => page.getByRole("dialog", { name: /^Picture/ });

/** The picture is there, whole, in the middle of the window, and every action is on the screen. */
async function expectFits(page: Page) {
  const over = viewer(page);
  const picture = over.locator(".cz-over-plate img");
  await expect(picture).toBeInViewport({ ratio: 0.99 });
  // A public page rounds its own pictures; an opened one shows its corners.
  await expect(picture).toHaveCSS("border-radius", "0px");
  const room = (await over.locator(".cz-over-stage").boundingBox())!;
  const all = (await over.boundingBox())!;
  const at = (await picture.boundingBox())!;
  expect(at.height).toBeLessThanOrEqual(room.height + 1);
  expect(at.x + at.width / 2).toBeCloseTo(all.x + all.width / 2, 0);
  // Center it in the window unless that would put it under the buttons.
  expect(at.y).toBeCloseTo(Math.max(room.y, all.y + (all.height - at.height) / 2), 0);
  // The zoom buttons stand above the picture, not on it.
  const zoom = await over.locator(".cz-over-zoom").boundingBox();
  if (zoom) expect(zoom.y + zoom.height).toBeLessThanOrEqual(room.y);
  await expect(over).toHaveCSS("outline-style", "none");
  const close = over.getByRole("button", { name: "Close" });
  const x = (await close.boundingBox())!;
  const download = (await over.getByRole("button", { name: "Download picture" }).boundingBox())!;
  expect(download.y).toBeCloseTo(x.y, 0);
  expect(download.x - all.x).toBeLessThan(24);
  expect(all.x + all.width - x.x - x.width).toBeLessThan(24);
  expect(await close.evaluate((b) => getComputedStyle(b).backgroundColor)).not.toBe("rgba(0, 0, 0, 0)");
  expect(room.y + room.height).toBeGreaterThan(all.y + all.height - 24);
  for (const name of ["Close", "Download picture"]) await expect(over.getByRole("button", { name })).toBeInViewport({ ratio: 1 });
  for (const sign of await over.locator(".cz-over-head button:visible").all()) {
    const { width, height } = (await sign.boundingBox())!;
    expect(Math.min(width, height)).toBeGreaterThanOrEqual(44);
  }
}

async function look(page: Page, name: string) {
  const { outputDir } = test.info().project;
  await page.screenshot({ path: join(outputDir, `${name}.png`), animations: "disabled" });
  expect.soft(await page.evaluate(layoutProblems), name).toEqual([]);
  expect.soft(await axeProblems(page, ".cz-over"), name).toEqual([]);
}

const size = (page: Page, locator: Locator) => expect.poll(async () => Math.round((await locator.boundingBox())!.width));

/** Whether the middle of one lies under the other. */
async function covers(over: Locator, under: Locator): Promise<boolean> {
  const [a, b] = [(await over.boundingBox())!, (await under.boundingBox())!];
  const [x, y] = [b.x + b.width / 2, b.y + b.height / 2];
  return x > a.x && x < a.x + a.width && y > a.y && y < a.y + a.height;
}

/** The public page of the artifact with two photos; the first test that needs it publishes it. */
async function publicPage({ url, token, ids }: World): Promise<string> {
  const client = createClient({ baseUrl: url, token: () => token });
  const params = { id: ids.u5! };
  const link = async () => (await client.call("artifact-copies", { params })).copies[0]?.link;
  if (!(await link())) {
    const { hosts } = await client.call("share-hosts");
    await client.call("copy-publish", { params, body: { host_id: hosts[0]!.id } });
    await expect.poll(link).toBeTruthy();
  }
  return (await link())!;
}

for (const width of [1280, 390])
  for (const colorScheme of ["light", "dark"] as const)
    test.describe(`${width} ${colorScheme}`, () => {
      const phone = width === 390;
      test.use({ viewport: { width, height: phone ? 844 : 800 }, colorScheme, hasTouch: phone, isMobile: phone });

      test("the app opens a picture, goes on, enlarges it, comments on it and comes back", async ({ page, world }) => {
        const { url, token, ids } = world;
        await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
        const open = (name: RegExp) => page.getByRole("button", { name }).first().click();
        await page.goto(`${url}/a/${ids.u5}`);
        await open(/^Open picture/);
        await expect(viewer(page)).toHaveAccessibleName(/^Picture 1 of 2/);
        await expectFits(page);
        await page.keyboard.press("ArrowRight");
        await expect(viewer(page)).toHaveAccessibleName(/^Picture 2 of 2/);
        await expectFits(page);
        await look(page, `${width}-${colorScheme}-picture-2`);
        const picture = viewer(page).locator(".cz-over-plate img");
        const before = Math.round((await picture.boundingBox())!.width);
        await page.keyboard.press("+");
        await size(page, picture).toBeGreaterThan(before);
        await page.keyboard.press("0");
        await size(page, picture).toBe(before);
        await page.keyboard.press("Escape");
        await expect(viewer(page)).toHaveCount(0);

        await page.goto(`${url}/a/${ids.a1}`);
        await open(/^Open picture/);
        await expectFits(page);
        await look(page, `${width}-${colorScheme}-picture`);
        if (!phone) {
          await viewer(page).getByRole("button", { name: "Download picture" }).hover();
          await expect(viewer(page).getByText("Download picture").first()).toBeVisible();
          await look(page, `${width}-${colorScheme}-picture-hint`);
        }
        await expect(viewer(page).getByRole("button", { name: "Copy picture" })).toBeInViewport({ ratio: 1 });
        const more = viewer(page).getByRole("button", { name: "More" });
        await more.click();
        await expect(viewer(page).locator(".cz-over-details")).toBeInViewport();
        await page.keyboard.press("Escape");
        await expect(more).toBeFocused();
        const still = await viewer(page).locator(".cz-over-plate").boundingBox();
        await viewer(page).getByRole("button", { name: "Comment", exact: true }).click();
        // The line that asks for the spot moves nothing.
        expect(await viewer(page).locator(".cz-over-plate").boundingBox()).toEqual(still);
        await look(page, `${width}-${colorScheme}-picture-spot`);
        await viewer(page).getByRole("button", { name: "Whole picture" }).click();
        const words = page.getByRole("dialog", { name: "Comment", exact: true });
        await words.getByRole("textbox").waitFor();
        await page.screenshot({ path: join(test.info().project.outputDir, `${width}-${colorScheme}-picture-words.png`) });
        await page.keyboard.press("Escape");
        await expect(words).toHaveCount(0);

        await page.goBack();
        await expect(viewer(page)).toHaveCount(0);
        await expect(page).toHaveURL(`${url}/a/${ids.a1}`);
      });

      test("pressed twice the picture grows, once it stays, also under the words of a comment on a spot", async ({ page, world }) => {
        const { url, token, ids } = world;
        await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
        await page.goto(`${url}/a/${ids.a1}`);
        const onPage = page.getByRole("button", { name: /^Open picture/ }).first();
        // A double click on the page opens it; its second press closes nothing.
        await (phone ? onPage.tap() : onPage.dblclick());
        await expect(viewer(page).getByRole("button", { name: "Download picture" })).toBeEnabled();
        const picture = viewer(page).locator(".cz-over-plate img");
        const middle = async () => {
          const { x, y, width: w, height } = (await picture.boundingBox())!;
          return [x + w / 2, y + height / 2] as const;
        };
        const press = (x: number, y: number) => (phone ? page.touchscreen.tap(x, y) : page.mouse.click(x, y));
        const before = Math.round((await picture.boundingBox())!.width);
        const [x, y] = await middle();
        // Too far from the next two to be one of a pair with them.
        await press(x + 60, y);
        await expect(viewer(page)).toBeVisible();
        if (phone) {
          await press(x, y);
          await press(x, y);
        } else await page.mouse.dblclick(x, y);
        await size(page, picture).toBeGreaterThan(before);
        await page.keyboard.press("0");
        await size(page, picture).toBe(before);

        await viewer(page).getByRole("button", { name: "Comment", exact: true }).click();
        await press(x, y);
        const words = page.getByRole("dialog", { name: "Comment", exact: true });
        await words.getByRole("textbox").fill("For this picture only");
        await expect(viewer(page)).toBeVisible();
        await expect(viewer(page).locator(".cz-pin.cz-new")).toBeVisible();
        await look(page, `${width}-${colorScheme}-picture-pin`);
        expect(await covers(words, viewer(page).locator(".cz-pin.cz-new"))).toBe(false);
        await page.keyboard.press("Escape");
        await expect(words).toHaveCount(0);
        // A spot low on the picture has its words above it. A corner keeps its pin whole.
        const all = (await picture.boundingBox())!;
        await viewer(page).getByRole("button", { name: "Comment", exact: true }).click();
        await press(all.x + all.width - 1, all.y + all.height - 1);
        await words.getByRole("textbox").waitFor();
        const pin = viewer(page).locator(".cz-pin.cz-new");
        await expect(pin).toBeInViewport({ ratio: 1 });
        expect(await covers(words, pin)).toBe(false);
        // The message that it was sent leaves the button for the next one free.
        await words.getByRole("textbox").fill("In the corner");
        await words.getByRole("button", { name: "Send" }).click();
        await expect(page.getByText("Comment added")).toBeVisible();
        await viewer(page).getByRole("button", { name: "Comment", exact: true }).click({ timeout: 2_000 });
        await viewer(page).getByRole("button", { name: "Cancel" }).click();
        // Taken back: the other tests have the same picture.
        await page.getByRole("button", { name: "Undo" }).click();
        await expect(viewer(page).locator(".cz-pin")).toHaveCount(0);
        await viewer(page).getByRole("button", { name: "Comment", exact: true }).click();
        await press(x, y);
        await words.getByRole("textbox").waitFor();
        // Back leaves the words, then the picture.
        await page.goBack();
        await expect(words).toHaveCount(0);
        await expect(viewer(page)).toBeVisible();
        await page.reload();
        await expect(viewer(page)).toHaveCount(0);
        await expect.poll(() => page.evaluate(() => JSON.stringify(history.state))).not.toContain("czOver");

        await page
          .getByRole("button", { name: /^Open picture/ })
          .nth(1)
          .click();
        await viewer(page).getByRole("button", { name: "Comment", exact: true }).click();
        await viewer(page).getByRole("button", { name: "Whole picture" }).click();
        await expect(words.getByRole("textbox")).toHaveValue("");
      });

      test("Fit uses the same ink as the other controls and pins look like those on the page", async ({ page, world }) => {
        const { url, token, ids } = world;
        await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
        await page.goto(`${url}/a/${ids.a1}`);
        await page
          .getByRole("button", { name: /^Open picture/ })
          .first()
          .click();
        const ink = (selector: string) =>
          viewer(page)
            .locator(selector)
            .evaluate((el) => getComputedStyle(el).color);
        expect(await ink(".cz-over-fit")).toBe(await ink(".cz-over-x"));
        await expect(viewer(page).locator(".cz-over-fit svg")).toHaveCount(1);
        // A pin looks as it does on the page.
        const pin = await viewer(page).evaluate((over) => {
          const [there, here] = [over.querySelector(".cz-over-stage")!, document.querySelector(".cz-root:not(.cz-over)")!].map((on) => {
            const b = document.createElement("button");
            b.className = "cz-marker";
            b.textContent = "1";
            on.append(b);
            const { color, backgroundColor, fontSize, fontWeight } = getComputedStyle(b);
            b.remove();
            return { color, backgroundColor, fontSize, fontWeight };
          });
          return { there, here };
        });
        expect(pin.there).toEqual(pin.here);
      });

      if (!phone)
        test("with very large text the signs that don't fit are words in the menu", async ({ page, world }) => {
          const { url, token, ids } = world;
          await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
          await page.setViewportSize({ width: 320, height: 700 });
          await page.goto(`${url}/a/${ids.a1}`);
          await page.addStyleTag({ content: "html{font-size:225%!important}.cz-over{font-size:36px!important}" });
          await page
            .getByRole("button", { name: /^Open picture/ })
            .first()
            .click();
          await expect(viewer(page).getByRole("button", { name: "Download picture" })).toHaveCount(0);
          await viewer(page).getByRole("button", { name: "More" }).click();
          for (const name of ["Download picture", "Copy picture"])
            await expect(viewer(page).getByRole("menuitem", { name })).toBeInViewport({ ratio: 1 });
          const menu = (await viewer(page).getByRole("menu").boundingBox())!;
          expect(menu.x).toBeGreaterThanOrEqual(0);
          expect(menu.x + menu.width).toBeLessThanOrEqual(320);
          await page.screenshot({ path: join(test.info().project.outputDir, `320-${colorScheme}-picture-large-text.png`) });
          expect(await axeProblems(page, ".cz-over")).toEqual([]);
        });

      test("a public page opens its photos, with no comment, and saves one", async ({ page, world }) => {
        const link = await publicPage(world);
        const refused: string[] = [];
        page.on("console", (m) => m.type() === "error" && refused.push(m.text()));
        await page.goto(link);
        await page
          .getByRole("button", { name: /^Open picture/ })
          .first()
          .click();
        await expectFits(page);
        await expect(viewer(page).getByRole("button", { name: "Comment" })).toHaveCount(0);
        await look(page, `${width}-${colorScheme}-public-picture`);
        const saved = page.waitForEvent("download");
        await viewer(page).getByRole("button", { name: "Download" }).click();
        expect((await saved).suggestedFilename()).toMatch(/\.(png|jpg)$/);
        await page.goBack();
        await expect(viewer(page)).toHaveCount(0);
        await expect(page).toHaveURL(link);
        expect(refused).toEqual([]);
      });
    });
