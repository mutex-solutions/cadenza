// Everybody gets a @name: the screen after signing up on every path, the ways past it, and the line before a first
// share. Whatever happens on that screen, the person is signed in and reaches the library.
import type { Page } from "@playwright/test";
import { makeCanvas } from "../src/canvas.ts";
import { expect, peopleTest, test, type Cadenza } from "../src/fixtures.ts";
import { tabKey } from "../src/keyboard.ts";
import { sendCanvas } from "../src/seed-people.ts";
import { startServer } from "../src/server.ts";
import { signUp } from "../src/signup.ts";
import { startSmtpSink } from "../src/smtp-sink.ts";

// Requests must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });
peopleTest.use({ serviceWorkers: "block" });

const title = (page: Page) => page.getByRole("heading", { level: 1, name: "Your @name" });
const field = (page: Page) => page.getByRole("textbox", { name: "@name", exact: true });
const go = (page: Page) => page.getByRole("button", { name: "Continue", exact: true });
const library = (page: Page) => page.getByRole("heading", { level: 1, name: /^Library/ });

/** Who the browser is signed in as and their @name, asked with its own cookies. */
const me = (page: Page) =>
  page.evaluate(async () => {
    const { email } = (await (await fetch("/api/v1/me")).json()) as { email?: string };
    const p = (await (await fetch("/api/v1/people")).json()) as { handle: string; suggested?: string };
    return { email, live: p.handle, kept: p.suggested ?? "" };
  });

const sink = (cadenza: Cadenza) => cadenza.people!.sink;

peopleTest("a new account sees its @name once, and Continue makes it live", async ({ page, cadenza }) => {
  await signUp(page, sink(cadenza), "thu.le@acme.dev");
  await expect(title(page)).toBeFocused();
  await expect(field(page)).toHaveValue("thu.le");
  await expect(page.getByText("Made from your email.")).toBeVisible();
  expect(await me(page)).toEqual({ email: "thu.le@acme.dev", live: "", kept: "thu.le" });
  await go(page).click();
  await expect(library(page)).toBeVisible();
  expect(await me(page)).toMatchObject({ live: "thu.le" });
});

peopleTest("Not now leads to the library, and no reload or other browser asks again", async ({ page, cadenza, browser }) => {
  await signUp(page, sink(cadenza), "an@acme.dev");
  await page.getByRole("button", { name: "Not now", exact: true }).click();
  await expect(library(page)).toBeVisible();
  await page.reload();
  await expect(library(page)).toBeVisible();
  await expect(title(page)).toHaveCount(0);
  expect(await me(page)).toEqual({ email: "an@acme.dev", live: "", kept: "an" });

  const other = await (await browser.newContext({ baseURL: cadenza.server.url })).newPage();
  await signUp(other, sink(cadenza), "an@acme.dev");
  await expect(library(other)).toBeVisible();
  await expect(title(other)).toHaveCount(0);
  await other.context().close();
});

peopleTest("a reload in the middle opens the library", async ({ page, cadenza }) => {
  await signUp(page, sink(cadenza), "binh@acme.dev");
  await expect(title(page)).toBeVisible();
  await page.reload();
  await expect(library(page)).toBeVisible();
  expect(await me(page)).toMatchObject({ email: "binh@acme.dev", live: "" });
});

peopleTest("Back opens the library, not the code or the page signed out", async ({ page, cadenza }) => {
  await signUp(page, sink(cadenza), "chi@acme.dev");
  await expect(title(page)).toBeVisible();
  await page.goBack();
  await expect(library(page)).toBeVisible();
  await expect(page.getByLabel("Code")).toHaveCount(0);
  expect(await me(page)).toMatchObject({ email: "chi@acme.dev", live: "" });
});

peopleTest("a @name that is not free is said, with two that are; a press on one takes it", async ({ page, cadenza }) => {
  await signUp(page, sink(cadenza), "dung@acme.dev");
  await field(page).fill("mai");
  await go(page).click();
  await expect(page.getByRole("alert")).toHaveText("@mai isn't available.");
  const free = page.getByRole("button", { name: /^@mai\./ });
  await expect(free).toHaveCount(2);
  const name = (await free.first().textContent())!.slice(1);
  await free.first().click();
  await expect(field(page)).toHaveValue(name);
  await go(page).click();
  await expect(library(page)).toBeVisible();
  expect(await me(page)).toMatchObject({ live: name });
});

peopleTest("the title and the field stay where they are when something comes up under them", async ({ page, cadenza }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signUp(page, cadenza.people!.sink, "minh.anh@acme.dev");
  const field = page.getByRole("textbox", { name: "@name" });
  await expect(field).toBeVisible();
  const tops = () => page.locator(".auth h1, .name-at").evaluateAll((all) => all.map((el) => Math.round(el.getBoundingClientRect().top)));
  const before = await tops();
  await field.fill("mai");
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(page.getByRole("alert")).toBeVisible();
  expect(await tops()).toEqual(before);
});

peopleTest("a name with letters it can't have is explained, and one without them is offered", async ({ page, cadenza }) => {
  await signUp(page, sink(cadenza), "tran@acme.dev");
  await field(page).fill("Trần Thị Mai");
  await go(page).click();
  await expect(page.getByRole("alert")).toContainText("lowercase letters");
  await page.getByRole("button", { name: "@tran.thi.mai" }).click();
  await go(page).click();
  await expect(library(page)).toBeVisible();
  expect(await me(page)).toMatchObject({ live: "tran.thi.mai" });
});

peopleTest("without a connection it says so and goes on", async ({ page, cadenza }) => {
  await signUp(page, sink(cadenza), "giang@acme.dev");
  await expect(title(page)).toBeVisible();
  await page.route("**/api/v1/people", (r) => (r.request().method() === "POST" ? r.abort() : r.continue()));
  await go(page).click();
  await expect(page.getByRole("alert")).toContainText("Couldn't save. You can continue.");
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(library(page)).toBeVisible();
});

peopleTest("when only the answer to Continue is lost, the @name is live and the library opens", async ({ page, cadenza }) => {
  await signUp(page, sink(cadenza), "lost.answer@acme.dev");
  await field(page).fill("newchoice");
  await page.route("**/api/v1/people", async (route) => {
    if (!(route.request().postDataJSON() as { handle?: string } | null)?.handle) return route.continue();
    expect((await route.fetch()).ok()).toBe(true);
    await route.abort();
  });
  await go(page).click();
  await expect(library(page)).toBeVisible();
  expect(await me(page)).toMatchObject({ live: "newchoice" });
});

for (const [what, answer] of [
  ["fails", { status: 500, json: { error: { kind: "internal", message: "something went wrong" } } }],
  ["answers with something else", { status: 200, contentType: "text/html", body: "<p>A page of the network</p>" }],
] as const) {
  peopleTest(`the library opens when the server ${what} at the question`, async ({ page, cadenza }) => {
    let asked = 0;
    await page.route("**/api/v1/people", (r) => (asked++, r.fulfill(answer)));
    await signUp(page, sink(cadenza), "hoa@acme.dev");
    await expect(library(page)).toBeVisible();
    await expect(title(page)).toHaveCount(0);
    expect(asked).toBeGreaterThan(0);
  });
}

peopleTest("with a @name chosen in another tab meanwhile, Continue goes on without an error", async ({ page, cadenza }) => {
  await signUp(page, sink(cadenza), "khoa@acme.dev");
  await expect(title(page)).toBeVisible();
  const other = await page.context().newPage();
  await other.goto("/settings/people");
  await other.getByRole("button", { name: "Change your @name" }).click();
  const dialog = other.getByRole("dialog", { name: "Choose your @name" });
  await dialog.getByRole("textbox").fill("khoa.vo");
  await dialog.getByRole("button", { name: "Save name" }).click();
  await expect(dialog).toBeHidden();
  await expect(other.getByText(/^@khoa\.vo on /)).toBeVisible();

  await go(page).click();
  await expect(library(page)).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
  // The late press took nothing back, and used up no change.
  expect(await me(page)).toMatchObject({ live: "khoa.vo" });
  await page.goto("/settings/people");
  await expect(page.getByRole("button", { name: "Change your @name" })).toBeVisible();
});

peopleTest("the screen works with the keyboard alone", async ({ page, cadenza }) => {
  await signUp(page, sink(cadenza), "linh.vu@acme.dev");
  await expect(title(page)).toBeFocused();
  await page.keyboard.press(tabKey(page));
  await expect(field(page)).toBeFocused();
  await page.keyboard.press(tabKey(page));
  await expect(go(page)).toBeFocused();
  await page.keyboard.press(tabKey(page));
  await expect(page.getByRole("button", { name: "Not now", exact: true })).toBeFocused();
  await page.keyboard.press(`Shift+${tabKey(page)}`);
  await page.keyboard.press(`Shift+${tabKey(page)}`);
  await page.keyboard.press("Enter");
  await expect(library(page)).toBeVisible();
  expect(await me(page)).toMatchObject({ live: "linh.vu" });
});

peopleTest("somebody an admin invited sees the screen after the emailed link", async ({ page, cadenza }) => {
  const { owner, people } = cadenza;
  const { link } = await owner.client.call("invite-create", { body: { email: "minh@acme.dev", role: "member" } });
  await page.context().clearCookies();
  const before = people!.sink.mail.length;
  await page.goto(link);
  await page.getByRole("button", { name: "Email me a sign-in link" }).click();
  await page.goto(await people!.sink.linkFor("minh@acme.dev", "#token=", before));
  await expect(title(page)).toBeFocused();
  await expect(field(page)).toHaveValue("minh");
  await go(page).click();
  await expect(library(page)).toBeVisible();
  expect(await me(page)).toEqual({ email: "minh@acme.dev", live: "minh", kept: "" });
});

peopleTest("somebody new sees the screen also in a browser where somebody else is signed in", async ({ page, cadenza }) => {
  const { owner, people } = cadenza;
  await signUp(page, people!.sink, "one.before@acme.dev");
  await page.getByRole("button", { name: "Not now", exact: true }).click();
  await expect(library(page)).toBeVisible();
  const { link } = await owner.client.call("invite-create", { body: { email: "one.after@acme.dev", role: "member" } });
  const before = people!.sink.mail.length;
  await page.goto(link);
  await page.getByRole("button", { name: "Email me a sign-in link" }).click();
  await page.goto(await people!.sink.linkFor("one.after@acme.dev", "#token=", before));
  await expect.poll(async () => (await me(page)).email).toBe("one.after@acme.dev");
  await expect(title(page)).toBeVisible();
});

peopleTest("somebody who signs up from a share's invitation goes past the screen", async ({ app, page, cadenza }) => {
  const mail = sink(cadenza);
  const before = mail.mail.length;
  await cadenza.owner.client.call("copy-send", { params: { id: app.id("u1") }, body: { to: "vananh@acme.dev" } });
  const link = await mail.linkFor("vananh@acme.dev", "/invites/", before);
  await page.context().clearCookies();
  await page.goto(link);
  // Signed out, the invitation leads to signing in first.
  await expect(page.getByRole("link", { name: "Sign in or create an account" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Get it" })).toHaveCount(0);
  await signUp(page, mail, "vananh@acme.dev");
  await expect(library(page)).toBeVisible();
  await expect(title(page)).toHaveCount(0);
  await page.goto(link);
  await page.getByRole("button", { name: "Get it" }).click();
  const card = page.getByRole("region", { name: "Share requests" }).getByRole("listitem");
  await expect(card).toContainText("The others there will see you as @vananh");
});

peopleTest("somebody invited by a share sees their @name on the card, and Accept makes it live", async ({ app, page, cadenza }) => {
  const { owner, people } = cadenza;
  const before = people!.sink.mail.length;
  await owner.client.call("copy-send", { params: { id: app.id("u1") }, body: { to: "nga@acme.dev" } });
  const link = await people!.sink.linkFor("nga@acme.dev", "/invites/", before);
  await app.become((await people!.arrive("nga@acme.dev")).token);
  await page.goto(link);
  await page.getByRole("button", { name: "Get it" }).click();
  const card = page.getByRole("region", { name: "Share requests" }).getByRole("listitem");
  await expect(card).toContainText("The others there will see you as @nga");
  await expect(title(page)).toHaveCount(0);
  await card.getByRole("button", { name: "Accept once" }).click();
  await expect(card).toHaveCount(0);
  await expect.poll(() => me(page)).toMatchObject({ live: "nga" });
});

peopleTest("an account without a live @name reads it once before the first send", async ({ app, page, cadenza }) => {
  const old = await cadenza.people!.arrive("long.dinh@acme.dev");
  await old.client.call("people-set", { body: { handle_seen: true } });
  const id = await makeCanvas(old.client, "Quarter plan", "# Quarter plan");
  await app.become(old.token);
  await page.goto("/");
  await expect(library(page)).toBeVisible();
  await expect(title(page)).toHaveCount(0);

  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  await app.share.getByRole("radio", { name: "Send a copy" }).click();
  const dialog = app.share;
  const line = dialog.getByText("They will see you as @long.dinh");
  await expect(line).toBeVisible();
  const send = dialog.getByRole("button", { name: "Send", exact: true });
  // Read before the button that makes it live.
  expect((await line.boundingBox())!.y).toBeLessThan((await send.boundingBox())!.y);
  await dialog.getByRole("button", { name: "Change your @name" }).click();
  await dialog.getByRole("textbox", { name: "They will see you as" }).fill("mai");
  const to = dialog.getByRole("combobox", { name: "Email or @name" });
  await to.fill("@alex");
  await send.click();
  await expect(dialog.getByRole("alert").filter({ hasText: "@mai isn't available." })).toBeVisible();
  await expect(dialog.getByRole("list", { name: "People added" })).toContainText("@alex");
  await expect(to).toHaveValue("");
  expect(await me(page)).toMatchObject({ live: "" });
  await dialog.getByRole("textbox", { name: "They will see you as" }).fill("long");
  await send.click();
  await expect(dialog.getByRole("button", { name: /^Copies sent/ })).toContainText("To @alex");
  await expect(line).toHaveCount(0);
  expect(await me(page)).toMatchObject({ live: "long" });
  await page.reload();
  await app.moreMenu("Share");
  await expect(dialog.getByRole("radio", { name: "Send a copy" })).toBeChecked();
  await expect(send).toBeVisible();
  await expect(dialog.getByText("They will see you as")).toHaveCount(0);
});

peopleTest("the people field offers whom you know while you type, and nobody else", async ({ app, cadenza }) => {
  await cadenza.people!.join("maika", "Maika Stranger");
  await app.open("u1");
  await app.moreMenu("Share");
  await app.share.getByRole("radio", { name: "Send a copy" }).click();
  const dialog = app.share;
  const to = dialog.getByRole("combobox", { name: "Email or @name" });
  await to.fill("ma");
  const offered = dialog.getByRole("listbox", { name: "People" }).getByRole("option");
  await expect(offered).toHaveCount(1);
  await expect(offered).toContainText("Mai Tran");
  // The list opens at the end of the sheet and comes into sight by itself.
  await expect(offered).toBeInViewport({ ratio: 0.9 });
  await expect(to).toBeInViewport({ ratio: 0.9 });
  await to.press("ArrowDown");
  await to.press("Enter");
  await expect(dialog.getByRole("list", { name: "People added" })).toContainText("@mai");
  await expect(to).toHaveValue("");
  await expect(offered).toHaveCount(0);
  await dialog.getByRole("button", { name: "Send", exact: true }).click();
  await expect(dialog.getByRole("button", { name: /^Copies sent/ })).toContainText("To @mai");
  // Whoever isn't offered is still reached by the whole @name.
  await to.fill("@maika");
  await dialog.getByRole("button", { name: "Send", exact: true }).click();
  await expect(dialog.getByRole("button", { name: /^Copies sent/ })).toContainText("To 2 people");
});

peopleTest("a long display name takes one line of the list, and the @name under it is whole", async ({ app, page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const name = "Nguyễn Thị Minh Khai Phương of the payments team in Ho Chi Minh City";
  const people = [
    { id: "o_1", handle: "nguyen.thi.minh.khai.phuong.2026", name, known: true },
    { id: "o_2", handle: "pham.hong.nhung", name: "", known: true },
  ];
  await page.route("**/api/v1/people/find*", (r) => r.fulfill({ json: { people } }));
  await app.open("u1");
  await app.moreMenu("Share");
  const dialog = app.share;
  await dialog.getByRole("combobox", { name: "Email or @name" }).fill("ph");
  const offered = dialog.getByRole("listbox", { name: "People" }).getByRole("option");
  await expect(offered).toHaveCount(2);
  const shown = await offered.first().getByText(name).boundingBox();
  expect(shown!.height).toBeLessThan(26);
  const cut = await offered
    .first()
    .locator("small")
    .evaluate((el) => el.scrollWidth > el.clientWidth);
  expect(cut).toBe(false);
  await expect(offered.last()).toHaveText(/^\S{1,2}@pham\.hong\.nhung$/);
});

peopleTest("an admin takes a @name away, and its owner is told which one is kept now", async ({ app, page, cadenza }) => {
  const bad = await cadenza.people!.join("bad.word", "Bad Word");
  await sendCanvas(bad.client, "Hello there");
  await page.goto("/admin/users");
  await page
    .getByRole("list", { name: "Users" })
    .getByRole("button", { name: /^bad\.word@/ })
    .click();
  await page.getByRole("button", { name: "Remove the name @bad.word" }).click();
  const ask = app.dialog(/Remove the name @bad\.word/);
  await ask.getByRole("button", { name: "Remove @name" }).click();
  await expect(ask).toBeHidden();
  await app.become(bad.token);
  await app.settings("people");
  await expect(page.getByText(/An admin removed @bad\.word\. @\S+ is reserved for you instead\./)).toBeVisible();
});

test("the first owner of a server sees the screen as its owner", async ({ browser }) => {
  const mail = await startSmtpSink();
  const email = "owner.first@acme.dev";
  const env = {
    CADENZA_MODE: "public",
    CADENZA_OWNER_EMAIL: email,
    CADENZA_SMTP_URL: mail.url,
    CADENZA_SMTP_FROM: "Cadenza <cadenza@e2e.test>",
    CADENZA_WEB_SOURCES: "off",
  };
  const server = await startServer(env, "localhost");
  try {
    const page = await (await browser.newContext({ baseURL: server.url })).newPage();
    await signUp(page, mail, email);
    await expect(title(page)).toBeVisible();
    await expect(page.getByText("You are the owner of this server. People you invite share with you by this name.")).toBeVisible();
    await expect(field(page)).toHaveValue("owner.first");
    await go(page).click();
    await expect(library(page)).toBeVisible();
    expect(await me(page)).toMatchObject({ email, live: "owner.first" });
  } finally {
    await server.stop();
    await mail.stop();
  }
});

test("a server for one person has no screen and no People in Settings", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(app.row(/Checkout tests/).first()).toBeVisible();
  await expect(title(page)).toHaveCount(0);
  await page.goto("/settings");
  await expect(page.getByRole("link", { name: /^Notifications/ }).first()).toBeVisible();
  await expect(page.getByRole("link", { name: /^People/ })).toHaveCount(0);
});

test("a made-up @name on another server says which one, and so does everybody in the field", async ({ app, cadenza }) => {
  const there = new URL(cadenza.seed.host!.server.url).host;
  await app.open("u1");
  await app.moreMenu("Share");
  const dialog = app.share;
  const name = dialog.getByLabel("They will see you as");
  await expect(name).toHaveAccessibleDescription(new RegExp(`^Choose the @name people on ${there} see`));
  await name.fill("mai");
  await expect(name).toHaveAccessibleDescription(`@mai on ${there}`);
  await dialog.getByLabel("Email or @name").fill("@reader.8339, bao@example.com,");
  await expect(dialog.getByRole("list", { name: "People added" }).getByRole("listitem")).toHaveText([
    "@reader.8339 on Mutex share",
    "bao@example.com",
  ]);
});

// Local sends through another server: the @name is the one there. That server may also be older than @names.
test("Share on a server for one person says the @name on the server it goes through, and nothing for an older one", async ({
  app,
  page,
  cadenza,
}) => {
  const there = new URL(cadenza.seed.host!.server.url).host;
  // A name the server made up from nothing is not offered; this one comes from the email.
  await page.route("**/api/v1/share-hosts/*/handle", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...((await response.json()) as object), suggested_from: "email" } });
  });
  await app.open("u1");
  await app.moreMenu("Share");
  const dialog = app.share;
  await expect(dialog.getByText(/They will see you as @\S+ on /)).toContainText(`on ${there}`);
  await page.route("**/api/v1/share-hosts/*/handle", (r) => r.fulfill({ json: { server: there } }));
  await page.reload();
  const read = page.waitForResponse("**/api/v1/share-hosts/*/handle");
  await app.moreMenu("Share");
  await read;
  await expect(dialog.getByRole("button", { name: "Send", exact: true })).toBeVisible();
  await expect(dialog.getByText("They will see you as")).toHaveCount(0);
});
