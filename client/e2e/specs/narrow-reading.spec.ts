// Reading and answering on a narrow screen with a keyboard.
import type { Page } from "@playwright/test";
import { expect, peopleTest, test } from "../src/fixtures.ts";
import { makeCanvas, newVersion } from "../src/canvas.ts";

test.use({ viewport: { width: 390, height: 900 } });
peopleTest.use({ viewport: { width: 390, height: 900 } });

test("a long title fits and ordinary words stay whole", async ({ app, cadenza, page }) => {
  const title = "A".repeat(145);
  const id = await cadenza.seed.post("long-title", { session: "extra", title, template: "note", data: { body: "Hi" } });
  await page.goto(`/a/${id}`);
  const heading = page.getByRole("heading", { level: 1, name: title });
  await expect(heading).toBeVisible();
  expect.soft(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
  await app.gotoLibrary();
  await expect(app.row(title).first()).toBeVisible();
  expect.soft(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
  const canvas = await makeCanvas(cadenza.owner.client, `Invoice wording payments ${title}`, "Hi");
  await page.goto(`/a/${canvas}`);
  expect(
    await page.getByRole("heading", { level: 1 }).evaluate((el) => {
      const range = document.createRange();
      const start = el.textContent.indexOf("payments");
      range.setStart(el.firstChild!, start);
      range.setEnd(el.firstChild!, start + "payments".length);
      return range.getClientRects().length;
    }),
  ).toBe(1);
  await app.moreMenu("Delete");
  const dialog = app.dialog(/Delete/);
  await expect(dialog).toBeVisible();
  expect(await dialog.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
});

test.describe(() => {
  // In WebKit the service worker answers before the route below can.
  test.use({ serviceWorkers: "block" });
  test("the Connect page fits a server's long name", async ({ page }) => {
    const name = "ế".repeat(120);
    await page.route("**/api/v1/connections/pending/*", (r) => r.fulfill({ json: { name, from: "192.0.2.1", created: 1, expires: 2 } }));
    await page.goto("/connect?code=ABCD-2345");
    await expect(page.getByText(name)).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
  });
});

const lines = "Some text to read.\n\n".repeat(50);
const longBody = `${lines}[Middle](https://example.org/)\n\n${lines}`;

test("undoing a comment keeps focus and position on a link in the post", async ({ app, page }) => {
  await app.arrive("comment-place", { session: "extra", title: "Long post", template: "note", data: { body: longBody } });
  await app.open("comment-place");
  const link = page.getByRole("link", { name: "Middle" });
  await link.focus();
  await expect(link).toBeInViewport();
  await page.keyboard.press("c");
  const comment = "Keep this example.";
  await app.dialog("Comment").getByRole("textbox").fill(comment);
  await page.keyboard.press("Control+Enter");
  const reply = app.artifact.getByText(comment);
  await expect(reply).toBeVisible();
  await expect(link).toBeFocused();
  await expect(link).toBeInViewport();
  const position = () => link.evaluate((el) => el.getBoundingClientRect().top);
  const before = await position();
  await page.keyboard.press("Control+z");
  await expect(reply).toBeHidden();
  expect.soft(await position()).toBe(before);
  await expect(link).toBeFocused();
});

test("a new version keeps the reader's place when a focused link goes away", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "A long canvas", longBody);
  await page.goto(`/a/${id}`);
  const link = page.getByRole("link", { name: "Middle" });
  await link.focus();
  await page.keyboard.press("Shift");
  await expect(link).toBeInViewport();
  const title = page.getByRole("heading", { level: 1 });
  await expect(title).not.toBeInViewport();
  await newVersion(client, id);
  await expect(page.getByText("Order total", { exact: true }).first()).toBeVisible();
  await expect(title).toBeFocused();
  await expect(title).not.toBeInViewport();
  await expect(link).toBeInViewport();
});

test("only keyboard Undo brings the title into view", async ({ app, page }) => {
  await app.open("a1");
  await page.addStyleTag({ content: ".cz-ask.req { margin-top: 110vh }" });
  const allow = app.button("Only this session");
  const title = page.getByRole("heading", { level: 1 });
  for (const decide of ["click", "key"]) {
    for (const undo of ["click", "key", "button-key"]) {
      await allow.scrollIntoViewIfNeeded();
      if (decide === "click") await allow.click();
      else await allow.press("Enter");
      await expect(app.toast(/can read it/)).toBeVisible();
      await expect(allow).toBeHidden();
      await expect(title).not.toBeInViewport();
      if (undo === "click") await app.undo();
      else if (undo === "button-key") await app.button("Undo").press("Enter");
      else await page.keyboard.press("Control+z");
      await expect(allow).toBeVisible();
      if (undo === "click") await expect(title).not.toBeInViewport();
      else {
        await expect(title).toBeFocused();
        await expect(title).toBeInViewport();
      }
    }
  }
});

test("Who can read this keeps ordinary words together", async ({ app, page }) => {
  await app.open("u1");
  await app.moreMenu("Who can read this");
  const label = app.dialog("Who can read this").getByText(/^Hidden from agents' list/);
  await expect(label).toBeVisible();
  for (const px of [28, 32]) {
    await page.evaluate((size) => (document.documentElement.style.fontSize = `${size}px`), px);
    const broken = await label.evaluate((el) => {
      const text = el.firstChild!;
      const range = document.createRange();
      return [...text.textContent!.matchAll(/\S+/g)]
        .filter(({ index: start, 0: word }) => {
          range.setStart(text, start);
          range.setEnd(text, start + word.length);
          return range.getClientRects().length > 1;
        })
        .map(([word]) => word);
    });
    expect.soft(broken).toEqual([]);
  }
});

test("answer key hints have 4.5:1 contrast", async ({ app, page }) => {
  // Narrower windows have no room for them.
  await page.setViewportSize({ width: 768, height: 900 });
  await app.open("a1");
  const send = app.button("Send");
  const hints = page.locator(".cz-send button kbd");
  await expect(send.locator("kbd")).toBeVisible();
  for (const state of ["disabled", "enabled", "hover", "focus", "active"]) {
    if (state === "enabled") await page.getByRole("radio", { name: /Open by default/ }).click();
    if (state === "hover") await send.hover();
    if (state === "focus") {
      await page.mouse.move(0, 0);
      await send.focus();
    }
    if (state === "active") {
      await send.hover();
      await page.mouse.down();
    }
    for (const mode of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme: mode });
      await expect(page.locator("html")).toHaveAttribute("data-mode", mode);
      const ratios = await hints.evaluateAll((keys) => {
        const ctx = document.createElement("canvas").getContext("2d")!;
        function luminance(color: string, brightness: number, opacity = 1) {
          ctx.globalAlpha = opacity;
          ctx.fillStyle = color;
          ctx.fillRect(0, 0, 1, 1);
          const rgb = ctx.getImageData(0, 0, 1, 1).data;
          return [0.2126, 0.7152, 0.0722].reduce((sum, weight, i) => {
            const v = Math.min(1, (rgb[i]! * brightness) / 255);
            return sum + weight * (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
          }, 0.05);
        }
        // The generated token rules list every scheme and every style with its own accent.
        const themes = new Map<string, string>();
        for (const sheet of Array.from(document.styleSheets)) {
          for (const rule of Array.from(sheet.cssRules)) {
            if (!(rule instanceof CSSStyleRule) || !rule.style.getPropertyValue("--pencil")) continue;
            const match = rule.selectorText.match(/data-(scheme|style)="([^"]+)"/);
            if (match) themes.set(match[2]!, match[1]!);
          }
        }
        return [...themes].flatMap(([theme, attr]) => {
          const root = document.documentElement;
          root.dataset.style = "terminal";
          root.dataset.scheme = "cadenza";
          root.dataset[attr] = theme;
          return keys.map((key) => {
            const style = getComputedStyle(key);
            const button = getComputedStyle(key.parentElement!);
            const brightness = Number(button.filter.match(/brightness\(([\d.]+)\)/)?.[1] ?? 1);
            const bg = luminance(button.backgroundColor, brightness);
            const fg = luminance(style.color, brightness, Number(style.opacity));
            return { theme, ratio: Math.max(bg, fg) / Math.min(bg, fg) };
          });
        });
      });
      expect(ratios.map((r) => r.theme)).toEqual(expect.arrayContaining(["onedark", "tokyonight", "studio"]));
      expect
        .soft(
          ratios.filter((r) => r.ratio < 4.5),
          `${state} ${mode}`,
        )
        .toEqual([]);
    }
  }
});

test("Settings choices fit at default and large font sizes", async ({ app, page }) => {
  for (const section of ["server", "text-size"]) {
    await app.settings(section);
    const groups = page.locator(".seg");
    await expect(groups.first()).toBeVisible();
    for (const [width, px] of [
      [320, 16],
      [360, 16],
      [375, 16],
      [390, 16],
      [390, 18],
      [390, 24],
      [390, 32],
      [412, 16],
    ] as const) {
      await page.setViewportSize({ width, height: 900 });
      await page.evaluate((size) => (document.documentElement.style.fontSize = `${size}px`), px);
      await page.evaluate(() => document.fonts.ready.then(() => true));
      for (const group of await groups.all()) {
        const choices = group.getByRole("radio");
        if (width === 412 || (px <= 18 && section === "text-size")) {
          const rows = await choices.evaluateAll((buttons) => new Set(buttons.map((b) => b.getBoundingClientRect().top)).size);
          expect.soft(rows, `${width} ${px}`).toBe(1);
          const singleLine = await choices.evaluateAll((buttons) =>
            buttons.every((button) => {
              const range = document.createRange();
              range.selectNodeContents(button);
              return range.getClientRects().length === 1;
            }),
          );
          expect.soft(singleLine, `${width} ${px}`).toBe(true);
        }
        const fit = await choices.evaluateAll((buttons) =>
          buttons.every((b) => {
            const rect = b.getBoundingClientRect();
            const track = b.parentElement!.getBoundingClientRect();
            return (
              rect.left >= track.left &&
              rect.right <= track.right &&
              track.right <= innerWidth &&
              b.scrollWidth <= b.clientWidth &&
              b.scrollHeight <= b.clientHeight
            );
          }),
        );
        expect.soft(fit, `${section} ${px}: ${await group.getAttribute("aria-label")}`).toBe(true);
      }
    }
  }
});

test("Settings shows a whole access request: who asks, for what and for which artifact", async ({ app, page }) => {
  const title = "Request line in full, with a title that is longer than the screen is wide";
  const id = await app.arrive("narrow-request", { session: "s1", title, template: "note" });
  await app.agent("s3").run(["open", id, "--reason", "I need the dates"]);
  await app.settings("access");
  const line = page.getByText(new RegExp(`wants to read “${title}”`));
  await expect(line).toBeVisible();
  expect(await line.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
  const row = page.getByRole("listitem").filter({ has: line });
  await row.getByRole("button", { name: "Don't allow" }).click();
  await expect(line).toHaveCount(0);
});

test("the bar of the licences shows their name whole, apart from Back, and with large text not at all", async ({ app, page }) => {
  await app.settings("licences");
  await expect(page.getByText("Third-party software and fonts in Cadenza")).toBeVisible();
  await page.evaluate(() => scrollTo(0, 2000));
  await expect(page.locator(".back-bar.solid")).toBeVisible();
  const title = page.locator(".back-mid");
  expect(await title.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
  const gap = await page.locator(".back-bar").evaluate((bar) => {
    // A longer one is cut, but never touches Back.
    bar.querySelector(".back-mid")!.textContent = "Open-source licences";
    const range = document.createRange();
    range.selectNodeContents(bar.querySelector(".back-mid")!);
    return range.getBoundingClientRect().left - bar.querySelector(".back span")!.getBoundingClientRect().right;
  });
  expect(gap).toBeGreaterThanOrEqual(8);
  await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
  await expect(title).toBeHidden();
  await expect(page.getByRole("link", { name: "Settings" })).toBeVisible();
});

/** Opens the licences from their row at the end of Settings; Back shows the row where it was. */
async function backToTheRow(page: Page, section: string) {
  await page.goto(`/settings/${section}`);
  const row = page.getByRole("link", { name: /^Open-source licences/ });
  await expect(row).toBeVisible();
  await expect(page.getByRole("link", { name: /^Server admin/ })).toBeVisible();
  await page.waitForLoadState("networkidle");
  await row.scrollIntoViewIfNeeded();
  await page.evaluate(() => scrollBy(0, 60));
  const top = async () => Math.round((await row.boundingBox())!.y);
  const before = await top();
  await row.click();
  await expect(page.getByRole("heading", { level: 1, name: "Open-source licences" })).toBeVisible();
  expect(await page.evaluate(() => scrollY)).toBe(0);
  await page.evaluate(() => scrollTo(0, 2000));
  await page.getByRole("link", { name: "Settings" }).click();
  await expect(page.getByRole("link", { name: /^Server admin/ })).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expect.poll(top).toBe(before);
  // Another section starts at its top.
  await page.getByRole("link", { name: "Settings", exact: true }).click();
  await page.getByRole("link", { name: /^Appearance/ }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Appearance" })).toBeVisible();
  expect(await page.evaluate(() => scrollY)).toBe(0);
}

test("Back from the licences returns to their row", ({ page }) => backToTheRow(page, "server"));
peopleTest("Back from the licences returns to their row in Account", ({ page }) => backToTheRow(page, "account"));
