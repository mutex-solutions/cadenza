import { readFile } from "node:fs/promises";
import { uploadFiles } from "@cadenza/app-transport";
import type { Page } from "@playwright/test";
import { App } from "../src/app.ts";
import { makeCanvas, newVersion } from "../src/canvas.ts";
import { expect, guideCase, guideGap, sourcesTest, type Cadenza } from "../src/fixtures.ts";

// Requests must reach page.route, not the service worker, which has a page's files from the first visit.
sourcesTest.use({ serviceWorkers: "block" });

// Test guide group "Sources and copies". Cases with two sources sign in to
// Mutex, a second server; the one-source and filter cases run on Home alone.

guideCase(
  "src-bands",
  "Source bands",
  ["library", "sources"],
  async ({ app, page }) => {
    await app.signInToMutex();
    const mutex = app.band("Mutex");
    const nightly = app.row(/Nightly build is red/, mutex);
    await expect(app.band("Home").getByRole("link", { name: /Checkout redesign/ })).toBeVisible();
    await expect(nightly).toBeVisible();
    await expect(mutex).toContainText(/Public · \d+ needs? you/);
    const fold = mutex.getByRole("button", { name: "Mutex", exact: true });
    await fold.click();
    await page.reload();
    await expect(fold).toHaveAttribute("aria-expanded", "false");
    await expect(nightly).toBeHidden();
    await expect(app.band("Home").getByRole("link", { name: /Checkout redesign/ })).toBeVisible();
    await fold.click();
    await expect(nightly).toBeVisible();
  },
  sourcesTest,
);

guideCase("src-one", "One source, nothing changes", ["library", "artifact"], async ({ app }) => {
  await app.gotoLibrary();
  await expect(app.heading("Home")).toBeHidden();
  await app.open("a1");
  await expect(app.crumbs).not.toContainText("Home");
  await app.moreMenu("Agent access");
  // No "Agents on Home" subtitle; "Agents on one CLI" is a choice, not a source.
  await expect(app.dialog("Agent access")).not.toContainText(/Agents on (?!one CLI)/);
});

guideCase("src-filter", "One filter line", ["library"], async ({ app, page }) => {
  for (const width of [1280, 884, 360]) {
    await page.setViewportSize({ width, height: 900 });
    await app.gotoLibrary();
    await expect(app.filter).toBeVisible();
    await page.keyboard.press("f");
    // pickFilter's click would close a menu still opening.
    await expect(app.menu).toBeVisible();
    await app.pickFilter("Yours");
    await app.pickFilter("vm0");
    await page.keyboard.press("Escape");
    await expect(app.filter).toHaveAccessibleName(/Filter, 2 set/);
    await expect(app.resultLine.getByRole("button", { name: "Remove vm0" })).toBeVisible();
    const line = (await app.filter.locator("..").boundingBox())!;
    expect(line.height).toBeLessThan(60);
    await app.resultLine.getByRole("button", { name: "Remove vm0" }).click();
    await expect(app.resultLine).not.toContainText("vm0");
    await app.resultLine.getByRole("button", { name: "Clear" }).click();
  }
});

guideCase("src-filter-phone", "Filter on the phone", ["library", "phone"], async ({ app, page }) => {
  await page.setViewportSize({ width: 412, height: 915 });
  await app.gotoLibrary();
  await app.filter.click();
  await app.pickFilter("Yours");
  // A sheet across the bottom of the screen, not a dropdown under its button.
  const sheet = (await app.menu.boundingBox())!;
  expect(sheet.width).toBeGreaterThan(400);
  expect(sheet.y + sheet.height).toBeGreaterThan(900);
  await page.keyboard.press("Escape");
  await expect(app.resultLine).toContainText("Yours");
  const line = (await page.getByRole("group", { name: "Filter" }).boundingBox())!;
  expect(line.height).toBeLessThan(60);
});

guideCase("src-empty", "Empty results say why", ["library"], async ({ app, page }) => {
  await app.gotoLibrary();
  await app.pickFilter("Yours");
  await app.pickFilter("macbook");
  await page.keyboard.press("Escape");
  await expect(app.library).toContainText("Nothing found.Try another filter.");
  await expect(app.resultLine.getByRole("button", { name: "Clear" })).toBeVisible();
  await app.resultLine.getByRole("button", { name: "Clear" }).click();
});

guideCase(
  "src-path",
  "Source in the path",
  ["library", "artifact", "sources"],
  async ({ app, page, cadenza }) => {
    await app.signInToMutex();
    await app.openOnMutex(cadenza.mutex!.nightly);
    await page.keyboard.press("Shift+L");
    await expect(app.crumbs).toHaveText(/^Library\s*›\s*Mutex\s*›\s*build-1\s*›\s*infra\s*›\s*Nightly build is red$/);
    await app.crumbs.getByRole("button", { name: "Mutex" }).click();
    await expect(app.heading(/^Library/)).toBeVisible();
    await expect(app.band("Mutex")).toBeVisible();
    await expect(app.band("Home")).toBeHidden();
  },
  sourcesTest,
);

guideCase(
  "src-copy",
  "Save a copy across sources",
  ["artifact", "sources"],
  async ({ app, page, cadenza }) => {
    const { client } = cadenza.mutex!;
    const original = await makeCanvas(client, "Onboarding flow v2", "# Onboarding\n\nThree steps.");
    await app.signInToMutex();
    await app.saveCopyFromMutex(original);
    await expect(app.crumbs).toContainText("Onboarding flow v2");
    expect(new URL(page.url()).pathname).toMatch(/^\/a\//);
    await expect(app.artifact).toContainText("Copy from Mutex · v1");
    await newVersion(client, original);
    await page.reload();
    await expect(app.artifact).toContainText("Copy from Mutex · v1, original now v2");
    await app.artifact.getByRole("button", { name: "Open original" }).click();
    await expect(page).toHaveURL(app.mutexPath(original));
  },
  sourcesTest,
);

guideCase(
  "src-copy-gone",
  "Original goes away",
  ["artifact", "sources"],
  async ({ app, page, cadenza }) => {
    const { client } = cadenza.mutex!;
    const original = await makeCanvas(client, "Launch checklist", "# Launch\n\n- [ ] First step");
    await app.signInToMutex();
    await app.saveCopyFromMutex(original);
    await expect(app.artifact).toContainText("Copy from Mutex · v1");
    await client.call("artifact-delete", { params: { id: original } });
    await page.reload();
    await expect(app.artifact).toContainText("original no longer available");
    await expect(app.artifact.getByRole("heading", { name: "Launch", exact: true })).toBeVisible();
    await app.gotoLibrary();
    await expect(app.row(/Launch checklist/, app.band("Home"))).toBeVisible();
    await expect(app.row(/Nightly build is red/, app.band("Mutex"))).toBeVisible();
    await expect(app.row(/Launch checklist/, app.band("Mutex"))).toBeHidden();
  },
  sourcesTest,
);

guideCase("src-import-dup", "Opening a file you already have", ["library", "files"], async ({ app, page }) => {
  await app.open("a1");
  await app.moreMenu("Export as a file");
  const download = page.waitForEvent("download");
  await app.dialog().getByRole("button", { name: "Save file" }).click();
  const saved = await download;
  // The browser keeps a download under a name of its own; the picker needs the one it was saved as.
  const file = { name: saved.suggestedFilename(), mimeType: "application/octet-stream", buffer: await readFile(await saved.path()) };
  await app.gotoLibrary();
  await app.add("Open a .cadenza file");
  const chooser = page.waitForEvent("filechooser");
  await app.dialog("Open a .cadenza file").getByText("Choose a file").click();
  await (await chooser).setFiles(file);
  await expect(page.getByText(/You already have this: Checkout redesign/)).toBeVisible();
  await expect(app.button("Add anyway")).toBeVisible();
});

guideCase(
  "src-agent-cross",
  "Agents don’t cross sources",
  ["artifact", "sources"],
  async ({ app }) => {
    await app.signInToMutex();
    await app.row(/Hiring plan/, app.band("Mutex")).click();
    await app.moreMenu("Agent access");
    const dialog = app.dialog("Agent access");
    await expect(dialog).toContainText("Agents on Mutex");
    // Only the CLIs paired there can be picked, never Home's vm0 or macbook.
    await app.choose(dialog.getByRole("radio", { name: /^Agents on one CLI/ }));
    await expect(dialog.getByRole("combobox", { name: "Machine" }).getByRole("option")).toHaveText(["build-1"]);
    await app.choose(dialog.getByRole("radio", { name: /^Follow my access level/ }));
  },
  sourcesTest,
);

guideCase(
  "src-signout",
  "A source signed out",
  ["library", "settings", "sources"],
  async ({ app, page }) => {
    await app.signInToMutex();
    const mutex = app.band("Mutex");
    const total = page.getByRole("heading", { level: 1, name: /^Library/ });
    const count = async () => Number(/\d+/.exec((await total.textContent()) ?? "")?.[0]);
    await expect(app.row(/Nightly build is red/, mutex)).toBeVisible();
    const both = await count();
    await app.settings("web-sources");
    await app.button(/^Mutex/).click();
    await app.dialog("Mutex").getByRole("button", { name: "Sign out" }).click();
    await expect(app.toast("Signed out of Mutex")).toBeVisible();
    await app.gotoLibrary();
    await expect(mutex).toContainText("Signed out");
    await expect(mutex.getByRole("link")).toHaveCount(0);
    await expect.poll(count).toBeLessThan(both);
    await mutex.getByRole("button", { name: "Sign in" }).click();
    await app.confirmMutex();
    await expect(app.row(/Nightly build is red/, mutex)).toBeVisible();
    await expect.poll(count).toBe(both);
  },
  sourcesTest,
);

guideCase(
  "src-share",
  "Share says where",
  ["artifact", "canvas", "sources"],
  async ({ app }) => {
    await app.signInToMutex();
    await app.row(/Hiring plan/, app.band("Mutex")).click();
    await app.moreMenu("Share");
    await app.share.getByRole("radio", { name: "Send a copy" }).click();
    await expect(app.share.getByText("From Mutex.", { exact: true })).toBeVisible();
    await app.open("u1");
    await app.moreMenu("Share");
    await app.share.getByRole("radio", { name: "Send a copy" }).click();
    // Home is Local with no server connected to send through: it says so, by its name, instead of "From Home.".
    await expect(app.share.getByText(/^Home is for one person: you\. /)).toBeVisible();
  },
  sourcesTest,
);

guideCase(
  "src-settings",
  "Settings → Sources",
  ["settings", "sources"],
  async ({ app, cadenza }) => {
    await app.signInToMutex();
    await app.settings("web-sources");
    await app.button(/^Mutex/).click();
    const dialog = app.dialog("Mutex");
    await expect(dialog).toContainText("Signed in");
    await expect(dialog).toContainText("build-1");
    const name = dialog.getByRole("textbox", { name: "Name" });
    await name.fill("Home");
    await dialog.getByRole("button", { name: "Rename" }).click();
    await expect(dialog).toContainText("Another source is already called Home");
    await name.fill("Mutex HQ");
    await dialog.getByRole("button", { name: "Rename" }).click();
    await expect(app.toast("Renamed to Mutex HQ")).toBeVisible();
    await app.gotoLibrary();
    await expect(app.row(/Nightly build is red/, app.band("Mutex HQ"))).toBeVisible();
    await app.openOnMutex(cadenza.mutex!.nightly);
    await expect(app.crumbs).toContainText("Mutex HQ");
  },
  sourcesTest,
);

guideGap(
  "src-settings",
  "Copies you sent, per source",
  "A source's page in Settings lists its sign-in and CLIs, not the copies you sent there",
);

guideCase(
  "src-notify",
  "Messages name the source",
  ["library", "sources"],
  async ({ app, cadenza }) => {
    await app.signInToMutex();
    await expect(app.row(/Nightly build is red/, app.band("Mutex"))).toBeVisible();
    await cadenza.mutex!.needsYou("Deploy is waiting");
    await expect(app.toast(/^\d+ needs? you on Mutex$/)).toBeVisible({ timeout: 15_000 });
    await app.showNew();
    await expect(app.row(/Deploy is waiting/, app.band("Mutex"))).toBeVisible();
  },
  sourcesTest,
);

guideCase(
  "src-address",
  "Addresses",
  ["artifact", "sources"],
  async ({ app, page, cadenza }) => {
    await app.signInToMutex();
    await app.row(/Nightly build is red/, app.band("Mutex")).click();
    await expect(page).toHaveURL(app.mutexPath(cadenza.mutex!.nightly));
    await app.gotoLibrary();
    await app.row(/Checkout redesign/, app.band("Home")).click();
    await expect(page).toHaveURL(`/a/${app.id("a1")}`);
  },
  sourcesTest,
);

sourcesTest("pictures load from an added server and where its files are, and from nowhere else", async ({ app, page, cadenza }) => {
  const { client, server } = cadenza.mutex!;
  const png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==";
  const files = await uploadFiles(client, [{ data: new Blob([Buffer.from(png, "base64")]), name: "shot.png", type: "image/png" }]);
  const body = "![a shot](shot.png)\n\n![outside](https://outside.test/pixel.png)";
  const draft = await client.call("draft-save", { body: { title: "With pictures", body, files } });
  const id = (await client.call("draft-publish", { params: { id: draft.id } })).artifact_id;
  const outside: string[] = [];
  await page.route("https://outside.test/**", (route) => {
    outside.push(route.request().url());
    return route.abort();
  });
  const shot = app.artifact.getByRole("button", { name: "Open picture: a shot" });
  // Asked again through a reload: the page loads once more when it learns a new address.
  const drawn = () => expect(shot).toHaveJSProperty("naturalWidth", 1);

  await app.signInToMutex();
  await app.openOnMutex(id);
  await drawn();

  // The same files at another address, as object storage gives them. The server doesn't name it: nothing is loaded there.
  const elsewhere = server.url.replace("//localhost:", "//127.0.0.1:");
  const there: string[] = [];
  page.on("request", (r) => void (r.url().startsWith(elsewhere) && there.push(r.url())));
  await page.route(`${server.url}/api/v1/files/**`, async (route) => {
    const res = await route.fetch();
    const link = (await res.json()) as { url: string };
    await route.fulfill({ response: res, json: { ...link, url: link.url.replace(server.url, elsewhere) } });
  });
  // Before the app refuses the link, it asks the server once more where its files are.
  let linked = false;
  const judged = page.waitForResponse((r) => {
    linked ||= r.url().startsWith(`${server.url}/api/v1/files/`);
    return linked && r.url() === `${server.url}/api/v1/version`;
  });
  await page.reload();
  await (await judged).finished();
  // An app that took the link would load again now, to let the page show pictures from there.
  await page.evaluate(() => new Promise((ok) => requestAnimationFrame(() => requestAnimationFrame(ok)))).catch(() => undefined);
  const allowed = (await page.context().cookies(cadenza.server.url))
    .filter((c) => c.name.startsWith("cadenza_sources"))
    .map((c) => c.value);
  expect(allowed).toEqual([server.url]);
  await expect(shot).toHaveJSProperty("naturalWidth", 0);
  await expect(shot).not.toHaveAttribute("src");
  expect(there).toEqual([]);

  // Named, as a server with object storage does by itself, it is where the picture comes from.
  await page.route(`${server.url}/api/v1/version`, async (route) => {
    const res = await route.fetch();
    const said = (await res.json()) as { links_at: { files: string[]; pages: string[] } };
    await route.fulfill({ response: res, json: { ...said, links_at: { ...said.links_at, files: [elsewhere] } } });
  });
  await page.reload();
  await drawn();
  await expect(shot).toHaveAttribute("src", new RegExp(`^${elsewhere}/`));
  expect(outside).toEqual([]);
});

// What talks to other servers loads apart from the app's first file (features/sources/sources.ts).
const REGISTRY = "**/assets/registry-*.js";

/**
 * Signs in to Mutex on a page beside the test's own, which then has none of the app's files yet: WebKit gives a page
 * what it has in memory without a request that a test could hold.
 */
async function signInBeside(page: Page, cadenza: Cadenza): Promise<void> {
  await new App(await page.context().newPage(), cadenza).signInToMutex();
}

sourcesTest.describe("what other servers need", () => {
  sourcesTest("the library waits for what talks to the other servers in this browser", async ({ app, page, cadenza }) => {
    await signInBeside(page, cadenza);
    let arrive = () => {};
    const held = new Promise<void>((ok) => (arrive = ok));
    await page.route(REGISTRY, async (r) => {
      await held;
      await r.continue();
    });
    const asked = page.waitForRequest(REGISTRY);
    const known = page.waitForResponse("**/api/v1/version");
    await page.goto("/", { waitUntil: "commit" });
    await Promise.all([asked, known]);
    // The page says it, and the other server's part too once this server has answered.
    await expect(page.getByText("Loading…").first()).toBeVisible();
    await expect(page.locator(".lrow")).toHaveCount(0);
    arrive();
    await expect(app.row(/Nightly build is red/, app.band("Mutex"))).toBeVisible();
  });

  sourcesTest("what shows the other servers loads with the page, before this server has answered anything", async ({ app, page }) => {
    await app.signInToMutex();
    let answer = () => {};
    const held = new Promise<void>((ok) => (answer = ok));
    await page.route("**/api/v1/version", async (r) => {
      await held;
      await r.continue();
    });
    const parts = ["registry", "SourceList", "SourceBands"].map((name) =>
      page.waitForResponse(`**/assets/${name}-*.js`, { timeout: 5_000 }),
    );
    await page.reload({ waitUntil: "commit" });
    await Promise.all(parts);
    answer();
    await expect(app.row(/Nightly build is red/, app.band("Mutex"))).toBeVisible();
  });

  sourcesTest("a page from before an update, which took that file away, reloads once and shows them", async ({ app, page, cadenza }) => {
    await signInBeside(page, cadenza);
    let loads = 0;
    page.on("request", (r) => {
      if (r.isNavigationRequest() && r.frame() === page.mainFrame()) loads++;
    });
    await page.route(REGISTRY, (r) => (loads > 1 ? r.continue() : r.fulfill({ status: 404 })));
    // What the page asks for to learn whether the server has another build; its own reload gets the real page.
    await page.route(`${cadenza.server.url}/`, async (r) => {
      if (r.request().isNavigationRequest()) return r.continue();
      const res = await r.fetch();
      await r.fulfill({ response: res, body: (await res.text()).replace(/assets\/index-[^"]+\.js/, "assets/index-next.js") });
    });
    await page.goto("/");
    await expect(app.row(/Nightly build is red/, app.band("Mutex"))).toBeVisible();
    expect(loads).toBe(2);
  });
});
