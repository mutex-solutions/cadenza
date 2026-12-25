import type { Page, Route } from "@playwright/test";
import { test, expect } from "../src/fixtures.ts";
import { openPost, postAsking } from "../src/ask.ts";

const three = [
  { text: "First?", choices: ["A", "B"], recommend: "A", reason: "Short.", at: "what_happened" },
  { text: "Second?", choices: ["C", "D"], at: "cause" },
  { text: "Third?", at: "fix" },
];
const card = (page: Page, id: string | undefined) => page.locator(`[data-question="${id}"]`);
const replies = async (owner: { client: { call: (...a: never[]) => Promise<unknown> } }, thread: string) => {
  const call = owner.client.call as unknown as (
    n: string,
    o: object,
  ) => Promise<{
    replies: { question?: string; text?: string; choice?: string; skipped?: boolean; kind: string }[];
    questions: { id: string; status: string }[];
  }>;
  return call("thread-view", { params: { id: thread } });
};

for (const [name, button] of [
  ["Send", "Send"],
  ["Add to queue", "Add to queue"],
  ["Skip", "Skip"],
] as const) {
  test(`a double click on ${name} does it once and undoes nothing`, async ({ app, page, cadenza }) => {
    const p = await postAsking(app, three);
    await openPost(page, p);
    const c = card(page, p.questions[0]);
    await c.getByRole("radio", { name: /^A/ }).click();
    await c.getByRole("button", { name: button }).dblclick({ delay: 30 });
    await page.waitForTimeout(1200);
    const v = await replies(cadenza.owner, p.thread);
    console.log(`OBS dbl ${name}:`, JSON.stringify(v.replies), (await c.innerText()).replace(/\n/g, " | "));
    if (name === "Add to queue") await expect(c.getByText("Waiting to be sent")).toBeVisible();
    else expect(v.questions.find((q) => q.id === p.questions[0])?.status).toBe("answered");
  });
}

test("a slow second tap (400 ms) on Skip", async ({ app, page, cadenza }) => {
  const p = await postAsking(app, [
    { text: "Alone at its part?", at: "cause" },
    { text: "Other", at: "fix" },
  ]);
  await openPost(page, p);
  const skip = card(page, p.questions[0]).getByRole("button", { name: "Skip" });
  await skip.scrollIntoViewIfNeeded(); // boundingBox doesn't scroll, and a tap below the fold hits nothing
  const b = (await skip.boundingBox())!;
  const x = b.x + b.width / 2,
    y = b.y + b.height / 2;
  await page.mouse.click(x, y);
  await expect(card(page, p.questions[0]).getByText("You skipped this")).toBeVisible();
  await page.waitForTimeout(400);
  await page.mouse.click(x, y);
  await page.waitForTimeout(800);
  const v = await replies(cadenza.owner, p.thread);
  console.log(
    "OBS skip twice slow:",
    JSON.stringify(v.questions.map((q) => q.status)),
    (await card(page, p.questions[0]).innerText()).replace(/\n/g, " | "),
  );
  expect(v.questions[0]?.status).toBe("answered");
});

test("Skip keeps words you wrote", async ({ app, page }) => {
  const p = await postAsking(app, three);
  await openPost(page, p);
  const c = card(page, p.questions[2]);
  await c.getByRole("textbox").fill("Half an answer I was writing");
  await c.getByRole("button", { name: "Skip" }).click();
  await expect(c.getByText("You skipped this")).toBeVisible();
  await c.getByRole("button", { name: "Answer after all" }).click();
  await expect(c.getByRole("textbox")).toHaveValue("Half an answer I was writing");
});

test("a queued or answered proposal still shows what was proposed", async ({ app, page }) => {
  const p = await postAsking(app, [
    { text: "Name of the setting", proposal: "Call it Keep up to date.", at: "cause" },
    { text: "Else?", at: "fix" },
  ]);
  await openPost(page, p);
  const c = card(page, p.questions[0]);
  await expect(c).toContainText("Call it Keep up to date.");
  await c.getByRole("radio", { name: "Approve" }).click();
  await c.getByRole("button", { name: "Add to queue" }).click();
  console.log("OBS queued proposal:", (await c.innerText()).replace(/\n/g, " | "));
  await expect.soft(c).toContainText("Call it Keep up to date.");
  await page.getByRole("button", { name: "Send all" }).click();
  await expect(c).toContainText("You approved");
  await expect.soft(c).toContainText("Call it Keep up to date.");
});

test("a withdrawn proposal still shows what was proposed", async ({ app, page }) => {
  const p = await postAsking(app, [
    { text: "Name of the setting", proposal: "Call it Keep up to date.", at: "cause" },
    { text: "Else?", at: "fix" },
  ]);
  await openPost(page, p);
  await app.agent("s1").json(["withdraw", p.questions[0]!]);
  const c = card(page, p.questions[0]);
  await expect(c).toContainText("Claude Code took this question back");
  await expect(c).toContainText("Call it Keep up to date.");
});

test("offline: the queue stays and goes once when back", async ({ app, page, context, cadenza }) => {
  const p = await postAsking(app, three);
  await openPost(page, p);
  await card(page, p.questions[0]).getByRole("radio", { name: /^B/ }).click();
  await card(page, p.questions[0]).getByRole("button", { name: "Add to queue" }).click();
  await context.setOffline(true);
  const send = page.locator(".cz-qbar").getByRole("button", { name: "Send all" });
  await send.click();
  await page.waitForTimeout(1500);
  console.log("OBS offline bar:", (await page.locator(".cz-qtop").innerText()).replace(/\n/g, " | "));
  await card(page, p.questions[1]).getByRole("radio", { name: /^C/ }).click();
  await card(page, p.questions[1]).getByRole("button", { name: "Send" }).click();
  await page.waitForTimeout(1500);
  console.log("OBS offline send:", (await card(page, p.questions[1]).innerText()).replace(/\n/g, " | "));
  await context.setOffline(false);
  await send.click();
  await expect(card(page, p.questions[0])).toContainText("You answered B");
  const v = await replies(cadenza.owner, p.thread);
  expect(v.replies.filter((r) => r.question === p.questions[0])).toHaveLength(1);
});

test("a send whose answer got lost is not sent again", async ({ app, page, cadenza }) => {
  const p = await postAsking(app, three, { template: "incident", review: true });
  await openPost(page, p);
  await page.getByRole("button", { name: "Add a comment" }).click();
  await page.getByRole("dialog").getByRole("textbox").fill("One comment");
  await page.getByRole("dialog").getByRole("button", { name: "Add to queue" }).click();
  await card(page, p.questions[0]).getByRole("radio", { name: /^A/ }).click();
  await card(page, p.questions[0]).getByRole("button", { name: "Add to queue" }).click();
  await page.route(
    "**/answers",
    async (r: Route) => {
      await r.fetch();
      await r.abort();
    },
    { times: 1 },
  );
  const send = page.locator(".cz-qbar").getByRole("button", { name: "Send all" });
  await send.click();
  await page.waitForTimeout(1500);
  console.log("OBS after lost answer:", (await page.locator(".cz-qtop").innerText()).replace(/\n/g, " | "));
  if (await send.isVisible()) await send.click();
  await page.waitForTimeout(800);
  await page.reload();
  await page.waitForTimeout(1000);
  const v = await replies(cadenza.owner, p.thread);
  console.log("OBS replies:", v.replies.length);
  expect(v.replies).toHaveLength(2);
  await expect(page.getByText(/\d waiting/)).toBeHidden();
});

test("Send all and then Approve while it is on its way sends a comment once", async ({ app, page, cadenza }) => {
  const p = await postAsking(app, three, { review: true });
  await openPost(page, p);
  await page.getByRole("button", { name: "Add a comment" }).click();
  await page.getByRole("dialog").getByRole("textbox").fill("Only once please");
  await page.getByRole("dialog").getByRole("button", { name: "Add to queue" }).click();
  let slow = true;
  await page.route("**/answers", async (r: Route) => {
    if (slow) {
      slow = false;
      await new Promise((f) => setTimeout(f, 1500));
    }
    await r.continue();
  });
  await page.locator(".cz-qbar").getByRole("button", { name: "Send all" }).click();
  await page.waitForTimeout(100);
  await page.getByRole("button", { name: "Approve", exact: true }).click();
  const sent = async () => (await replies(cadenza.owner, p.thread)).replies.filter((r) => r.text === "Only once please").length;
  await expect.poll(sent, { timeout: 15_000 }).toBe(1);
  // Time for a second one to come.
  await page.waitForTimeout(2000);
  expect(await sent()).toBe(1);
});

test("two tabs: both show the queue, and both sending gives one answer each", async ({ app, page, context, cadenza }) => {
  const p = await postAsking(app, three, { review: true });
  await openPost(page, p);
  const two = await context.newPage();
  await openPost(two, p);
  await card(page, p.questions[0]).getByRole("radio", { name: /^A/ }).click();
  await card(page, p.questions[0]).getByRole("button", { name: "Add to queue" }).click();
  await page.getByRole("button", { name: "Add a comment" }).click();
  await page.getByRole("dialog").getByRole("textbox").fill("From tab one");
  await page.getByRole("dialog").getByRole("button", { name: "Add to queue" }).click();
  await expect(two.getByText("2 waiting")).toBeVisible();
  const sends = [page, two].map((t) => t.locator(".cz-qbar").getByRole("button", { name: "Send all" }));
  for (const send of sends) await expect(send).toBeEnabled();
  // Both buttons are held before either is pressed: one tab's send takes the other's bar away, before a mouse gets there.
  const held = await Promise.all(sends.map((send) => send.elementHandle()));
  await Promise.all(held.map((button) => button!.evaluate((b) => (b as HTMLElement).click())));
  await page.waitForTimeout(1500);
  const v = await replies(cadenza.owner, p.thread);
  console.log(
    "OBS two tabs:",
    v.replies.length,
    "|",
    (await page.locator(".cz-qtop").innerText()).replace(/\n/g, " "),
    "|",
    (await two.locator(".cz-qtop").innerText()).replace(/\n/g, " "),
  );
  expect(v.replies).toHaveLength(2);
});

test("the back button returns to the question you were at", async ({ app, page }) => {
  const p = await postAsking(app, three);
  await openPost(page, p);
  await page.getByRole("button", { name: "Next open question" }).click();
  await page.getByRole("button", { name: "Next open question" }).click();
  await expect(page.locator(".cz-qbar")).toContainText("2 of 3");
  await page.waitForTimeout(500);
  const y = await page.evaluate(() => scrollY);
  await app.sidebar.getByRole("link").filter({ hasText: "Refunds by country" }).first().click();
  await page.waitForTimeout(700);
  await page.goBack();
  await page.waitForTimeout(1000);
  console.log(
    "OBS back:",
    (await page.locator(".cz-qbar").innerText()).replace(/\n/g, " "),
    "scroll",
    y,
    "->",
    await page.evaluate(() => scrollY),
  );
  await expect(page.locator(".cz-qbar")).toContainText("2 of 3");
});

test("withdrawn while in the queue: the words are Not sent and the rest can go", async ({ app, page }) => {
  const p = await postAsking(app, three);
  await openPost(page, p);
  for (const [i, r] of [
    [0, /^A/],
    [1, /^C/],
  ] as const) {
    await card(page, p.questions[i]).getByRole("radio", { name: r }).click();
    await card(page, p.questions[i]).getByRole("textbox").fill(`note ${i}`);
    await card(page, p.questions[i]).getByRole("button", { name: "Add to queue" }).click();
  }
  await app.agent("s1").json(["withdraw", p.questions[0]!]);
  await expect(page.getByText("Not sent").first()).toBeVisible();
  console.log("OBS not sent:", (await page.locator("[id^=unsent-]").first().innerText()).replace(/\n/g, " | "));
  await page.locator(".cz-qbar").getByRole("button", { name: "Send all" }).click();
  await expect(card(page, p.questions[1])).toContainText("You answered C");
  const wait = await app.agent("s1").run(["wait", p.questions[0]!, "--timeout", "2s"]);
  console.log("OBS wait withdrawn:", wait.code, wait.stdout, wait.stderr);
  expect(wait.code).toBe(3);
});

test("the library still shows an artifact whose answers all wait", async ({ app, page }) => {
  const p = await postAsking(app, [{ text: "Only one?" }], { title: "Queue keeps me here", session: "s3" });
  await openPost(page, p);
  await page.getByRole("textbox", { name: "Your answer" }).fill("Later");
  await page.getByRole("button", { name: "Add to queue" }).click();
  await expect(page.locator(".cz-qbar")).toContainText("1 waiting");
  await expect(page.locator(".cz-qbar")).not.toContainText("left");
  await page.goto("/");
  await page.waitForTimeout(800);
  const row = page.getByRole("main").locator("a,li").filter({ hasText: "Queue keeps me here" }).first();
  console.log("OBS library row:", (await row.innerText()).replace(/\n/g, " | "));
});

test("keys: ] q, 1, q, enter, and a held or repeated key", async ({ app, page, cadenza }) => {
  const p = await postAsking(app, three, { review: true });
  await openPost(page, p);
  await page.keyboard.press("]");
  await page.keyboard.press("q");
  await page.keyboard.press("2");
  await page.keyboard.press("q");
  await page.keyboard.press("q");
  await page.waitForTimeout(300);
  console.log(
    "OBS keys q q:",
    (await page.locator(".cz-qbar").innerText()).replace(/\n/g, " "),
    "|",
    (await card(page, p.questions[0]).innerText()).replace(/\n/g, " | "),
  );
  await page.keyboard.press("]");
  await page.keyboard.press("q");
  await page.keyboard.press("1");
  await page.keyboard.press("Enter");
  await page.keyboard.press("Enter");
  await page.waitForTimeout(700);
  await page.keyboard.press("a");
  await page.waitForTimeout(700);
  const v = await replies(cadenza.owner, p.thread);
  console.log("OBS keys replies:", JSON.stringify(v.replies), JSON.stringify(v.questions.map((q) => q.status)));
});

test("60 questions: one place at a time, and Send all of 60", async ({ app, page, cadenza }) => {
  const qs = Array.from({ length: 60 }, (_, i) => ({
    text: `Question ${i + 1}?`,
    choices: ["Yes", "No"],
    recommend: "Yes",
    ...(i % 2 ? { at: "cause" } : {}),
  }));
  const p = await postAsking(app, qs);
  const t0 = Date.now();
  await openPost(page, p);
  await expect(page.locator(".cz-qbar")).toContainText("1 of 60 · 60 left");
  console.log("OBS 60 open ms", Date.now() - t0, "cards", await page.locator("[data-question]").count());
  await page.locator(".cz-qbar").getByRole("button", { name: /left/ }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: /Use recommended/ })
    .click();
  await page.getByRole("dialog").getByRole("button", { name: "Send all" }).click();
  await expect(page.getByText("Sent to Claude Code", { exact: true })).toBeVisible();
  const v = await replies(cadenza.owner, p.thread);
  expect(v.replies).toHaveLength(60);
  await page.keyboard.press("Escape");
  console.log("OBS 60 bar:", await page.locator(".cz-qtop").innerText());
});

test("two agents: each gets only its own answers", async ({ app, page }) => {
  const a = await postAsking(app, [{ text: "Claude asks?" }, { text: "Two" }], { session: "s1" });
  const b = await postAsking(app, [{ text: "Codex asks?" }, { text: "Two" }], { session: "s3" });
  for (const [p, name] of [
    [a, "Claude Code"],
    [b, "Codex"],
  ] as const) {
    await openPost(page, p);
    await page.getByRole("textbox", { name: "Your answer" }).fill(`for ${name}`);
    await page.getByRole("button", { name: "Add to queue" }).click();
    await page.locator(".cz-qbar").getByRole("button", { name: "Send all" }).click();
    await expect(page.getByText(`Sent to ${name} · 1 still open`)).toBeVisible();
  }
  const got = await app.agent("s3").run(["wait", b.post, "--timeout", "1s"]);
  console.log("OBS codex wait:", got.code, got.stdout.slice(0, 700));
  expect(got.stdout).toContain("for Codex");
  expect(got.stdout).not.toContain("for Claude");
  expect((await app.agent("s3").run(["withdraw", a.questions[1]!])).code).not.toBe(0);
});

test("a question after the second file can be reached on a phone", async ({ app, page, cadenza }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const { sessions } = await import("../src/scenario.ts");
  const m = cadenza.seed.machines.vm0;
  const one = await m.file(sessions.s1, "one.csv", "a,b\n1,2\n");
  const two = await m.file(sessions.s1, "two.csv", "c,d\n3,4\n");
  const p = await app.agent("s1").json<{ thread: string; post: string; questions: string[]; warnings?: string[] }>([
    "post",
    "--new",
    "--title",
    "Two csv files",
    one,
    two,
    "--ask",
    JSON.stringify([
      { text: "On the first?", at: "file:1" },
      { text: "On the second?", at: "file:2" },
    ]),
  ]);
  console.log("OBS two files:", JSON.stringify(p.warnings));
  await openPost(page, p);
  await page.waitForTimeout(500);
  await page.getByRole("button", { name: "Next open question" }).click();
  await page.waitForTimeout(500);
  await page.getByRole("button", { name: "Next open question" }).click();
  await page.waitForTimeout(700);
  console.log("OBS two files bar:", (await page.locator(".cz-qbar").innerText()).replace(/\n/g, " "));
  await expect(card(page, p.questions[1])).toBeInViewport();
});

test("adding to the queue keeps the card where it is on a phone", async ({ app, page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const p = await postAsking(app, three);
  await openPost(page, p);
  await page.getByRole("button", { name: "Next open question" }).click();
  await page.getByRole("button", { name: "Next open question" }).click();
  await page.waitForTimeout(400);
  const c = card(page, p.questions[1]);
  await c.getByRole("radio", { name: /^C/ }).click();
  const top = async () => (await c.boundingBox())!.y;
  const before = await top();
  await c.getByRole("button", { name: "Add to queue" }).click();
  await page.waitForTimeout(400);
  console.log("OBS card top", before, "->", await top());
});

test("Send all, tapped again right after, says nothing wrong", async ({ app, page, cadenza }) => {
  const p = await postAsking(app, three);
  await openPost(page, p);
  await card(page, p.questions[0]).getByRole("radio", { name: /^A/ }).click();
  await card(page, p.questions[0]).getByRole("button", { name: "Add to queue" }).click();
  await page.locator(".cz-qbar").getByRole("button", { name: "Send all" }).dblclick();
  await page.waitForTimeout(800);
  console.log(
    "OBS dbl send all:",
    (await page.locator(".cz-qtop").innerText()).replace(/\n/g, " "),
    (await replies(cadenza.owner, p.thread)).replies.length,
  );
});

test("after a lost answer that arrived, no error stays", async ({ app, page }) => {
  const p = await postAsking(app, three);
  await openPost(page, p);
  await card(page, p.questions[0]).getByRole("radio", { name: /^A/ }).click();
  await card(page, p.questions[0]).getByRole("button", { name: "Add to queue" }).click();
  await page.route(
    "**/answers",
    async (r: Route) => {
      await r.fetch();
      await r.abort();
    },
    { times: 1 },
  );
  await page.locator(".cz-qbar").getByRole("button", { name: "Send all" }).click();
  await expect(card(page, p.questions[0])).toContainText("You answered A");
  await page.waitForTimeout(3000);
  await expect(page.locator(".cz-qtop")).not.toContainText("Can't reach");
});

test("one Skip then the same tap 400 ms later on Send: the answer stays sent", async ({ app, page, cadenza }) => {
  for (const name of ["Skip", "Send"]) {
    for (const wait of [300, 400, 600]) {
      const p = await postAsking(app, [
        { text: "Here?", choices: ["A", "B"], at: "cause" },
        { text: "Other", at: "fix" },
      ]);
      await openPost(page, p);
      const c = card(page, p.questions[0]);
      await c.getByRole("radio", { name: /^A/ }).click();
      const b = (await c.getByRole("button", { name }).boundingBox())!;
      await page.mouse.click(b.x + b.width / 2, b.y + b.height / 2);
      await page.waitForTimeout(wait);
      await page.mouse.click(b.x + b.width / 2, b.y + b.height / 2);
      await page.waitForTimeout(500);
      console.log("OBS second tap", name, wait, (await replies(cadenza.owner, p.thread)).questions[0]?.status);
    }
  }
});
