import type { Page } from "@playwright/test";
import { makeCanvas, newVersion } from "../src/canvas.ts";
import { expect, test } from "../src/fixtures.ts";

// Layout checks: nothing scrolls the page sideways, Markdown tables are tables, the options template
// stacks its cards at 390, and the sidebar's machine heading keeps its name whole.

const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

test("a long unbroken word wraps and a Markdown table is a table", async ({ cadenza, page }) => {
  const id = await cadenza.seed.post("f3", {
    session: "extra",
    title: "Long words",
    template: "progress",
    data: { summary: `Start ${"x".repeat(400)} end.\n\n| a | b |\n|---|---|\n| 1 | 2 |` },
  });
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 800 });
    await page.goto(`/a/${id}`);
    await expect(page.locator(".cz-body table th").first()).toHaveText("a");
    expect(await sideways(page), `at ${width}`).toBeLessThanOrEqual(0);
  }
});

test("the options template stacks its cards at 390", async ({ cadenza, page }) => {
  const id = await cadenza.seed.post("f5", {
    session: "s3",
    title: "Options at 390",
    template: "options",
    data: {
      question: "Which database should the trial use?",
      options: [
        { title: "SQLite", text: "One file next to the binary.", pros: ["Zero setup"], cons: ["Needs a migration path to Postgres"] },
        { title: "Embedded Postgres", text: "Download and run Postgres.", pros: ["Same as production"], cons: ["150 MB download"] },
      ],
    },
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/a/${id}`);
  const card = page.locator(".cz-body .cz-choice").first();
  await expect(card.locator(".cz-cons")).toBeVisible();
  const [box, against] = await Promise.all([card.boundingBox(), card.locator(".cz-cons").boundingBox()]);
  expect(against!.x + against!.width).toBeLessThanOrEqual(box!.x + box!.width + 1);
  expect(await card.evaluate((el) => getComputedStyle(el).display)).toBe("block");
  expect(await sideways(page)).toBeLessThanOrEqual(0);
});

test("the sidebar's machine heading keeps its name whole, with what waits on a second line", async ({ app }) => {
  await app.open("a1");
  const heading = app.sidebar.locator(".mach .fold", { hasText: "need you" }).first();
  await expect(heading).toBeVisible();
  const parts = heading.locator(".fold-title, .note");
  expect(await parts.evaluateAll((els) => els.filter((el) => el.scrollWidth > el.clientWidth + 1).map((el) => el.textContent))).toEqual([]);
  const [name, waits] = await Promise.all([heading.locator(".fold-title").boundingBox(), heading.locator(".waits").boundingBox()]);
  expect(waits!.y).toBeGreaterThan(name!.y);
  expect(await heading.evaluate((el) => getComputedStyle(el).textAlign)).toBe("left");
  expect((await heading.boundingBox())!.height).toBeLessThan(48);
  expect(await heading.evaluate((el) => getComputedStyle(el, "::before").content)).toBe("none");
});

test("a draft row says it is a draft under its title, on one line", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const { id } = await client.call("draft-save", { body: { title: "Draft for layout", body: "x" } });
  try {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/");
    const row = page.locator(".lib-main .lrow", { hasText: "Draft for layout" }).first();
    await expect(row.locator(".what")).toBeVisible();
    const [title, what] = await Promise.all([row.locator(".ttl").boundingBox(), row.locator(".what").boundingBox()]);
    expect(what!.x).toBe(title!.x);
    expect(what!.height).toBeLessThan(28);
  } finally {
    await client.call("draft-discard", { params: { id } });
  }
});

test("an access request from a project with a long address fits at 390", async ({ cadenza, page }) => {
  const { requests } = await cadenza.owner.client.call("access-requests");
  const asked = requests[0]!;
  await page.route("**/api/v1/sessions", async (route) => {
    const response = await route.fetch();
    const body = (await response.json()) as { sessions: object[] };
    const repo = `https://git.example.com/${"averylongteamname".repeat(4)}/shop.git`;
    await route.fulfill({ response, json: { sessions: body.sessions.map((s) => ({ ...s, repo })) } });
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/a/${asked.artifact_id}`);
  await expect(page.getByText(/averylongteamname/).first()).toBeVisible();
  expect(await sideways(page)).toBeLessThanOrEqual(0);
});

test("a pasted link in the search wraps wherever the library repeats it", async ({ app, page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await app.gotoLibrary();
  await app.search.fill(`https://cadenza.example.com/a/${"t".repeat(60)}`);
  await expect(app.button("Open this link")).toBeVisible();
  await expect(page.getByText(/^Nothing matches/)).toBeVisible();
  expect(await sideways(page)).toBeLessThanOrEqual(0);
});

test("a diff's code starts beside narrow line numbers at 390", async ({ cadenza, page }) => {
  const id = await cadenza.seed.post("f6", { session: "extra", title: "Diff at 390", template: "code-change" });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/a/${id}`);
  const body = page.locator(".cz-diff .cz-code-body").first();
  await body.scrollIntoViewIfNeeded();
  const [frame, text] = await Promise.all([body.boundingBox(), body.locator(".cz-line-text").first().boundingBox()]);
  expect(text!.x - frame!.x).toBeLessThan(90);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
});

test("the canvas toolbar keeps its place over a reload", async ({ app, page }) => {
  await app.open("u1");
  await app.button("Edit").click();
  const first = page.getByRole("button", { name: "Heading" });
  await expect(first).toBeVisible();
  const before = await first.boundingBox();
  await page.reload();
  await expect(first).toBeVisible();
  expect((await first.boundingBox())!.x).toBe(before!.x);
});

for (const size of [
  { width: 390, height: 844 },
  { width: 1280, height: 800 },
]) {
  test(`why Publish stopped is in view above a long canvas at ${size.width}`, async ({ cadenza, page }) => {
    const { client } = cadenza.owner;
    const line = "A line of a long canvas.\n\n";
    const id = await makeCanvas(client, `Long at ${size.width}`, line.repeat(60));
    await page.setViewportSize(size);
    await page.goto(`/a/${id}/edit`);
    const body = page.getByRole("textbox", { name: "Body" });
    await expect(body).toHaveValue(/long canvas/);
    // The page hears of the version only after something was written: before, it would just show the new text.
    await page.context().setOffline(true);
    await newVersion(client, id);
    await body.fill(line.repeat(61));
    await page.context().setOffline(false);
    await expect(page.getByRole("status").filter({ hasText: "Draft saved" })).toBeVisible();
    await page.evaluate(() => window.scrollTo(0, 0));
    // Publish waits for one of the three choices; why is said above the text.
    await expect(page.getByRole("button", { name: "Publish" })).toBeDisabled();
    const why = page.getByText(/You published version 2 somewhere else/);
    await expect(why).toBeVisible();
    await expect(why).toBeInViewport({ ratio: 1, timeout: 1000 });
    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
    await expect(why).toBeInViewport({ ratio: 1, timeout: 1000 });
    expect(await sideways(page)).toBeLessThanOrEqual(0);
  });
}

test("the ⋯ menu of a row at the window's lower edge opens inside the window", async ({ app, page }) => {
  await page.setViewportSize({ width: 1280, height: 500 });
  await app.gotoLibrary();
  const more = page.locator(".lib-main .lrow").last().getByRole("button", { name: "More" });
  await more.scrollIntoViewIfNeeded();
  await more.click();
  const box = await page.getByRole("menu").boundingBox();
  expect(box!.y).toBeGreaterThanOrEqual(0);
  expect(box!.y + box!.height).toBeLessThanOrEqual(500);
});

test("Clear search sits in the middle under its message", async ({ app, page }) => {
  await app.gotoLibrary();
  await app.search.fill("zzzznothing");
  const [message, clear] = [page.getByText(/^Nothing matches/), page.locator(".lib-empty .linkbtn")];
  await expect(clear).toBeVisible();
  // Where the words are: either box can be wider than its text.
  const middle = (el: Element) => {
    const words = document.createRange();
    words.selectNodeContents(el);
    const { left, right } = words.getBoundingClientRect();
    return (left + right) / 2;
  };
  expect(Math.abs((await message.evaluate(middle)) - (await clear.evaluate(middle)))).toBeLessThan(2);
});

test("an error with a long address leaves Send on the screen", async ({ app, cadenza, page }) => {
  const id = await makeCanvas(cadenza.owner.client, "Lost answer", "# Lost answer");
  const message = `can't reach the source: Post "http://${"sharingserver".repeat(4)}.test/api/v1/incoming/copies": EOF`;
  await page.route(`**/api/v1/artifacts/${id}/send`, (route) =>
    route.fulfill({ status: 503, json: { error: { kind: "unavailable", message } } }),
  );
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  const dialog = app.dialog(/^Share/);
  await dialog.getByRole("textbox", { name: "Email or @handle" }).fill("@bao");
  await dialog.getByRole("button", { name: "Send", exact: true }).click();
  await expect(dialog.getByRole("alert")).toContainText(/can't reach the source/i);
  const send = await dialog.getByRole("button", { name: "Send", exact: true }).boundingBox();
  const box = await dialog.boundingBox();
  expect(send!.x + send!.width).toBeLessThanOrEqual(box!.x + box!.width);
});

test("a title of one long word wraps in Shared with you, and its empty box keeps a gap", async ({ page }) => {
  const title = "Quarterly".repeat(16);
  const at = Date.now();
  const from = { user_id: "u_mai", handle: "mai", name: "Mai" };
  const row = { from, kind: "canvas", title, version: 1, created_at: at, updated_at: at };
  const items = [{ ...row, id: "i1", state: "request" }];
  await page.route("**/api/v1/shared*", (route) => route.fulfill({ json: { items } }));
  const asks = {
    id: "p1",
    artifact_id: "a",
    title,
    session_id: "s",
    machine_id: "m",
    agent: "codex",
    dest: "host",
    host: "Mutex",
    status: "open",
  };
  await page.route("**/api/v1/publish-requests", (route) => route.fulfill({ json: { requests: [{ ...asks, created_at: at }] } }));
  await page.setViewportSize({ width: 390, height: 844 });
  for (const path of ["/", "/shared"]) {
    await page.goto(path);
    await expect(page.locator(".share-what").first()).toBeVisible();
    expect(await sideways(page), path).toBeLessThanOrEqual(0);
  }
  const line = page.locator(".set-request .set-tx");
  expect(await line.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);
  items.splice(0, 1, { ...row, id: "i2", state: "accepted" });
  await page.reload();
  await expect(page.locator(".set-cells[aria-label='Shared with you'] li").first()).toBeVisible();
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  items.splice(0, 1);
  await page.reload();
  const none = page.locator(".set-cells", { hasText: "Nothing shared with you yet." });
  const [section, box] = await Promise.all([page.locator(".set-section").boundingBox(), none.boundingBox()]);
  expect(box!.y - (section!.y + section!.height)).toBeGreaterThanOrEqual(8);
});

test("a public page with a title of one long word fits at 390", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const { id } = await client.call("draft-save", { body: { title: "Quarterly".repeat(16), body: "x" } });
  const { artifact_id } = await client.call("draft-publish", { params: { id } });
  const { link } = await client.call("copy-publish", { params: { id: artifact_id }, body: { host_id: cadenza.seed.host!.id } });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(link!);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  expect(await sideways(page)).toBeLessThanOrEqual(0);
});
