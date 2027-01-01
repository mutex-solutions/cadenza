import type { Locator, Page } from "@playwright/test";
import { expect, sourcesTest, test } from "../src/fixtures.ts";
import type { Owner } from "../src/owner.ts";
import { standsStill } from "../src/scrolling.ts";

// A line that says a server is away must not move the rows: a click would then hit the row above or below.

// Requests must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });
sourcesTest.use({ serviceWorkers: "block" });

const sizes = [
  { width: 1280, height: 800 },
  { width: 390, height: 844 },
];

/** Where each row stands in the window, and which it is. Its age is left out: it changes with the minute. */
const places = (page: Page) =>
  page.locator(".lrow").evaluateAll((rows) =>
    rows.map((r) => {
      const text = r.cloneNode(true) as Element;
      for (const age of text.querySelectorAll(".when")) age.remove();
      return `${Math.round(r.getBoundingClientRect().top)} ${text.textContent}`;
    }),
  );

/** Rows ease in when they first appear: where they stand counts once they are there. */
const settled = (page: Page) =>
  page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => null))).then(() => true));

/** Presses it where it is, as a hand does: click() scrolls first. */
async function press(page: Page, button: Locator) {
  const box = (await button.boundingBox())!;
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
}

/** Presses Try again without a scroll. The page also asks by itself: then the line can be gone already. */
const tryAgain = (page: Page) => page.evaluate(() => document.querySelector<HTMLElement>(".lib-offline button")?.click());

/** Takes a server away from the page. The function it returns gives it back. */
async function takeAway(page: Page, url: string): Promise<() => Promise<void>> {
  const api = `${url}/api/**`;
  await page.route(api, (r) => r.abort());
  return () => page.unroute(api);
}

/** Scrolls to the end of the page. Older rows load as the end comes near. */
async function toTheEnd(page: Page) {
  await expect
    .poll(() =>
      page.evaluate(() => {
        const before = document.documentElement.scrollHeight;
        window.scrollTo(0, before);
        return before === document.documentElement.scrollHeight && Math.ceil(window.scrollY + window.innerHeight) >= before;
      }),
    )
    .toBe(true);
  await standsStill(page);
}

/** The rows in the window that the line's box lies over, seen or not: a press there would not reach them. */
const underTheLine = (page: Page) =>
  page.locator(".lrow").evaluateAll((rows) =>
    rows
      .filter((r) => {
        const box = r.getBoundingClientRect();
        return [box.top + 4, box.top + box.height / 2, box.bottom - 4].some(
          (y) => y > 0 && y < innerHeight && document.elementFromPoint(box.left + box.width / 2, y)?.closest(".lib-away"),
        );
      })
      .map((r) => r.textContent),
  );

/** Where the last thing in the list ends. */
const listEnd = (page: Page) => page.locator(".lib-away").evaluate((room) => room.previousElementSibling!.getBoundingClientRect().bottom);

/** Something new on a server: the page hears of it and asks for its rows. */
async function postNew(client: Owner["client"]): Promise<void> {
  const { id } = await client.call("draft-save", { body: { title: "Later", body: "Words" } });
  await client.call("draft-publish", { params: { id } });
}

/** More of them than one page of the library holds. */
async function postMany(client: Owner["client"]): Promise<void> {
  for (let n = 0; n < 60; n += 10) await Promise.all(Array.from({ length: 10 }, () => postNew(client)));
}

/** Where the first letter in an element stands. */
const firstLetter = (el: Locator) =>
  el.evaluate((box) => {
    const words = document.createTreeWalker(box, NodeFilter.SHOW_TEXT).nextNode()!;
    const range = document.createRange();
    range.setStart(words, 0);
    range.setEnd(words, 1);
    return range.getBoundingClientRect().left;
  });

/** Text at twice its size. */
const largeText = (page: Page) => page.evaluate(() => document.documentElement.style.setProperty("font-size", "200%", "important"));

/** The last row stands whole in the window, right under the page's header: the list went back no further than that. */
async function lastRowShows(page: Page) {
  await expect
    .poll(() =>
      page.evaluate(() => {
        const row = [...document.querySelectorAll(".lrow")].at(-1)!.getBoundingClientRect();
        const under = row.top - document.querySelector(".lib-top")!.getBoundingClientRect().bottom;
        return under >= 0 && under < 32 && row.bottom <= innerHeight;
      }),
    )
    .toBe(true);
}

const scrolled = { "": "", end: ", scrolled to the end", on: ", scrolled on to the end while it is away" };

for (const size of sizes) {
  for (const [to, said] of Object.entries(scrolled)) {
    test(`rows stay where they are when the server goes and comes back at ${size.width}${said}`, async ({ app, page, cadenza }) => {
      await page.setViewportSize(size);
      await app.gotoLibrary();
      await expect(app.row(/Checkout redesign/).first()).toBeVisible();
      if (to) await toTheEnd(page);
      await settled(page);
      let before = await places(page);
      expect(before.length).toBeGreaterThan(3);
      const line = page.locator(".lib-offline");
      const back = await takeAway(page, cadenza.server.url);
      await postNew(cadenza.owner.client);
      await expect(line).toHaveText("Can't reach the server. Showing what was loaded before. Try again");
      await expect(line).toBeInViewport({ ratio: 1 });
      expect(await places(page)).toEqual(before);
      if (to === "on") {
        // The line made the page longer. Its room has to be there the moment it goes, or the rows come down.
        await toTheEnd(page);
        before = await places(page);
        // Nothing stays under it: 1rem, 15 px on a computer, after the last thing in the list.
        expect(await underTheLine(page)).toEqual([]);
        expect((await line.boundingBox())!.y - (await listEnd(page))).toBeGreaterThanOrEqual(15);
      }
      // From the top the line stands over rows. Nothing unseen may stay there.
      if (!to) expect(await underTheLine(page)).not.toEqual([]);
      await back();
      await press(page, line.getByRole("button", { name: "Try again" }));
      await expect(line).toBeHidden();
      expect(await places(page)).toEqual(before);
      expect(await underTheLine(page)).toEqual([]);
    });
  }

  test(`no row moves when "Load more" goes at ${size.width}`, async ({ app, page, cadenza }) => {
    await postMany(cadenza.owner.client);
    await page.setViewportSize(size);
    const more = page.locator(".lib-more .btn");
    // Online: at the end of the list while its last page is on its way.
    let answer = () => {};
    const asked = new Promise<void>((go) => (answer = go));
    const nextPage = (url: URL) => url.pathname.endsWith("/library") && url.searchParams.has("cursor");
    await page.route(nextPage, async (r) => {
      await asked;
      await r.continue();
    });
    await app.gotoLibrary();
    await expect(more).toBeVisible();
    await toTheEnd(page);
    await settled(page);
    const shown = async () => (await places(page)).filter((p) => Number(p.split(" ")[0]) < size.height);
    let before = await shown();
    expect(before.length).toBeGreaterThan(0);
    answer();
    await expect(more).toBeHidden();
    expect(await shown()).toEqual(before);
    await page.unroute(nextPage);

    // Away: scrolled on to the end, where the next page doesn't come.
    await page.route(nextPage, (r) => r.abort());
    await page.reload();
    await page.evaluate(() => window.scrollTo(0, 0));
    await expect(more).toBeVisible();
    const line = page.locator(".lib-offline");
    const back = await takeAway(page, cadenza.server.url);
    await postNew(cadenza.owner.client);
    await expect(line).toBeVisible();
    await toTheEnd(page);
    await settled(page);
    before = await shown();
    await back();
    await page.unroute(nextPage);
    await tryAgain(page);
    await expect(line).toBeHidden();
    await expect(more).toBeHidden();
    expect(await shown()).toEqual(before);
  });

  // Large text in a window so low that the room which stays is as high as the window.
  const low = { width: size.width, height: size.width < 800 ? 844 : 500 };
  test(`the last row shows when all below it goes, in large text, at ${size.width}`, async ({ app, page, cadenza }) => {
    await postMany(cadenza.owner.client);
    await page.setViewportSize(low);
    const nextPage = (url: URL) => url.pathname.endsWith("/library") && url.searchParams.has("cursor");
    await page.route(nextPage, (r) => r.abort());
    await app.gotoLibrary();
    await largeText(page);
    const more = page.locator(".lib-more .btn");
    await expect(more).toBeVisible();
    const line = page.locator(".lib-offline");
    const back = await takeAway(page, cadenza.server.url);
    await toTheEnd(page);
    await expect(line).toBeVisible();
    // With the room for the line.
    await toTheEnd(page);
    // Of the list only Show 5 more is left in sight, which is no row.
    await page.evaluate(() => {
      const top = document.querySelector(".lib-top")!.getBoundingClientRect().bottom;
      window.scrollBy({ top: [...document.querySelectorAll(".lrow")].at(-1)!.getBoundingClientRect().bottom - top, behavior: "instant" });
    });
    await expect(page.locator(".box-more").last()).toBeInViewport();
    await back();
    await page.unroute(nextPage);
    await tryAgain(page);
    await expect(line).toBeHidden();
    await expect(more).toBeHidden();
    await lastRowShows(page);
  });

  sourcesTest(
    `the last row of two sources shows when "Load more" goes, in large text, at ${size.width}`,
    async ({ app, page, cadenza }) => {
      await postMany(cadenza.mutex!.client);
      await page.setViewportSize({ width: size.width, height: size.width < 800 ? 500 : 390 });
      let answer = () => {};
      const asked = new Promise<void>((go) => (answer = go));
      await page.route(
        (url) => url.href.startsWith(cadenza.mutex!.server.url) && url.pathname.endsWith("/library") && url.searchParams.has("cursor"),
        async (r) => {
          await asked;
          await r.continue();
        },
      );
      await app.signInToMutex();
      await largeText(page);
      const more = app.band("Mutex").locator(".lib-more .btn");
      await expect(more).toBeVisible();
      await toTheEnd(page);
      answer();
      await expect(more).toBeHidden();
      await lastRowShows(page);
    },
  );
}

// One page has no "Load more": in a low window the room of the line alone hides every row.
test("the last row of a library of one page shows when the line goes, in large text", async ({ app, page, cadenza }) => {
  await page.setViewportSize({ width: 390, height: 500 });
  // News reaches a page that listens.
  const listens = page.waitForResponse((r) => new URL(r.url()).pathname.endsWith("/events/stream"));
  await app.gotoLibrary();
  await largeText(page);
  await expect(app.row(/Checkout redesign/).first()).toBeVisible();
  await listens;
  const line = page.locator(".lib-offline");
  const back = await takeAway(page, cadenza.server.url);
  await postNew(cadenza.owner.client);
  await expect(line).toBeVisible();
  await toTheEnd(page);
  await expect(page.locator(".lib-more")).toHaveCount(0);
  const hidden = () =>
    page.evaluate(
      () =>
        [...document.querySelectorAll(".lrow")].at(-1)!.getBoundingClientRect().bottom -
        document.querySelector(".lib-top")!.getBoundingClientRect().bottom,
    );
  expect(await hidden()).toBeLessThanOrEqual(0);
  await back();
  await tryAgain(page);
  await expect(line).toBeHidden();
  await lastRowShows(page);
});

// The room kept free at the window's edges is what stops a row under the header, the line or a note in the corner.
test("what scrolls into view stays clear of the header and the line in every text size", async ({ app, page, cadenza }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  // News reaches a page that listens.
  const listens = page.waitForResponse((r) => new URL(r.url()).pathname.endsWith("/events/stream"));
  await app.gotoLibrary();
  await expect(app.row(/Checkout redesign/).first()).toBeVisible();
  await listens;
  /** The room at the top and at the bottom, for a text size: in letters' heights. WebKit applies a :has rule some frames late. */
  const room = (size: string) =>
    page.evaluate((s) => {
      document.documentElement.style.setProperty("font-size", s, "important");
      const { fontSize, scrollPaddingTop, scrollPaddingBottom } = getComputedStyle(document.documentElement);
      return [scrollPaddingTop, scrollPaddingBottom].map((px) => parseFloat(px) / parseFloat(fontSize));
    }, size);
  // A note in the corner, whichever it is.
  await page.evaluate(() => document.body.append(Object.assign(document.createElement("div"), { className: "corner-note" })));
  for (const size of ["14px", "16px", "18px", "32px"]) await expect.poll(() => room(size), `note, ${size}`).toEqual([4, 12]);
  await page.evaluate(() => document.querySelector("body > .corner-note")!.remove());
  await takeAway(page, cadenza.server.url);
  await postNew(cadenza.owner.client);
  await expect(page.locator(".lib-offline")).toBeVisible();
  for (const size of ["14px", "16px", "18px"]) await expect.poll(() => room(size), `line, ${size}`).toEqual([4, 5]);
  // There the line stands higher, above the place of the button for news.
  await expect.poll(() => room("32px")).toEqual([4, 9]);
});

for (const size of sizes) {
  test(`the line's words start where the titles of the rows start at ${size.width}`, async ({ app, page, cadenza }) => {
    await page.setViewportSize(size);
    await app.gotoLibrary();
    await expect(page.locator(".lrow .ttl").first()).toBeVisible();
    const line = page.locator(".lib-offline");
    // The page hears of what is new from here on.
    const listens = async () => {
      await postNew(cadenza.owner.client);
      await expect(page.locator(".newpill")).toBeVisible();
    };
    await listens();
    const back = await takeAway(page, cadenza.server.url);
    await postNew(cadenza.owner.client);
    await expect(line).toBeVisible();
    expect(await firstLetter(line)).toBeCloseTo(await firstLetter(page.locator(".lrow .ttl").first()), 0);
    await back();
    if (size.width < 800) return;
    await app.open("a1");
    await expect(page.locator(".side-list .lrow .ttl").first()).toBeVisible();
    await listens();
    await takeAway(page, cadenza.server.url);
    await postNew(cadenza.owner.client);
    await expect(line).toBeVisible();
    expect(await firstLetter(line)).toBeCloseTo(await firstLetter(page.locator(".side-list .lrow .ttl").first()), 0);
  });

  test(`the line and the button for news never lie on each other, also in large text, at ${size.width}`, async ({ app, page, cadenza }) => {
    await page.setViewportSize(size);
    await app.gotoLibrary();
    await expect(app.row(/Checkout redesign/).first()).toBeVisible();
    await postNew(cadenza.owner.client);
    const news = page.getByRole("button", { name: /^\d+ new artifacts?\. Show/ });
    await expect(news).toBeVisible();
    const line = page.locator(".lib-offline");
    for (const text of ["16px", "32px"]) {
      await page.evaluate((px) => document.documentElement.style.setProperty("font-size", px, "important"), text);
      const stood = await news.boundingBox();
      const back = await takeAway(page, cadenza.server.url);
      await postNew(cadenza.owner.client);
      await expect(line).toBeInViewport({ ratio: 1 });
      const [show, says] = [(await news.boundingBox())!, (await line.boundingBox())!];
      expect(show).toEqual(stood);
      expect(show.y + show.height <= says.y || says.y + says.height <= show.y, text).toBe(true);
      await toTheEnd(page);
      expect((await line.boundingBox())!.y - (await listEnd(page)), text).toBeGreaterThanOrEqual(15);
      await back();
      await press(page, line.getByRole("button", { name: "Try again" }));
      await expect(line).toBeHidden();
      await page.evaluate(() => window.scrollTo(0, 0));
    }
  });

  sourcesTest(`rows stay where they are when one of two servers goes and comes back at ${size.width}`, async ({ app, page, cadenza }) => {
    await page.setViewportSize(size);
    await app.signInToMutex();
    await expect(app.row(/Nightly build is red/, app.band("Mutex"))).toBeVisible();
    for (const [name, url, client] of [
      ["Mutex", cadenza.mutex!.server.url, cadenza.mutex!.client],
      ["Home", cadenza.server.url, cadenza.owner.client],
    ] as const) {
      // Its heading in the middle of the window, where nothing has to scroll to press what comes there.
      await app
        .band(name)
        .locator("h2")
        .first()
        .evaluate((h) => h.scrollIntoView({ block: "center" }));
      await standsStill(page);
      await settled(page);
      const before = await places(page);
      const back = await takeAway(page, url);
      await postNew(client);
      // Mutex is only asked now and then; a browser that says it is online again asks at once.
      await page.evaluate(() => window.dispatchEvent(new Event("online")));
      await expect(app.band(name)).toContainText("can't reach it");
      expect(await places(page)).toEqual(before);
      await back();
      await press(page, app.band(name).getByRole("button", { name: `Try again: ${name}` }));
      await expect(app.band(name)).toContainText("Online");
      expect(await places(page)).toEqual(before);
    }
  });

  sourcesTest(`a source that another follows keeps no room where "Load more" was at ${size.width}`, async ({ app, page, cadenza }) => {
    await postMany(cadenza.owner.client);
    await page.setViewportSize(size);
    await app.signInToMutex();
    const next = app.band("Mutex");
    await expect(app.row(/Nightly build is red/, next)).toBeVisible();
    // Its last page comes as its end comes near.
    await next.evaluate((band) => band.scrollIntoView({ block: "center" }));
    const was = app.band("Home").locator(".lib-more.gone");
    await expect(was).toBeAttached();
    expect(await was.evaluate((room) => room.getBoundingClientRect().height)).toBe(0);
  });
}

test("in the sidebar no row moves when the line goes and the button for news comes", async ({ app, page, cadenza }) => {
  await app.open("a1");
  const list = page.locator(".side-list");
  await expect(list.locator(".lrow").first()).toBeVisible();
  await settled(page);
  await list.evaluate((el) => el.scrollTo({ top: 0, behavior: "instant" }));
  const before = await places(page);
  const back = await takeAway(page, cadenza.server.url);
  await postNew(cadenza.owner.client);
  const line = list.locator(".lib-offline");
  await expect(line).toBeInViewport({ ratio: 1 });
  await back();
  await press(page, line.getByRole("button", { name: "Try again" }));
  const news = list.getByRole("button", { name: /^\d+ new artifacts?\. Show/ });
  await expect(news).toBeVisible();
  await expect(line).toBeHidden();
  expect(await places(page)).toEqual(before);
  // It stands beside the first heading, over none of its words.
  const words = () =>
    list
      .locator("h2")
      .first()
      .evaluate((h) => {
        const range = document.createRange();
        range.selectNodeContents(h);
        return range.getBoundingClientRect().right;
      });
  for (const text of ["15px", "32px"]) {
    await page.evaluate((px) => document.documentElement.style.setProperty("font-size", px, "important"), text);
    expect((await news.boundingBox())!.x, text).toBeGreaterThan(await words());
  }
});

test("in the sidebar the last row shows when all below it goes, in large text", async ({ app, page, cadenza }) => {
  await postMany(cadenza.owner.client);
  const nextPage = (url: URL) => url.pathname.endsWith("/library") && url.searchParams.has("cursor");
  await page.route(nextPage, (r) => r.abort());
  await app.open("a1");
  await largeText(page);
  const list = page.locator(".side-list");
  await expect(list.locator(".lib-more .btn")).toBeAttached();
  const toItsEnd = () => list.evaluate((el) => el.scrollTo({ top: el.scrollHeight, behavior: "instant" }));
  await toItsEnd();
  await expect(list.locator(".lib-offline")).toBeVisible();
  await toItsEnd();
  await page.unroute(nextPage);
  await tryAgain(page);
  await expect(list.locator(".lib-more.gone")).toBeAttached();
  await expect(list.locator(".lib-offline")).toBeHidden();
  await expect(list.locator(".lrow").last()).toBeInViewport({ ratio: 0.9 });
});

// A row of the sidebar has less room below its words than one of the page.
test("in the sidebar the list stays while the last row can still be read, in large text", async ({ app, page, cadenza }) => {
  await app.open("a1");
  const list = page.locator(".side-list");
  await expect(list.locator(".lrow").first()).toBeVisible();
  // So low that the room of the line alone can fill it.
  await page.setViewportSize({ width: 1280, height: 560 });
  await largeText(page);
  await settled(page);
  const back = await takeAway(page, cadenza.server.url);
  await postNew(cadenza.owner.client);
  await expect(list.locator(".lib-offline")).toBeVisible();
  /** How much of the last row is below the list's upper edge. */
  const shows = () =>
    list.evaluate((el) => [...el.querySelectorAll(".lrow")].at(-1)!.getBoundingClientRect().bottom - el.getBoundingClientRect().top);
  // Half of its last line, and the room below that.
  await list.evaluate((el, part) => el.scrollBy({ top: part - 30, behavior: "instant" }), await shows());
  const before = await shows();
  expect(Math.abs(before - 30), `${before}`).toBeLessThan(2);
  await back();
  await tryAgain(page);
  await expect(list.locator(".lib-offline")).toBeHidden();
  expect(await shows()).toBeCloseTo(before, 0);
});

test("in the sidebar the line ends the list: no row shows in part beside it, and none moves", async ({ app, page, cadenza }) => {
  await app.open("a1");
  const list = page.locator(".side-list");
  await expect(list.locator(".lrow").first()).toBeVisible();
  await settled(page);
  // It opens where the open artifact is.
  await list.evaluate((el) => el.scrollTo({ top: 0, behavior: "instant" }));
  const before = await places(page);
  const back = await takeAway(page, cadenza.server.url);
  await postNew(cadenza.owner.client);
  const line = list.locator(".lib-offline");
  await expect(line).toBeInViewport({ ratio: 1 });
  expect(await places(page)).toEqual(before);
  /** Rows of which some shows and some doesn't, at the line's end of the list. */
  const parts = () =>
    list.locator(".lrow").evaluateAll((rows) => {
      const foot = document.querySelector(".side-list .lib-foot")!.getBoundingClientRect();
      return rows
        .filter((r) => {
          const box = r.getBoundingClientRect();
          return box.top < foot.top - 1 && box.bottom > foot.top + 1;
        })
        .map((r) => r.textContent);
    });
  for (const top of [0, 10, 40, 70, 100, 1e6]) {
    await list.evaluate((el, to) => el.scrollTo(0, to), top);
    await expect.poll(parts, `scrolled by ${top}`).toEqual([]);
  }
  expect((await line.boundingBox())!.y - (await listEnd(page))).toBeGreaterThanOrEqual(15);
  const end = await places(page);
  await back();
  await press(page, line.getByRole("button", { name: "Try again" }));
  await expect(line).toBeHidden();
  expect(await places(page)).toEqual(end);
});

for (const theme of ["light", "dark"] as const) {
  test(`in the sidebar no row can be pressed below the line, also beside the button for news, in ${theme}`, async ({
    app,
    page,
    cadenza,
  }) => {
    await page.emulateMedia({ colorScheme: theme });
    await app.open("a1");
    const list = page.locator(".side-list");
    await expect(list.locator(".lrow").first()).toBeVisible();
    await postNew(cadenza.owner.client);
    await expect(list.getByRole("button", { name: /^\d+ new artifacts?\. Show/ })).toBeVisible();
    await takeAway(page, cadenza.server.url);
    await postNew(cadenza.owner.client);
    await expect(list.locator(".lib-offline")).toBeVisible();
    const { pathname } = new URL(page.url());
    for (const text of ["15px", "30px"]) {
      await page.evaluate((px) => document.documentElement.style.setProperty("font-size", px, "important"), text);
      // A row lies where the presses go.
      await list.evaluate((el) => {
        const row = [...el.querySelectorAll(".lrow:not([data-current])")].find((r) => r.getBoundingClientRect().bottom > innerHeight - 4)!;
        el.scrollBy({ top: row.getBoundingClientRect().bottom - innerHeight - 4, behavior: "instant" });
      });
      const [box, high] = [(await list.boundingBox())!, page.viewportSize()!.height];
      for (let up = 1; up <= parseInt(text); up += 3) {
        await page.mouse.click(box.x + box.width / 3, high - up);
        expect(new URL(page.url()).pathname, `${up} px above the end, text ${text}`).toBe(pathname);
      }
      // The line's own ground ends the sidebar, with 0.5rem of it below the message.
      const [ground, says] = [(await list.locator(".lib-foot").boundingBox())!, (await list.locator(".lib-offline").boundingBox())!];
      expect(ground.y + ground.height).toBeCloseTo(high, 0);
      expect(high - says.y - says.height).toBeCloseTo(parseInt(text) / 2, 0);
    }
  });
}
