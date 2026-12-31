// More pictures at once than a note or an upload can have: the first go in, the others are named in one sentence, and the note is
// saved, however they come.
import { uploadFiles, type Client } from "@cadenza/app-transport";
import type { Locator, Page } from "@playwright/test";
import { canvasText, expectSaved, makeCanvas, notSaved, replaceCanvas, writeCanvas } from "../src/canvas.ts";
import { emptyTest as test, expect } from "../src/fixtures.ts";
import { greyPng } from "../src/png.ts";

// Draft saves must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });

const picture = (n: number) => ({ name: `p${n}.png`, mimeType: "image/png", buffer: greyPng(8 + n, 8) });
const pictures = (count: number, from = 1) => Array.from({ length: count }, (_, i) => picture(from + i));

const stems = (names: string[]) => names.map((n) => n.replace(/\.\w+$/, ""));
const upTo = (count: number) => stems(pictures(count).map((p) => p.name));

/** Begins a note, and gives what the server has of it. Its address changes with its first version, its draft stays. */
async function start(page: Page, client: Client) {
  await page.goto("/new");
  await writeCanvas(page, "Trip\n\nfirst words\n\n");
  await expect.poll(() => page.url()).toContain("/new/");
  const params = { id: page.url().split("/").pop() ?? "" };
  return () => client.call("draft", { params });
}
type Draft = Awaited<ReturnType<typeof start>>;

/** The note has just these pictures, attached and in its text, with the words before them, and says that it is saved. */
async function expectPictures(page: Page, draft: Draft, count: number) {
  await expect.poll(async () => stems((await draft()).files.map((f) => f.name)), { timeout: 20_000 }).toEqual(upTo(count));
  await expectSaved(page);
  const { title, body } = await draft();
  expect(`${title}\n${body}`).toContain("Trip\n\nfirst words");
  expect(stems([...body.matchAll(/!\[[^\]]*\]\(([^)]+)\)/g)].map((m) => m[1] ?? ""))).toEqual(upTo(count));
  await expect(notSaved(page)).toHaveCount(0);
  // Drawn, and not left as its markup.
  await expect(canvasText(page).getByText("](p")).toHaveCount(0);
}

/** Gives the page pictures as the browser does for a paste or a drop. */
const give = (page: Page, how: "paste" | "drop", files: ReturnType<typeof pictures>) =>
  canvasText(page).evaluate(
    (box, [kind, all]) => {
      const data = new DataTransfer();
      const init = { bubbles: true, cancelable: true };
      const e =
        kind === "paste"
          ? new ClipboardEvent("paste", { ...init, clipboardData: data })
          : new DragEvent("drop", { ...init, dataTransfer: data });
      // Firefox gives a synthetic paste its own clipboard instead of the one passed in.
      const transfer = e instanceof ClipboardEvent ? e.clipboardData : e.dataTransfer;
      for (const { name, bytes } of all)
        transfer!.items.add(new File([Uint8Array.from(atob(bytes), (c) => c.charCodeAt(0))], name, { type: "image/png" }));
      box.dispatchEvent(e);
    },
    [how, files.map((f) => ({ name: f.name, bytes: f.buffer.toString("base64") }))] as const,
  );

for (const [count, says] of [
  [19, undefined],
  [20, undefined],
  [21, "p21.png wasn't added: you can attach up to 20 files."],
  [45, "p21.png, p22.png, p23.png, p24.png, p25.png and 20 more weren't added: you can attach up to 20 files."],
] as const) {
  test(`${count} pictures chosen for a library upload`, async ({ page }) => {
    await page.goto("/");
    await page.getByRole("button", { name: "Not now", exact: true }).click();
    await page.getByRole("button", { name: "Add a note or files" }).first().click();
    const chooser = page.waitForEvent("filechooser");
    await page.getByRole("menuitem", { name: "Upload files" }).click();
    await (await chooser).setFiles(pictures(count));
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("listitem")).toHaveCount(Math.min(count, 20));
    if (says) await expect(dialog.getByRole("alert")).toHaveText(says);
    else await expect(dialog.getByRole("alert")).toHaveCount(0);
    const sent = page.waitForRequest((r) => r.url().endsWith("/artifacts/uploads"));
    await dialog.getByRole("button", { name: "Done" }).click();
    await expect(page).toHaveURL(/\/a\/t_/);
    const { files } = (await sent).postDataJSON() as { files: { name: string }[] };
    expect(stems(files.map((f) => f.name))).toEqual(upTo(Math.min(count, 20)));
  });

  test(`${count} pictures chosen for a new note`, async ({ cadenza, page }) => {
    const draft = await start(page, cadenza.owner.client);
    await page.getByLabel("Choose pictures").setInputFiles(pictures(count));
    await expectPictures(page, draft, Math.min(count, 20));
    if (says) await expect(page.getByRole("alert")).toHaveText(says);
    else await expect(page.getByRole("alert")).toHaveCount(0);
    await page.reload();
    await expect(canvasText(page)).toContainText("first words");
    await expectPictures(page, draft, Math.min(count, 20));
  });
}

for (const how of ["choosing", "paste", "drop"] as const) {
  test(`15 pictures there and 10 new, ${how}: 5 go in`, async ({ cadenza, page }) => {
    const draft = await start(page, cadenza.owner.client);
    await page.getByLabel("Choose pictures").setInputFiles(pictures(15));
    await expectPictures(page, draft, 15);
    if (how === "choosing") await page.getByLabel("Choose pictures").setInputFiles(pictures(10, 16));
    else await give(page, how, pictures(10, 16));
    await expect(page.getByRole("alert")).toHaveText(
      "p21.png, p22.png, p23.png, p24.png and p25.png weren't added: you can attach up to 20 files.",
    );
    await expectPictures(page, draft, 20);
  });
}

test("a note this browser kept with 23 pictures is saved when it is opened again, with every word", async ({ cadenza, page }) => {
  const draft = await start(page, cadenza.owner.client);
  // As an earlier version of the app left it: the server never took this text, and the browser has it.
  await page.route("**/api/v1/drafts", (r) => (r.request().method() === "POST" ? r.abort() : r.fallback()));
  await page.getByLabel("Choose pictures").setInputFiles(pictures(20));
  const kept = () => page.evaluate(() => Object.values(localStorage).filter((v) => v.includes("](p20.")).length);
  await expect.poll(kept).toBe(1);
  await page.addInitScript(() => {
    if (sessionStorage.getItem("stuck")) return;
    sessionStorage.setItem("stuck", "1");
    const [key, value] = Object.entries(localStorage).find(([, v]) => v.includes("](p20."))!;
    const entry = JSON.parse(value) as { kept: { text: { body: string; files: { name: string; sha256: string }[] } } };
    const { text } = entry.kept;
    const more = [21, 22, 23].map((n) => ({ ...text.files[0]!, name: `p${n}.png`, sha256: String(n).padStart(64, "0") }));
    text.files.push(...more);
    text.body += `${more.map((f) => `\n![Picture](${f.name})`).join("\n")}\n\nlast words`;
    localStorage.setItem(key, JSON.stringify(entry));
  });
  await page.unroute("**/api/v1/drafts");
  await page.reload();
  await expect(page.getByText("p21.png, p22.png and p23.png weren't added: you can attach up to 20 files.")).toBeVisible();
  await expectSaved(page);
  const { body, files } = await draft();
  expect(stems(files.map((f) => f.name))).toEqual(upTo(20));
  expect(body).toContain("first words");
  expect(body).toContain("last words");
  expect(body).toContain("![Picture](p23.png)");
});

test("two devices add pictures named alike while changing the same line", async ({ cadenza, page }, info) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Trip", "start\n\nend");
  const edit = `/a/${id}/edit`;
  await page.goto(edit);
  await expect(canvasText(page)).toContainText("start");
  // The files went up but the words and the list of attachments are still local.
  await page.route("**/api/v1/drafts", (r) => (r.request().method() === "POST" ? r.abort() : r.fallback()));
  await replaceCanvas(page, "Trip\n\nmine\n\nend\n\n");
  await page.getByLabel("Choose pictures").setInputFiles(pictures(10));
  const local = () =>
    page.evaluate(() => {
      const kept = Object.values(localStorage).find((v) => v.includes("](p10."));
      return kept ? (JSON.parse(kept).kept.text.files as { name: string; sha256: string }[]) : [];
    });
  await expect.poll(local).toHaveLength(10);
  const [first, ...rest] = await local();
  await page.goto("about:blank");
  await page.unroute("**/api/v1/drafts");
  const files = await uploadFiles(
    client,
    pictures(15, 11).map(({ name, buffer }, i) => ({
      name: i ? name : first!.name,
      data: new Blob([new Uint8Array(buffer)]),
      type: "image/png",
    })),
  );
  const remote = `![remote](${first!.name})`;
  const draft = await client.call("draft-save", { body: { artifact_id: id, title: "Trip", body: `${remote}\n\ntheirs\n\nend`, files } });
  await client.call("draft-publish", { params: { id: draft.id } });
  await page.goto(edit);
  const show = page.getByRole("button", { name: "Show version 2" });
  await expect(show).toBeVisible();
  await expectSaved(page);
  const { draft: current } = await client.call("thread-view", { params: { id } });
  const saved = await client.call("draft", { params: { id: current!.id } });
  const renamed = first!.name.replace("p1.", "p1-2.");
  expect(saved.files).toHaveLength(20);
  for (const { name, sha256 } of [...files, { name: renamed, sha256: first!.sha256 }, ...rest.slice(0, 4)]) {
    expect(saved.files).toContainEqual(expect.objectContaining({ name, sha256 }));
  }
  expect(saved.body).toContain(remote);
  expect(saved.body).toContain(`](${renamed})`);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.addStyleTag({ content: "html { font-size: 200% !important }" });
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    await expect(page.getByText(/Also changed on another device.*p6\..*p10\..*weren't added/)).toBeInViewport();
    await uncovered(show);
    await page.screenshot({ path: info.outputPath(`${colorScheme}.png`) });
  }
  // A further pick has no room. Its warning must not take away the other version.
  await page.getByLabel("Choose pictures").setInputFiles(pictures(1, 46));
  await expect(page.getByRole("alert")).toContainText("p46.png");
  await uncovered(page.getByRole("button", { name: "Show", exact: true }));
  await uncovered(show);
  await show.click();
  await expect(page.getByRole("button", { name: "Restore this version" })).toBeVisible();
});

/** Viewport intersection alone doesn't see a sticky toolbar in front of the words. */
async function uncovered(item: Locator) {
  await expect(item).toBeInViewport({ ratio: 1 });
  await expect
    .poll(() =>
      item.evaluate((el) => {
        const { left, top, width, height } = el.getBoundingClientRect();
        return [0.1, 0.5, 0.9].every((y) => el.contains(document.elementFromPoint(left + width / 2, top + height * y)));
      }),
    )
    .toBe(true);
}

test.describe("picture warning", () => {
  // The test must intercept the save itself, also once a service worker would control the page.
  test.use({ serviceWorkers: "block" });

  test("leaves the tools under the bar on a phone with large text", async ({ cadenza, page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.addInitScript(() => localStorage.setItem("cadenza.text-size", "l"));
    const draft = await start(page, cadenza.owner.client);
    await expect(page.locator("html")).toHaveCSS("font-size", "18px");
    await page.getByLabel("Choose pictures").setInputFiles(pictures(21));
    await expectPictures(page, draft, 20);
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(844);
    await uncovered(page.getByRole("button", { name: "Undo", exact: true }));
    await uncovered(page.getByRole("button", { name: "Find", exact: true }));
    await uncovered(page.getByText("Pictures · Not added"));
    await uncovered(page.getByRole("button", { name: "Show", exact: true }));
  });

  test("stays in view while writing, with its names a key away", async ({ cadenza, page }) => {
    // A phone 390 wide at 200 %: the browser's own size, which the page's width conditions count in, and not only the page's.
    const phone = { width: 195, height: 422 };
    await page.setViewportSize(phone);
    const draft = await start(page, cadenza.owner.client);
    await page.getByLabel("Choose pictures").setInputFiles(pictures(45));
    await expectPictures(page, draft, 20);
    const warning = page.locator(".cz-picture-warning, .cz-col > [role=alert]");
    await uncovered(warning);
    expect(await warning.evaluate((el) => el.clientHeight)).toBeLessThan(3 * 16);
    const show = page.getByRole("button", { name: "Show", exact: true });
    await uncovered(show);
    await page.evaluate(() => window.scrollTo(0, 0));
    await uncovered(warning);
    await page.keyboard.press("ControlOrMeta+End");
    // Let the editor finish moving to the end before typing on the last line.
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
    await uncovered(show);
    await page.keyboard.insertText("last words");
    await expect.poll(async () => (await draft()).body).toContain("last words");
    await expectSaved(page);
    await uncovered(show);
    // Check the text itself, not the line box whose leading can extend below the screen.
    const last = canvasText(page).getByText("last words", { exact: true });
    await expect
      .poll(() =>
        last.evaluate((el) => {
          const words = document.createRange();
          words.selectNodeContents(el);
          const { top, bottom, right } = words.getBoundingClientRect();
          return top >= 0 && bottom <= innerHeight && el.contains(document.elementFromPoint(right - 1, (top + bottom) / 2));
        }),
      )
      .toBe(true);
    await page.keyboard.press("Shift+ArrowLeft");
    for (let i = 0; i < 16 && !(await show.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press("Shift+Tab");
    await expect(show).toBeFocused();
    await page.keyboard.press("Enter");
    const names = page.getByRole("alert");
    await expect(names).toContainText("p21.png, p22.png, p23.png, p24.png, p25.png and 20 more");
    await uncovered(names);
    // On a short screen even the last name is reachable without a pointer.
    await page.setViewportSize({ ...phone, height: 250 });
    const details = page.locator(".cz-picture-details");
    await page.keyboard.press("ArrowDown");
    await expect.poll(() => details.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);
    await page.keyboard.press("Home");
    await expect.poll(() => details.evaluate((el) => el.scrollTop)).toBe(0);
    await page.keyboard.press("Enter");
    await page.setViewportSize(phone);
    const text = canvasText(page);
    for (let i = 0; i < 16 && !(await text.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press("Tab");
    await expect(text).toBeFocused();
    await page.keyboard.insertText("s!");
    await expect.poll(async () => (await draft()).body).toContain("last words!");
    await expectPictures(page, draft, 20);
    await uncovered(show);
    await page.route("**/api/v1/drafts", (r) => (r.request().method() === "POST" ? r.abort() : r.fallback()));
    await page.keyboard.insertText(" more");
    await uncovered(notSaved(page));
    await uncovered(show);
    await page.unroute("**/api/v1/drafts");
    await notSaved(page).click();
    await expectSaved(page);
    expect((await draft()).body).toContain("last words! more");
  });
});
