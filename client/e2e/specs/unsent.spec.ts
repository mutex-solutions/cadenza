import { expect, test, type Page } from "@playwright/test";
import { canvasText, canvasTexts, canvasVersions, expectSaved, notSaved, replaceCanvas } from "../src/canvas.ts";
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
const card = (page: Page) => page.getByRole("region", { name: / asks: / });
const answerBox = (page: Page) => card(page).getByRole("textbox");
/** The comment's own Send: the question under the dialog has one too. */
const sendComment = (page: Page) => page.getByRole("dialog").getByRole("button", { name: "Send", exact: true });
const texts = () => canvasTexts(a.owner.client);
const stored = (page: Page) =>
  page.evaluate(() => Object.fromEntries(Object.entries(localStorage).filter(([k]) => k.startsWith("cadenza.unsent/"))));
const signOut = async (page: Page) => {
  await page.goto(`${a.server.url}/settings/server`);
  await page.getByRole("button", { name: "Sign out", exact: true }).first().click();
  const question = page.getByRole("dialog", { name: "Sign out?" });
  await expect(question).toContainText("Not sent yet: 1 answer and text in 1 note.");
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
  await page.getByRole("button", { name: "Request changes" }).click();
  await page.getByRole("dialog").getByRole("textbox").fill(VN);
  await b.close();
  page = await b.tab(`/a/${out.thread}`);
  await page.getByRole("button", { name: "Request changes" }).click();
  await expect(page.getByRole("dialog").getByRole("textbox")).toHaveValue(VN);
  await sendComment(page).click();
  await expect(page.getByText(/You requested changes/)).toBeVisible();
  const got = await a.waits(a.codex, out.question);
  expect(got.code).toBe(0);
  expect(got.stdout).toContain("request_changes");
});

test("a comment that arrived while the browser closed is not offered again", async () => {
  const q = await a.ask(a.claude, "Queue", "When do we switch?");
  const b = await browser();
  let page = await b.tab(`/a/${q.thread}`);
  await card(page).waitFor();
  // This page doesn't read the artifact again, so only the reopened one can learn that the comment arrived.
  await page.route("**/api/v1/threads/**", (r) => r.abort());
  await page.route("**/api/v1/replies", async (r) => {
    await r.fetch();
    await r.abort();
  });
  await page.keyboard.press("c");
  await page.getByRole("dialog").getByRole("textbox").fill("Please add numbers");
  await sendComment(page).click();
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
  await sendComment(page).click();
  await expect(page.getByRole("dialog").getByRole("alert")).toBeVisible();
  await sendComment(page).click();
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

const shorten = "The title has 456 of 200 characters. Shorten it by 256.";

async function refuseLongTitle(page: Page) {
  await replaceCanvas(page, `${VN.repeat(3)}\nshort text`);
  await expect(page.getByRole("alert").filter({ hasText: shorten })).toBeVisible({ timeout: 15_000 });
  await expect(page.getByRole("status").filter({ hasText: /^Not saved$/ })).toBeVisible();
  await expect(notSaved(page)).toHaveCount(0);
}

test("a very long title the server refuses is not lost: New note opens it again", async () => {
  const b = await browser(PHONE);
  let page = await b.tab("/new");
  await refuseLongTitle(page);
  await page.getByRole("button", { name: /Library/ }).click();
  await expect(canvasText(page)).toBeHidden();
  await b.close();
  page = await b.tab("/new");
  await expect(canvasText(page)).toContainText("short text");
  expect(await texts()).toEqual([]);
});

for (const look of LOOKS)
  test(`canvas text typed while the server was away saves itself once the browser is open again: ${nameOf(look)}`, async () => {
    const b = await browser(look);
    let page = await b.tab("/new");
    await replaceCanvas(page, "Ghi chú họp đầu tuần\nBản đầu");
    await expectSaved(page);
    await a.server.outage(async () => {
      await replaceCanvas(page, `Ghi chú họp đầu tuần\n${VN.repeat(40)}`);
      await expect(notSaved(page)).toBeVisible({ timeout: 15_000 });
      await b.close();
    });
    expect(await texts()).toEqual(["Bản đầu"]);
    page = await b.tab("/");
    await expect.poll(texts, { timeout: 15_000 }).toEqual([VN.repeat(40)]);
    await expect.poll(() => stored(page)).toEqual({});
    await expect(page.getByRole("link", { name: /Ghi chú họp đầu tuần/ }).first()).toBeVisible();
  });

/** Types into a saved canvas while the server is away; the page stays open. */
async function typedAway(page: Page, during: () => Promise<void> = async () => undefined): Promise<void> {
  await replaceCanvas(page, "Away\nfirst");
  await expectSaved(page);
  await a.server.outage(async () => {
    await replaceCanvas(page, "Away\ntyped while away");
    await expect(notSaved(page)).toBeVisible({ timeout: 15_000 });
    await during();
  });
}

test("canvas text saves itself when the server is back while the editor is open", async () => {
  await typedAway(await (await browser()).tab("/new"));
  await expect.poll(texts, { timeout: 40_000 }).toEqual(["typed while away"]);
});

test("canvas text saves itself when the server is back after the editor was closed", async () => {
  const page = await (await browser()).tab("/new");
  await typedAway(page, async () => {
    await page.getByRole("button", { name: /Library/ }).click();
    await expect(canvasText(page)).toBeHidden();
  });
  await expect.poll(texts, { timeout: 60_000 }).toEqual(["typed while away"]);
  await expect.poll(() => stored(page)).toEqual({});
});

test("an answer that was on its way when the browser closed says that it was not sent", async () => {
  const q = await a.ask(a.claude, "Queue", "When do we switch?");
  const b = await browser(PHONE);
  let page = await b.tab(`/a/${q.thread}`);
  // Removing a Playwright route can let a pending POST through. Hold it in this tab until the browser closes.
  const answer = await page.evaluateHandle((id) => {
    const send = window.fetch;
    const attempt = { started: false };
    window.fetch = (input, init) => {
      if (!String(input).endsWith(`/questions/${id}/answer`)) return send(input, init);
      attempt.started = true;
      return new Promise<Response>(() => undefined);
    };
    return attempt;
  }, q.question);
  await answerBox(page).fill("Monday");
  await card(page).getByRole("button", { name: /^Send/ }).click();
  await page.waitForFunction((attempt) => attempt.started, answer);
  await expect(card(page).getByRole("button", { name: /^Sending/ })).toBeVisible();
  await b.close();
  page = await b.tab(`/a/${q.thread}`);
  await expect(answerBox(page)).toHaveValue("Monday");
  await expect(card(page)).toContainText(/not sent/i);
  expect((await a.waits(a.claude, q.question)).code).toBe(2);
});

test("someone else signing in finds nothing, nor does the first person afterwards", async () => {
  const people = await startPeopleServer();
  try {
    const [ana, ben] = [await people.join("ana", "Ana"), await people.join("ben", "Ben")];
    const b = await browser(DESKTOP, ana.token, people.server.url);
    let page = await b.tab("/new");
    await expect(canvasText(page)).toBeVisible();
    await page.route("**/api/v1/drafts*", (r) => r.abort());
    await replaceCanvas(page, "Ana's plan\nAna's words");
    await expect(notSaved(page)).toBeVisible({ timeout: 15_000 });
    expect(JSON.stringify(await stored(page))).toContain("Ana's words");
    await b.signIn(ben.token);
    page = await b.tab("/new");
    await expect(canvasText(page)).toBeVisible();
    await expect(canvasText(page)).not.toContainText("Ana's");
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

/** A new canvas is typed into without a connection and the browser closed; meanwhile `live` or an older app saves into it. */
async function changedElsewhere(live: boolean): Promise<Page> {
  const b = await browser(PHONE);
  const page = await b.tab("/new");
  await replaceCanvas(page, "Plan\nfirst");
  await expectSaved(page);
  const [d] = (await a.owner.client.call("drafts", {})).drafts;
  await b.context.setOffline(true);
  await replaceCanvas(page, "Plan\nfrom this browser");
  await expect(notSaved(page)).toBeVisible({ timeout: 15_000 });
  await b.close();
  const { revision } = await a.owner.client.call("draft", { params: { id: d!.id } });
  await a.owner.client.call("draft-save", {
    body: { id: d!.id, title: "Plan", body: "from the phone", files: [], revision, ...(live && { live }) },
  });
  return b.tab("/");
}

test("a canvas changed elsewhere meanwhile loses neither text: this browser's is the text, the other's a version", async () => {
  const page = await changedElsewhere(true);
  await expect.poll(texts, { timeout: 15_000 }).toEqual(["from this browser"]);
  expect(await canvasVersions(a.owner.client)).toContain("from the phone");
  await expect.poll(() => stored(page)).toEqual({});
});

test("a new canvas an older app changed meanwhile keeps both lines, for no version holds the other's", async () => {
  const page = await changedElsewhere(false);
  await expect.poll(texts, { timeout: 15_000 }).toEqual(["from this browser\nfrom the phone"]);
  await expect.poll(() => stored(page)).toEqual({});
});

test("signing out deletes the words, also those another tab still shows", async () => {
  const q = await a.ask(a.claude, "Queue", "When do we switch?");
  const b = await browser();
  const one = await b.tab(`/a/${q.thread}`);
  await answerBox(one).fill("secret words");
  const editor = await b.tab("/new");
  await replaceCanvas(editor, "secret title\nsecret canvas");
  await b.context.setOffline(true);
  await replaceCanvas(editor, "secret title\nsecret canvas, not saved");
  await expect(notSaved(editor)).toBeVisible({ timeout: 15_000 });
  await b.context.route("**/api/v1/drafts*", (r) => r.abort());
  await b.context.setOffline(false);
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
  await expect(canvasText(editor)).toBeHidden(slow);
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
  await refuseLongTitle(page);
  await b.close();
  page = await b.tab("/");
  await expect(page.getByText(`is not saved. ${shorten} Open New note to change it.`)).toBeVisible(slow);
  expect(Object.keys(await stored(page))).toHaveLength(1);
});

test("two tabs with one canvas: nothing typed is lost", async () => {
  const b = await browser();
  const one = await b.tab("/new");
  await replaceCanvas(one, "Shared\nstart");
  await expectSaved(one);
  const [d] = (await a.owner.client.call("drafts", {})).drafts;
  const two = await b.tab(`/new/${d!.id}`);
  await expect(canvasText(two)).toContainText("start");
  await b.context.setOffline(true);
  await replaceCanvas(one, "Shared\ntext of tab one");
  await replaceCanvas(two, "Shared\ntext of tab two");
  await expect(notSaved(one)).toBeVisible({ timeout: 15_000 });
  await expect(notSaved(two)).toBeVisible({ timeout: 15_000 });
  expect(Object.keys(await stored(one))).toHaveLength(2);
  await b.close();
  const page = await b.tab("/");
  // One tab's line is the text now, the other's a version of the canvas.
  const all = async () => [...(await texts()), ...(await canvasVersions(a.owner.client))].join("\n");
  await expect.poll(all, { timeout: 15_000 }).toContain("text of tab one");
  await expect.poll(all).toContain("text of tab two");
  await expect.poll(() => stored(page)).toEqual({});
});
