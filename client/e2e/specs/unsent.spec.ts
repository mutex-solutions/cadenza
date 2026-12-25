import { expect, test, type Page } from "@playwright/test";
import { alone, Profile, type Alone } from "../src/profile.ts";
import { signInOwner } from "../src/owner.ts";
import { startPeopleServer } from "../src/seed-people.ts";

// Words that were not sent or saved, in a real browser that is closed and opened again.

const VN =
  "Mình nghĩ nên giữ hàng đợi cũ thêm một tuần nữa, vì đợt khuyến mãi cuối năm đang chạy và khách hàng ở Đà Nẵng, Huế, Cần Thơ vẫn thanh toán qua cổng cũ. ";
const PHONE = { width: 390, dark: true };
const DESKTOP = { width: 1440, dark: false };
const LOOKS = [PHONE, DESKTOP];
const nameOf = (l: { width: number; dark: boolean }) => `${l.width}-${l.dark ? "dark" : "light"}`;

test.setTimeout(90_000);
// Several browsers and servers run at once here.
const slow = { timeout: 20_000 };

let a: Alone;
let open: Profile[] = [];
test.beforeEach(async () => {
  a = await alone();
  open = [];
});
test.afterEach(async () => {
  for (const p of open) await p.close();
  await a.server.stop();
});
async function browser(look = DESKTOP, token = a.owner.token, url = a.server.url): Promise<Profile> {
  const p = await Profile.create(url, token, look);
  open.push(p);
  return p;
}
const card = (page: Page) => page.getByRole("region", { name: /asks$/ });
const answerBox = (page: Page) => card(page).getByRole("textbox");
const body = (page: Page) => page.getByRole("textbox", { name: "Body" });
const title = (page: Page) => page.getByRole("textbox", { name: "Title" });
const drafts = async () => (await a.owner.client.call("drafts", {})).drafts;
const stored = (page: Page) =>
  page.evaluate(() => Object.fromEntries(Object.entries(localStorage).filter(([k]) => k.startsWith("cadenza.unsent/"))));
const signOut = async (page: Page) => {
  await page.goto(`${a.server.url}/settings/server`);
  await page.getByRole("button", { name: "Sign out", exact: true }).first().click();
  const question = page.getByRole("dialog", { name: "Sign out?" });
  await expect(question).toContainText("Not sent yet: 1 answer and text in 1 canvas.");
  await question.getByRole("button", { name: "Delete and sign out" }).click();
};

for (const look of LOOKS)
  test(`an answer that could not be sent is there after the browser was closed, and is sent only by hand: ${nameOf(look)}`, async () => {
    const q = await a.ask(a.claude, "Chuyển thanh toán sang hàng đợi mới", "Khi nào thì tắt hàng đợi cũ?", ["Tuần này", "Tuần sau"]);
    const other = await a.ask(a.codex, "Retry policy", "How many retries?");
    const b = await browser(look);
    let page = await b.tab(`/a/${q.thread}`);
    await card(page)
      .getByRole("radio", { name: /Tuần sau/ })
      .click();
    await answerBox(page).fill(VN.repeat(12));
    await a.server.outage(async () => {
      await card(page).getByRole("button", { name: /^Send/ }).click();
      await expect(card(page).getByRole("alert")).toBeVisible({ timeout: 15_000 });
      await b.close();
    });
    page = await b.tab(`/a/${q.thread}`);
    await expect(answerBox(page)).toHaveValue(VN.repeat(12));
    await expect(card(page).getByRole("radio", { name: /Tuần sau/ })).toBeChecked();
    expect((await a.waits(a.claude, q.question)).code).toBe(2);
    // Another agent's question is not touched by it.
    await page.goto(`${a.server.url}/a/${other.thread}`);
    await expect(answerBox(page)).toHaveValue("");
    await page.goBack();
    await expect(answerBox(page)).toHaveValue(VN.repeat(12));
    await card(page).getByRole("button", { name: /^Send/ }).dblclick();
    await expect(page.getByText(/You answered/)).toBeVisible();
    const got = await a.waits(a.claude, q.question);
    expect(got.code).toBe(0);
    expect(got.stdout).toContain("Đà Nẵng");
    expect(await stored(page)).toEqual({});
    expect((await a.waits(a.codex, other.question)).code).toBe(2);
  });

test("an answer that arrived while the browser closed is not shown as unsent", async () => {
  const q = await a.ask(a.claude, "Queue", "When do we switch?");
  const b = await browser();
  let page = await b.tab(`/a/${q.thread}`);
  await page.route("**/answer", async (r) => {
    await r.fetch();
    await r.abort();
  });
  await answerBox(page).fill("Monday");
  await card(page).getByRole("button", { name: /^Send/ }).click();
  await expect.poll(async () => (await a.waits(a.claude, q.question)).code).toBe(0);
  await b.close();
  page = await b.tab(`/a/${q.thread}`);
  await expect(page.getByText(/You answered/)).toBeVisible();
  await expect(page.getByRole("region", { name: /^Not sent/ })).toHaveCount(0);
  expect(await stored(page)).toEqual({});
});

test("a comment is there after closing, on the version it was written for", async () => {
  const q = await a.ask(a.claude, "Queue", "When do we switch?");
  const b = await browser(PHONE);
  let page = await b.tab(`/a/${q.thread}`);
  await card(page).waitFor();
  await page.keyboard.press("c");
  await page.getByRole("dialog").getByRole("textbox").fill(VN);
  await b.close();
  page = await b.tab(`/a/${q.thread}`);
  await card(page).waitFor();
  await page.keyboard.press("c");
  await expect(page.getByRole("dialog").getByRole("textbox")).toHaveValue(VN);
});

test("what should change is there after closing, and goes to the agent once", async () => {
  const data = '{"goal":"Đổi cổng thanh toán","steps":[{"text":"Bước một"}]}';
  const out = await a.machine.json<{ thread: string; question: string }>(a.codex, [
    "post",
    "--new",
    "--title",
    "Kế hoạch",
    "--template",
    "plan",
    "--data",
    data,
  ]);
  const b = await browser(PHONE);
  let page = await b.tab(`/a/${out.thread}`);
  await page.getByRole("button", { name: "Ask for changes" }).click();
  await page.getByRole("dialog").getByRole("textbox").fill(VN);
  await b.close();
  page = await b.tab(`/a/${out.thread}`);
  await page.getByRole("button", { name: "Ask for changes" }).click();
  await expect(page.getByRole("dialog").getByRole("textbox")).toHaveValue(VN);
  await page.getByRole("dialog").getByRole("button", { name: "Send" }).click();
  await expect(page.getByText(/You asked for changes/)).toBeVisible();
  const got = await a.waits(a.codex, out.question);
  expect(got.code).toBe(0);
  expect(got.stdout).toContain("request_changes");
});

test("a comment that arrived while the browser closed is not offered again", async () => {
  const q = await a.ask(a.claude, "Queue", "When do we switch?");
  const b = await browser();
  let page = await b.tab(`/a/${q.thread}`);
  await card(page).waitFor();
  await page.route("**/api/v1/replies", async (r) => {
    await r.fetch();
    await r.abort();
  });
  await page.keyboard.press("c");
  await page.getByRole("dialog").getByRole("textbox").fill("Please add numbers");
  await page.getByRole("button", { name: "Add comment" }).click();
  await expect(page.getByRole("dialog").getByRole("alert")).toBeVisible();
  await b.close();
  page = await b.tab(`/a/${q.thread}`);
  await expect(page.getByText("Please add numbers").first()).toBeVisible();
  await page.keyboard.press("c");
  await expect(page.getByRole("dialog").getByRole("textbox")).toHaveValue("");
});

test("a comment sent again after its answer was lost is stored once", async () => {
  const q = await a.ask(a.claude, "Queue", "When do we switch?");
  const b = await browser();
  const page = await b.tab(`/a/${q.thread}`);
  await card(page).waitFor();
  // The artifact isn't read again meanwhile, so the page doesn't hear that the comment arrived.
  await page.route("**/api/v1/threads/**", (r) => r.abort());
  await page.route(
    "**/api/v1/replies",
    async (r) => {
      await r.fetch();
      await r.abort();
    },
    { times: 1 },
  );
  await page.keyboard.press("c");
  await page.getByRole("dialog").getByRole("textbox").fill("Please add numbers");
  await page.getByRole("button", { name: "Add comment" }).click();
  await expect(page.getByRole("dialog").getByRole("alert")).toBeVisible();
  await page.getByRole("button", { name: "Add comment" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  const { replies } = await a.owner.client.call("thread-view", { params: { id: q.thread } });
  expect(replies.map((r) => r.text)).toEqual(["Please add numbers"]);
});

test("words in one tab stay to copy when another tab answers the same question", async () => {
  const q = await a.ask(a.claude, "Queue", "When do we switch?");
  const b = await browser();
  const one = await b.tab(`/a/${q.thread}`);
  const two = await b.tab(`/a/${q.thread}`);
  await answerBox(two).fill("Monday");
  // Written last, so these are the words the browser has.
  await answerBox(one).fill(VN);
  await card(two).getByRole("button", { name: /^Send/ }).click();
  await expect(two.getByText(/You answered/)).toBeVisible();
  await expect(one.getByText(/You answered/)).toBeVisible();
  await expect(one.getByRole("region", { name: /^Not sent/ }).getByRole("textbox")).toHaveValue(VN.trim());
});

test("a very long title the server refuses is not lost", async () => {
  const b = await browser(PHONE);
  let page = await b.tab("/new");
  await title(page).fill(VN.repeat(3));
  await body(page).fill("short text");
  await expect(page.getByText(/Not saved/)).toBeVisible({ timeout: 15_000 });
  await page.getByRole("button", { name: "Cancel" }).click();
  await expect(body(page)).toBeHidden();
  await b.close();
  page = await b.tab("/new");
  await expect(body(page)).toHaveValue("short text");
});

for (const look of LOOKS)
  test(`canvas text typed while the server was away saves itself once the browser is open again: ${nameOf(look)}`, async () => {
    const b = await browser(look);
    let page = await b.tab("/new");
    await title(page).fill("Ghi chú họp đầu tuần");
    await body(page).fill("Bản đầu");
    await expect(page.getByText(/Draft saved/)).toBeVisible();
    await a.server.outage(async () => {
      await body(page).fill(VN.repeat(40));
      await expect(page.getByText(/Not saved/)).toBeVisible({ timeout: 15_000 });
      await page.getByText(/Not saved/).scrollIntoViewIfNeeded();
      await b.close();
    });
    expect((await drafts()).length).toBe(1);
    page = await b.tab("/");
    await expect(page.getByText(/is saved now/)).toBeVisible({ timeout: 15_000 });
    const [d] = await drafts();
    expect((await a.owner.client.call("draft", { params: { id: d!.id } })).body).toBe(VN.repeat(40));
    expect(await stored(page)).toEqual({});
    await expect(page.getByRole("link", { name: /Ghi chú họp đầu tuần, Draft/ })).toBeVisible();
  });

/** Types into a saved draft while the server is away; the editor stays open. Returns the draft's text on the server. */
async function typedAway(page: Page, during: () => Promise<void> = async () => undefined): Promise<() => Promise<string>> {
  await title(page).fill("Away");
  await body(page).fill("first");
  await expect(page.getByText(/Draft saved/)).toBeVisible();
  await a.server.outage(async () => {
    await body(page).fill("typed while away");
    await expect(page.getByText(/Not saved/)).toBeVisible({ timeout: 15_000 });
    await during();
  });
  const [d] = await drafts();
  return async () => (await a.owner.client.call("draft", { params: { id: d!.id } })).body;
}

test("canvas text saves itself when the server is back while the editor is open", async () => {
  const text = await typedAway(await (await browser()).tab("/new"));
  await expect.poll(text, { timeout: 40_000 }).toBe("typed while away");
  expect(await drafts()).toHaveLength(1);
});

test("canvas text saves itself when the server is back after the editor was closed", async () => {
  const page = await (await browser()).tab("/new");
  const text = await typedAway(page, async () => {
    await page.getByRole("button", { name: "Cancel" }).click();
    await expect(page.getByText(/kept here and saves itself/)).toBeVisible();
  });
  await expect.poll(text, { timeout: 60_000 }).toBe("typed while away");
});

test("an answer that was on its way when the browser closed says that it was not sent", async () => {
  const q = await a.ask(a.claude, "Queue", "When do we switch?");
  const b = await browser(PHONE);
  let page = await b.tab(`/a/${q.thread}`);
  await page.route("**/answer", () => undefined);
  await answerBox(page).fill("Monday");
  await card(page).getByRole("button", { name: /^Send/ }).click();
  await expect(card(page).getByRole("button", { name: /^Sending/ })).toBeVisible();
  await b.close();
  page = await b.tab(`/a/${q.thread}`);
  await expect(answerBox(page)).toHaveValue("Monday");
  await expect(card(page)).toContainText(/not sent/i);
});

test("someone else signing in finds nothing, nor does the first person afterwards", async () => {
  const people = await startPeopleServer();
  try {
    const [ana, ben] = [await people.join("ana", "Ana"), await people.join("ben", "Ben")];
    const b = await browser(DESKTOP, ana.token, people.server.url);
    let page = await b.tab("/new");
    await title(page).fill("Ana's plan");
    await page.route("**/api/v1/drafts*", (r) => r.abort());
    await body(page).fill("Ana's words");
    await expect(page.getByText(/Not saved/)).toBeVisible({ timeout: 15_000 });
    expect(JSON.stringify(await stored(page))).toContain("Ana's words");
    await b.signIn(ben.token);
    page = await b.tab("/new");
    await expect(body(page)).toHaveValue("");
    await expect.poll(async () => JSON.stringify(await stored(page))).not.toContain("Ana's words");
    expect((await ben.client.call("drafts", {})).drafts).toEqual([]);
    await b.close();
    await b.signIn(ana.token).catch(() => undefined);
    page = await b.tab("/");
    expect(JSON.stringify(await stored(page))).not.toContain("Ana's words");
  } finally {
    await people.stop();
  }
});

test("a draft changed elsewhere meanwhile is not replaced: the person chooses", async () => {
  const b = await browser(PHONE);
  let page = await b.tab("/new");
  await title(page).fill("Plan");
  await body(page).fill("first");
  await expect(page.getByText(/Draft saved/)).toBeVisible();
  const [d] = await drafts();
  await b.context.setOffline(true);
  await body(page).fill("from this browser");
  await expect(page.getByText(/Not saved/)).toBeVisible({ timeout: 15_000 });
  await b.close();
  await a.owner.client.call("draft-save", {
    body: {
      id: d!.id,
      title: "Plan",
      body: "from the phone",
      files: [],
      revision: (await a.owner.client.call("draft", { params: { id: d!.id } })).revision,
    },
  });
  page = await b.tab("/");
  await expect(page.getByText(/also changed somewhere else/)).toBeVisible({ timeout: 15_000 });
  const text = async () => (await a.owner.client.call("draft", { params: { id: d!.id } })).body;
  expect(await text()).toBe("from the phone");
  await page.goto(`${a.server.url}/new/${d!.id}`);
  await expect(page.getByRole("button", { name: "Keep both" })).toBeVisible();
  await expect(body(page)).toHaveValue("from this browser");
  // Closing without choosing loses nothing.
  await b.close();
  page = await b.tab(`/new/${d!.id}`);
  await page.getByRole("button", { name: "Keep both" }).click();
  await expect.poll(async () => (await drafts()).length).toBe(2);
  expect(await text()).toBe("from the phone");
  await expect.poll(() => stored(page)).toEqual({});
});

test("signing out deletes the words, also those another tab still shows", async () => {
  const q = await a.ask(a.claude, "Queue", "When do we switch?");
  const b = await browser();
  const one = await b.tab(`/a/${q.thread}`);
  await answerBox(one).fill("secret words");
  const editor = await b.tab("/new");
  await title(editor).fill("secret title");
  await body(editor).fill("secret canvas");
  await b.context.setOffline(true);
  await body(editor).fill("secret canvas, not saved");
  await expect(editor.getByText(/Not saved/)).toBeVisible({ timeout: 15_000 });
  await b.context.setOffline(false);
  await editor.route("**/api/v1/drafts*", (r) => r.abort());
  const two = await b.tab("/");
  expect(Object.keys(await stored(two)).length).toBeGreaterThan(0);
  await signOut(two);
  await expect(
    two
      .getByRole("textbox")
      .or(two.getByRole("button", { name: /Sign in|Log in/ }))
      .first(),
  ).toBeVisible(slow);
  await expect(card(one)).toBeHidden(slow);
  await expect(body(editor)).toBeHidden(slow);
  await expect.poll(() => stored(two)).toEqual({});
  await b.close();
  await expect.poll(async () => JSON.stringify(await stored(await b.tab("/")))).toBe("{}");
});

test("a sign-in that ran out keeps the words for the same person", async () => {
  const q = await a.ask(a.claude, "Queue", "When do we switch?");
  const b = await browser();
  let page = await b.tab(`/a/${q.thread}`);
  await answerBox(page).fill(VN);
  await b.signIn("");
  await b.context.clearCookies();
  await page.reload();
  await expect(card(page)).toBeHidden(slow);
  await b.close();
  const again = await signInOwner(a.server.url);
  await b.tab("/healthz");
  await b.signIn(again.token);
  page = await b.tab(`/a/${q.thread}`);
  await expect(answerBox(page)).toHaveValue(VN, slow);
});

test("text the server refused is named when the browser is open again", async () => {
  const b = await browser();
  let page = await b.tab("/new");
  await title(page).fill(VN.repeat(3));
  await body(page).fill("short text");
  await expect(page.getByText(/Not saved/)).toBeVisible({ timeout: 15_000 });
  await b.close();
  page = await b.tab("/");
  await expect(page.getByText(/is not saved: the server refused it/)).toBeVisible(slow);
  expect(Object.keys(await stored(page))).toHaveLength(1);
});

test("two tabs with one canvas: nothing typed is lost", async () => {
  const b = await browser();
  const one = await b.tab("/new");
  await title(one).fill("Shared");
  await body(one).fill("start");
  await expect(one.getByText(/Draft saved/)).toBeVisible();
  const [d] = await drafts();
  const two = await b.tab(`/new/${d!.id}`);
  await expect(body(two)).toHaveValue("start");
  await b.context.setOffline(true);
  await body(one).fill("text of tab one");
  await body(two).fill("text of tab two");
  await expect(one.getByText(/Not saved/)).toBeVisible({ timeout: 15_000 });
  await expect(two.getByText(/Not saved/)).toBeVisible({ timeout: 15_000 });
  expect(Object.keys(await stored(one))).toHaveLength(2);
  await b.close();
  const page = await b.tab("/");
  await expect(page.getByText(/also changed somewhere else/)).toBeVisible({ timeout: 15_000 });
  await page.goto(`${a.server.url}/new/${d!.id}`);
  await page.getByRole("button", { name: "Keep both" }).click();
  await expect.poll(async () => (await drafts()).length).toBe(2);
  const texts = await Promise.all((await drafts()).map(async (x) => (await a.owner.client.call("draft", { params: { id: x.id } })).body));
  expect(texts.sort()).toEqual(["text of tab one", "text of tab two"]);
});
