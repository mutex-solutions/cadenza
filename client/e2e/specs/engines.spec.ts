// What depends on the browser's engine: where the keys go after a click, what a busy one shows, when a page zooms. It
// runs in Chromium, Firefox and WebKit (Safari's engine).
import type { Page } from "@playwright/test";
import { canvasText, canvasTexts, expectSaved, makeCanvas, newVersion, writeCanvas } from "../src/canvas.ts";
import { emptyTest, expect, peopleTest, test } from "../src/fixtures.ts";
import { signUp } from "../src/signup.ts";
import { axeProblems } from "../src/ui/axe.ts";
import { test as screenTest } from "../src/ui/world.ts";

screenTest("axe can check a dialog after Playwright finds it by its heading", async ({ page }) => {
  await page.setContent('<div role="dialog" aria-labelledby="title"><h2 id="title">Company SSO</h2><button>Save</button></div>');
  await expect(page.getByRole("dialog", { name: "Company SSO" })).toBeVisible();
  expect(await axeProblems(page, '[role="dialog"]')).toEqual([]);
});

for (const [name, typed, want] of [
  ["Checklist", "bread", "Milk.\n- [ ] bread\n- [ ] eggs\n"],
  ["Table", "bread", "Milk.\n\n| bread |  |\n| --- | --- |\n|  |  |\n"],
] as const) {
  emptyTest(`what is typed after ${name} goes into it`, async ({ page, cadenza }) => {
    await page.goto("/new");
    await writeCanvas(page, "Shopping\nMilk.");
    await page.getByRole("toolbar", { name: "Insert" }).getByRole("button", { name, exact: true }).click();
    await expect(canvasText(page)).toBeFocused();
    await page.keyboard.type(typed);
    if (name === "Checklist") {
      await page.keyboard.press("Enter");
      await page.keyboard.type("eggs");
    }
    await expect.poll(() => canvasTexts(cadenza.owner.client)).toEqual([want]);
    await expectSaved(page);
  });
}

emptyTest.describe("without the service worker, whose requests a test can't hold back in WebKit", () => {
  emptyTest.use({ serviceWorkers: "block" });

  emptyTest("a page whose live stream gets no answer still shows what changes", async ({ page, cadenza }) => {
    const { client } = cadenza.owner;
    const id = await makeCanvas(client, "Checkout words", "Say **Total**.");
    await page.clock.install();
    let asked = () => {};
    const silent = new Promise<void>((done) => (asked = done));
    // As after a router or a VPN dropped the connection: neither an answer nor an error.
    await page.route("**/api/v1/events/stream**", () => asked());
    await page.goto(`/a/${id}`);
    await expect(page.getByText("Say Total.")).toBeVisible();
    await silent;
    await newVersion(client, id);
    await page.clock.fastForward(11_000);
    await expect(page.getByText("never Grand total")).toBeVisible();
  });
});

/** Drops a file on the page. Whether dragging it over and letting it go were taken: if not, the browser would leave the page for the file. */
const dropFile = (page: Page) =>
  page.evaluate(() => {
    const dataTransfer = new DataTransfer();
    dataTransfer.items.add(new File(["hello"], "notes.txt", { type: "text/plain" }));
    return ["dragover", "drop"].map(
      (kind) => !document.body.dispatchEvent(new DragEvent(kind, { dataTransfer, bubbles: true, cancelable: true })),
    );
  });

peopleTest("a closed invitation leads back to sign in", async ({ page, context }) => {
  await context.clearCookies();
  await page.goto("/signin/email#token=cz_join_missing");
  await expect(page.getByRole("alert")).toContainText("no longer valid");
  await page.getByRole("link", { name: "Back to sign in" }).click();
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
});

test("a file dropped on a public copy stays on the device", async ({ page, cadenza }) => {
  const { client } = cadenza.owner;
  const host = cadenza.seed.host!;
  const id = await makeCanvas(client, "Weekend", "Walk home.");
  const { link } = await client.call("copy-publish", { params: { id }, body: { host_id: host.id } });
  await page.goto(new URL(link!, host.server.url).href);
  await expect(page.getByRole("heading", { name: "Weekend" }).first()).toBeVisible();
  expect(await dropFile(page)).toEqual([true, true]);
  await expect(page.getByRole("status").filter({ hasText: "1 file not uploaded" })).toBeVisible();
});

emptyTest.describe("a file dropped as the library opens", () => {
  // Requests must reach page.route.
  emptyTest.use({ serviceWorkers: "block" });

  emptyTest("waits for the app and for the upload window, and is uploaded", async ({ page }) => {
    let signIn = () => {};
    let sendSheet = () => {};
    const signedIn = new Promise<void>((done) => (signIn = done));
    const sheet = new Promise<void>((done) => (sendSheet = done));
    await page.route("**/api/v1/me", (r) => signedIn.then(() => r.continue()));
    await page.route("**/assets/UploadDialog-*.js", (r) => sheet.then(() => r.continue()));
    await page.goto("/");
    await expect(page.getByText("Loading…")).toBeVisible();
    const taken = await dropFile(page);
    expect(taken).toEqual([true, true]);
    signIn();
    await expect(page.getByText("Getting ready to upload 1 file…")).toBeVisible();
    sendSheet();
    const dialog = page.getByRole("dialog", { name: "Upload 1 file" });
    await expect(dialog).toContainText("notes.txt");
    await expect(page.getByText("Getting ready to upload 1 file…")).toBeHidden();
    // A new account's welcome comes over it.
    await page.getByRole("button", { name: "Not now", exact: true }).click();
    await dialog.getByRole("button", { name: "Done" }).click();
    await expect(page.getByRole("heading", { name: "notes.txt" }).first()).toBeVisible();
  });
});

emptyTest.describe("a file dropped where none is taken", () => {
  // Requests must reach page.route.
  emptyTest.use({ serviceWorkers: "block" });

  /** Opens an address and drops a file before the app has loaded. */
  async function dropEarly(page: Page, address: string) {
    let send = () => {};
    const sent = new Promise<void>((done) => (send = done));
    await page.route("**/assets/index-*.js", (r) => sent.then(() => r.continue()));
    await page.goto(address, { waitUntil: "commit" });
    // Not waitForFunction, which looks once per frame: WebKit draws none before the app is there.
    await expect.poll(() => page.evaluate(() => "cadenzaDropped" in window && !!document.body)).toBe(true);
    expect(await dropFile(page)).toEqual([true, true]);
    send();
  }

  for (const [address, heading] of [
    ["/report", /report/i],
    ["/report/counter", /./],
    ["/signin/preview", "Sign in"],
    ["/account/verify-email", "Couldn't verify this email"],
  ] as const) {
    emptyTest(`is said not to be uploaded on ${address}, before the page has loaded and after`, async ({ page }) => {
      await dropEarly(page, address);
      // Where the app's messages show, in the window whatever the page's length.
      const said = page.locator("#notices").getByText("1 file not uploaded");
      await expect(said).toBeVisible();
      await expect(page.getByRole("heading", { name: heading }).first()).toBeVisible();
      await expect(said).toBeHidden();
      expect(await dropFile(page)).toEqual([true, true]);
      await expect(said).toBeVisible();
    });
  }

  emptyTest("is said not to be uploaded before a sign-in that leads to another address", async ({ page, context }) => {
    await context.clearCookies();
    await dropEarly(page, "/signin?return=%2Fsettings");
    await expect(page.getByText("1 file not uploaded")).toBeVisible();
    await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  });

  emptyTest("is said not to be uploaded after the company's sign-in, once", async ({ page, context }) => {
    const cookies = await context.cookies();
    await context.clearCookies();
    await page.route("**/api/v1/auth/methods", (r) =>
      r.fulfill({ json: { passkey: false, email_link: false, password: true, sso: { name: "Acme SSO" } } }),
    );
    await page.route("**/api/v1/auth/sso/start", (r) => r.fulfill({ json: { url: "https://id.acme.test/" } }));
    await page.route("https://id.acme.test/", (r) => r.fulfill({ contentType: "text/html", body: "<h1>Acme</h1>" }));
    await dropEarly(page, "/");
    await page.getByRole("button", { name: "Continue with Acme SSO" }).click();
    await expect(page.getByRole("heading", { name: "Acme" })).toBeVisible();
    await context.addCookies(cookies);
    await page.goto("/");
    const said = page.getByText("1 file not uploaded");
    await expect(said).toBeVisible();
    await page.reload();
    await expect(page.getByRole("button", { name: "Not now", exact: true })).toBeVisible();
    await expect(said).toBeHidden();
  });
});

emptyTest("the first key in a new drawing picks its tool", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Not now", exact: true }).click();
  await page.getByRole("button", { name: "Add a note or files" }).first().click();
  await page.getByRole("menuitem", { name: "New drawing" }).click();
  await page.locator(".draw-board canvas.interactive").waitFor();
  await expect(page.locator(".draw-board .excalidraw-container")).toBeFocused();
  await page.keyboard.press("r");
  const board = (await page.locator(".draw-board").boundingBox())!;
  await page.mouse.move(board.x + board.width / 2, board.y + board.height / 2);
  await page.mouse.down();
  await page.mouse.move(board.x + board.width / 2 + 120, board.y + board.height / 2 + 80, { steps: 4 });
  await page.mouse.up();
  await expect(page.getByRole("button", { name: "Save", exact: true })).toHaveAttribute("aria-disabled", "false");
});

test("Escape gives the keyboard back to the menu that opened Share, whose letter works in it", async ({ app, page }) => {
  await app.open("a1");
  await app.more.focus();
  await page.keyboard.press("Enter");
  await expect(app.menu.getByRole("menuitem", { name: /^Share/ })).toBeVisible();
  await page.keyboard.press("Shift+S");
  // The dialog that says "Loading…" has made way for this one.
  await expect(app.share.getByRole("radio", { name: "Send a copy" }).or(app.share.getByText("Send a copy")).first()).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(app.dialog()).toHaveCount(0);
  await expect(app.more).toBeFocused();
});

test("Escape gives the keyboard back to the line under the title that opened Agent access", async ({ app, page }) => {
  await app.open("u1");
  const line = page.locator(".cz-access-lines").getByRole("button").first();
  await line.focus();
  await page.keyboard.press("Enter");
  await expect(app.dialog("Agent access")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(app.dialog()).toHaveCount(0);
  await expect(line).toBeFocused();
});

test("a library row can be read from its first moment, also when the browser is too busy to move it", async ({ app }) => {
  await app.gotoLibrary();
  const row = app.row(/Checkout redesign/);
  await expect(row).toBeVisible();
  const first = await row.evaluate((el) => {
    const li = el.closest<HTMLElement>(".lrow") ?? el;
    // The movement ends once the row has eased in, so it starts again here and is held at its first step.
    li.style.animationName = "none";
    li.getBoundingClientRect();
    li.style.animationName = "";
    const moves = li.getAnimations();
    for (const move of moves) {
      move.pause();
      move.currentTime = 0;
    }
    return { moves: moves.length, opacity: getComputedStyle(li).opacity };
  });
  expect(first).toEqual({ moves: 1, opacity: "1" });
});

test("a row of a long menu reached by keyboard stands above the chevron", async ({ app, page }) => {
  await app.gotoLibrary();
  // Where a row stops depends on the height.
  for (const height of [408, 424, 440]) {
    await page.setViewportSize({ width: 390, height });
    await page.getByRole("button", { name: /^Filter/ }).click();
    const rows = page.locator(".menu .mi");
    await expect(rows.nth(3)).toBeVisible();
    await expect(page.locator(".menu .mi-more")).toBeVisible();
    for (let n = (await rows.count()) - 1; n > 0; n--) {
      await page.keyboard.press("ArrowDown");
      const covered = await page.evaluate(async () => {
        // As painted: a menu says that it scrolled with the next frame.
        await new Promise(requestAnimationFrame);
        const more = document.querySelector(".mi-more")!;
        const under = document.activeElement!.getBoundingClientRect().bottom - more.getBoundingClientRect().top;
        const by = getComputedStyle(more).visibility === "visible" ? Math.max(0, Math.round(under)) : 0;
        return by && `${document.activeElement!.textContent}: ${by}px`;
      });
      expect(covered, `at ${height}px`).toBe(0);
    }
    await page.keyboard.press("Escape");
  }
});

test.describe("on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("fields have letters of 16px or more, so an iPhone does not zoom the page to them", async ({ app, page, browserName }) => {
    test.skip(browserName === "firefox", "Playwright's Firefox has no phone's pointer");
    const small = () =>
      page
        .locator("input:visible, textarea:visible, select:visible")
        .evaluateAll((all) =>
          all
            .filter((el) => !el.matches("[type=checkbox], [type=radio]") && parseFloat(getComputedStyle(el).fontSize) < 16)
            .map(
              (el) => `${el.getAttribute("aria-label") ?? el.getAttribute("placeholder") ?? el.className} ${getComputedStyle(el).fontSize}`,
            ),
        );
    await app.gotoLibrary();
    await expect(app.search).toBeVisible();
    expect.soft(await small()).toEqual([]);
    await app.open("a1");
    await expect(page.locator("textarea").first()).toBeVisible();
    expect.soft(await small()).toEqual([]);
    await page.goto("/");
    await page.getByRole("button", { name: "Add a note or files" }).first().click();
    await page.getByRole("menuitem", { name: "New drawing" }).click();
    await expect(page.getByRole("textbox", { name: "Title" })).toBeVisible();
    expect.soft(await small()).toEqual([]);
  });
});

peopleTest.describe("on a phone with text at 200 %", () => {
  peopleTest.use({ viewport: { width: 390, height: 844 } });

  peopleTest("a long @name stays inside the button that removes it", async ({ page, cadenza }) => {
    const long = "nguyen.thi.hoang.minh.phuong";
    await cadenza.people!.join(long, "Minh Phuong");
    await page.goto("/admin/users");
    await page
      .getByRole("list", { name: "Users" })
      .getByRole("button", { name: new RegExp(`^${long}`) })
      .click();
    const remove = page.getByRole("button", { name: `Remove the name @${long}` });
    await expect(remove).toBeVisible();
    await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
    await expect.poll(() => remove.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);
  });

  peopleTest("a long @name the server offers stays on the screen", async ({ page, cadenza }) => {
    await signUp(page, cadenza.people!.sink, "phuong@acme.dev");
    await page.getByRole("textbox", { name: "@name" }).fill("Nguyễn Thị Hoàng Minh Phương");
    await page.getByRole("button", { name: "Continue" }).click();
    const offered = page.getByRole("button", { name: "@nguyen.thi.hoang.minh.phuong" });
    await expect(offered).toBeVisible();
    await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
    await expect.poll(() => offered.evaluate((el) => el.getBoundingClientRect().right - window.innerWidth)).toBeLessThanOrEqual(0);
  });
});
