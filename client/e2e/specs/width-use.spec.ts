import type { Browser, Page } from "@playwright/test";
import { expect, sourcesTest, test } from "../src/fixtures.ts";
import { tabKey } from "../src/keyboard.ts";
import type { App } from "../src/app.ts";
import { makeCanvas } from "../src/canvas.ts";
import { sessions, type SessionKey } from "../src/scenario.ts";

// The widths as a person meets them: comparisons and pins, two tabs, no network, small windows, long Vietnamese texts.

const viet = "Trang thanh toán mới gộp hai bước thành một, để người mua không phải quay lại khi nhập mã giảm giá nghiêng ngả. ";
const LINE = 623; // the text column of Normal

const chooser = (page: Page) => page.getByRole("button", { name: /^Width: / });
const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
const setWidth = (page: Page, w: string) => page.evaluate((v) => localStorage.setItem("cadenza.width", v), w);
const bodyWidth = (page: Page) => page.locator(".post-body").evaluate((e) => Math.round(e.getBoundingClientRect().width));

test.use({ viewport: { width: 1440, height: 900 } });

/** A real picture; the page used is closed again. */
async function picture(browser: Browser, width: number, height: number): Promise<Buffer> {
  const page = await browser.newPage({ viewport: { width, height } });
  await page.setContent(`<body style="margin:0;height:100vh;background:linear-gradient(135deg,teal,gold)">`);
  const png = await page.screenshot({ scale: "css" }); // as many pixels as asked for, on every screen
  await page.close();
  return png;
}

/** Comparisons, a gallery, pictures and a web page in one artifact, posted by an agent through the CLI. */
async function pictures(app: App, browser: Browser, key: SessionKey): Promise<{ thread: string; post: string }> {
  const m = app.agentMachine(key);
  const s = sessions[key];
  const files: Record<string, Buffer | string> = {
    "wide.png": await picture(browser, 1000, 500),
    "phone.png": await picture(browser, 390, 844),
    "small.png": await picture(browser, 300, 150),
    "page.html":
      "<!doctype html><script>try{parent.localStorage.setItem('cadenza.width','full')}catch(e){document.write('blocked')}</script>",
  };
  for (const [n, c] of Object.entries(files)) await m.file(s, n, c);
  const f = (n: string) => ({ file: `./${n}` });
  const data = {
    text: viet,
    compare: { before: f("wide.png"), after: f("wide.png"), caption: viet },
    phonecompare: { before: f("phone.png"), after: f("phone.png") },
    gallery: [
      { ...f("phone.png"), caption: viet },
      { ...f("wide.png"), caption: "B" },
    ],
    image: f("wide.png"),
    small: f("small.png"),
    page: f("page.html"),
  };
  const blocks = {
    text: "text",
    compare: "compare",
    phonecompare: "compare",
    gallery: "gallery",
    image: "image",
    small: "image",
    page: "webpage",
  };
  const template = {
    name: "all-pictures",
    use_for: "Every kind of picture at once.",
    guide: "For checking widths.",
    slots: Object.entries(blocks).map(([name, block]) => ({ name, block, label: name, ...(name === "text" ? { required: true } : {}) })),
    example: data,
  };
  await m.json(s, ["add-template", await m.file(s, "all-pictures.json", JSON.stringify(template))]);
  return m.json(s, ["post", "--new", "--title", "Pictures", "--template", template.name, "--data", JSON.stringify(data)]);
}

/** Posts one note as an agent. */
const note = (app: App, key: SessionKey, body: string, to: string[] = ["--new"]) =>
  app.agent(key).json<{ thread: string }>(["post", ...to, "--title", "Note", "--template", "note", "--data", JSON.stringify({ body })]);

/** Every picture `pictures` posted is drawn in full, so nothing changes its size any more. */
async function loaded(page: Page) {
  const all = page.locator(".cz-slot img");
  await expect(all).toHaveCount(8); // before that the page may show none, and none of none is missing
  for (const img of await all.all()) {
    await img.evaluate((i) => i.scrollIntoView({ block: "center", inline: "center", behavior: "instant" }));
    // A preview comes first and has its own size; data-full names the picture itself.
    await expect
      .poll(() => img.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth > 0 && i.getAttribute("src") === i.dataset.full))
      .toBe(true);
  }
  for (const slot of await page.locator(".cz-slot").all()) await slot.scrollIntoViewIfNeeded();
}

test("a comparison ends with its pictures, names both, and an agent's page can't choose the width", async ({ app, page, browser }) => {
  const { thread } = await pictures(app, browser, "s1");
  await page.goto(`/t/${thread}`);
  await setWidth(page, "medium");
  await page.reload();
  await loaded(page);
  await expect(page.frameLocator(".cz-webpage iframe").getByText("blocked")).toBeVisible();
  await expect(chooser(page)).toHaveText("Medium");
  await chooser(page).click();
  await expect(chooser(page)).toHaveText("Full");
  const drawn = (slot: string) =>
    page
      .locator(`.cz-slot[data-slot="${slot}"] img`)
      .first()
      .evaluate((i) => i.clientWidth);
  expect(await drawn("phonecompare")).toBeLessThanOrEqual(LINE);
  expect(await drawn("compare")).toBeGreaterThan(990);
  expect(await drawn("compare")).toBeLessThanOrEqual(1000);
  // Each name is a small tag that lies on top of the pictures.
  const block = page.locator('.cz-slot[data-slot="compare"] .cz-compare');
  await block.scrollIntoViewIfNeeded();
  for (const [name, side] of [
    [".cz-tag-before", "left"],
    [".cz-tag-after", "right"],
  ] as const) {
    const tag = await block.locator(name).evaluate((el) => {
      const [r, box] = [el.getBoundingClientRect(), el.parentElement!.getBoundingClientRect()];
      (el as HTMLElement).style.pointerEvents = "auto";
      const seen = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2) === el;
      return { seen, width: r.width, left: r.left - box.left, right: box.right - r.right };
    });
    expect(tag.seen, name).toBe(true);
    expect(tag.width, name).toBeLessThan(80);
    expect(tag[side], name).toBeLessThan(12);
  }
});

test("real pins stay on the same spot of their pictures", async ({ app, page, browser, cadenza }) => {
  const { thread, post } = await pictures(app, browser, "s3");
  const spots = [["image"], ["small"], ["compare"], ["phonecompare"], ["gallery", "Image 2: B"]] as const;
  for (const [block, quote] of spots)
    await cadenza.owner.client.call("add-reply", {
      body: { post_id: post, kind: "comment", text: `Chỗ này ở ${block}`, spot: { attachment: 0, block, x: 0.9, y: 0.8, quote } },
    });
  await page.goto(`/t/${thread}`);
  await loaded(page);
  await expect(page.locator(".cz-pin")).toHaveCount(spots.length);
  const where = () =>
    page.locator(".cz-pin").evaluateAll((pins) =>
      pins.map((p) => {
        const slot = p.closest<HTMLElement>(".cz-slot")!;
        const img = (p.closest(".cz-image") ?? slot).querySelector("img")!;
        const [a, b] = [p.getBoundingClientRect(), img.getBoundingClientRect()];
        return {
          slot: slot.dataset.slot,
          x: (a.left + a.width / 2 - b.left) / b.width,
          y: (a.top + a.height / 2 - b.top) / b.height,
        };
      }),
    );
  const check = async (width: string) => {
    for (const { slot, x, y } of await where()) {
      expect(Math.abs(x - 0.9), `${width} ${slot} across`).toBeLessThan(0.03);
      expect(Math.abs(y - 0.8), `${width} ${slot} down`).toBeLessThan(0.03);
    }
  };
  await check("Normal");
  for (const w of ["Medium", "Full"]) {
    await chooser(page).click();
    await expect(chooser(page)).toHaveText(w);
    await check(w);
  }
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(chooser(page)).toHaveCount(0);
  await check("phone-size screen");
  // Beside a small picture there is nothing to point at.
  const small = page.locator('.cz-slot[data-slot="small"] .cz-image');
  expect(await small.evaluate((el) => el.clientWidth - el.querySelector("img")!.clientWidth)).toBe(0);
});

test("a second tab takes the width over; back, offline and a new version keep it", async ({ app, page, context }) => {
  const { thread } = await note(app, "s1", viet.repeat(5));
  await page.goto(`/t/${thread}`);
  await expect(chooser(page)).toHaveText("Normal");
  const other = await context.newPage();
  await other.setViewportSize({ width: 1440, height: 900 });
  await other.goto(`/t/${app.id("a2")}`);
  await expect(chooser(other)).toHaveText("Normal");
  await chooser(page).click();
  await chooser(page).click();
  await expect(chooser(page)).toHaveText("Full");
  await expect(chooser(other)).toHaveText("Full");
  await other
    .getByRole("complementary", { name: "Sidebar" })
    .getByRole("link", { name: /Pick a job queue/ })
    .first()
    .click();
  await expect(other.getByRole("heading", { level: 1 })).toContainText("Pick a job queue");
  await expect(chooser(other)).toHaveText("Full");
  await other.goBack();
  await expect(chooser(other)).toHaveText("Full");

  await note(app, "s1", `Mới. ${viet}`, ["--artifact", thread]);
  await expect(page.getByRole("tab").nth(1)).toBeVisible();
  await expect(chooser(page)).toHaveText("Full");
  await context.setOffline(true);
  await page.keyboard.press("Shift+W");
  await page.keyboard.press("Shift+W");
  await expect(chooser(page)).toHaveText("Medium");
  await context.setOffline(false);
  await page.reload();
  await expect(chooser(page)).toHaveText("Medium");
});

test("what you type, focus and Back survive; W in a field or behind a dialog is no key", async ({ app, page }) => {
  const asked = await app
    .agent("s1")
    .json<{ thread: string }>(["ask", "Nên dùng cách nào?", "--why", viet, "--if-yes", "a", "--if-no", "b"]);
  await page.goto(`/t/${asked.thread}`);
  const field = page.locator(".cz-ask").getByRole("textbox").first();
  await field.click();
  await page.keyboard.type("Wide Windows");
  await expect(field).toHaveValue("Wide Windows");
  await expect(chooser(page)).toHaveText("Normal");
  const steps = await page.evaluate(() => window.history.length);
  // A pointer click need not focus a button. Start on it and keep pressing without refocusing.
  await chooser(page).focus();
  for (let i = 0; i < 20; i++) await page.keyboard.press("Enter");
  await expect(chooser(page)).toHaveText("Full"); // 20 steps of 3
  await expect(field).toHaveValue("Wide Windows");
  await expect(chooser(page)).toBeFocused();
  expect(await page.evaluate(() => window.history.length)).toBe(steps);
  await page.getByRole("heading", { level: 1 }).click();
  await page.keyboard.press("c");
  await expect(app.dialog("Comment")).toBeVisible();
  await page.keyboard.press(tabKey(page));
  await page.keyboard.press(tabKey(page));
  await page.keyboard.press("Shift+W");
  await expect(page.locator(".cz-width")).toHaveText("Full");
});

test("what you read in a long canvas stays, and at the end of the page stays on screen", async ({ page, cadenza }) => {
  const table = `| ${"Cột | ".repeat(10)}\n|${" --- |".repeat(10)}\n${`| ${"giá trị dài dài | ".repeat(10)}\n`.repeat(8)}`;
  const body = Array.from({ length: 12 }, (_, i) => `## Phần ${i}\n\nĐoạn-${i} ${viet.repeat(5)}\n\n${table}`).join("\n\n");
  const id = await makeCanvas(cadenza.owner.client, "Canvas dài", body);
  await page.goto(`/t/${id}`);
  await page.getByText("Đoạn-0 ").waitFor();
  for (const n of [1, 6, 11]) {
    const p = page.getByText(`Đoạn-${n} Trang`);
    const top = () => p.evaluate((el) => el.getBoundingClientRect().top);
    await p.evaluate((el) => window.scrollBy({ top: el.getBoundingClientRect().top - 280, behavior: "instant" }));
    for (const w of ["Medium", "Full", "Normal"]) {
      const before = await top();
      await page.keyboard.press("Shift+W");
      await expect(chooser(page)).toHaveText(w);
      if (n < 11) expect(Math.abs((await top()) - before), `${n} ${w}`).toBeLessThan(60);
      else await expect(p).toBeInViewport();
    }
  }
});

test("a small window has no button until there is room; other windows never scroll sideways", async ({ app, page }) => {
  await app.open("a1");
  for (const width of [900, 700]) {
    await page.setViewportSize({ width, height: 900 });
    await expect(chooser(page)).toHaveCount(0);
    await page.keyboard.press("Shift+W");
  }
  // Without the sidebar the same window has room.
  await page.setViewportSize({ width: 900, height: 900 });
  await page.keyboard.press("Shift+L");
  await expect(chooser(page)).toHaveText("Normal");
  await page.keyboard.press("Shift+L");
  await expect(chooser(page)).toHaveCount(0);
  for (const width of [1100, 2560]) {
    await page.setViewportSize({ width, height: 900 });
    const seen: number[] = [];
    for (const w of ["Normal", "Medium", "Full"]) {
      await expect(chooser(page)).toHaveText(w);
      seen.push(await bodyWidth(page));
      expect(await sideways(page), `${width} ${w}`).toBeLessThanOrEqual(0);
      await chooser(page).click();
    }
    expect(seen[1], `${width}`).toBeGreaterThan(seen[0]!);
    expect(seen[2], `${width}`).toBeGreaterThan(seen[1]!);
  }
});

test("a quote keeps the line it has in Normal", async ({ app, page }) => {
  const { thread } = await note(app, "s1", `> ${viet.repeat(4)}`);
  await page.goto(`/t/${thread}`);
  const width = () => page.locator("blockquote").evaluate((e) => Math.round(e.getBoundingClientRect().width));
  const normal = await width();
  for (const w of ["Medium", "Full"]) {
    await chooser(page).click();
    await expect(chooser(page)).toHaveText(w);
    expect(await width(), w).toBe(normal);
  }
});

sourcesTest("an artifact on another server has the button and the same width", async ({ app, page, cadenza }) => {
  await app.open("a1");
  await chooser(page).click();
  await app.signInToMutex();
  await app.openOnMutex(cadenza.mutex!.nightly);
  await expect(chooser(page)).toHaveText("Medium");
  await page.keyboard.press("Shift+W");
  await expect(chooser(page)).toHaveText("Full");
});
