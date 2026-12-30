import { openPost, postAsking } from "../src/ask.ts";
import { expect, test } from "../src/fixtures.ts";
import { exampleData } from "../src/seed.ts";

// Questions sent with a post, answered together: the real CLI asks, the web app queues and sends, the CLI reads.
// Its sessions post their own artifacts, so nothing here touches the seeded ones.

interface Posted {
  thread: string;
  post: string;
  questions: string[];
}

const recommended = {
  text: "Which rate do invoices use?",
  choices: ["Fixed", "The bank's"],
  recommend: "Fixed",
  reason: "One rate a month.",
};

test("answers wait in the queue and reach the agent together", async ({ app, page }) => {
  const agent = app.agent("s1");
  const data = await exampleData("plan");
  const part = Object.keys(data)[0]!;
  const ask = [
    { key: "rate", ...recommended },
    { key: "refund", text: "Refund in the old system?", choices: ["Yes", "No"], at: part },
    { key: "words", text: "May support say this?", proposal: "Your next invoice looks **different**.", at: part },
    { key: "logs", text: "Keep the old logs?", choices: ["Yes", "No"] },
  ];
  const posted = await agent.json<Posted>([
    ...["post", "--new", "--title", "Billing cutover", "--template", "plan", "--data", JSON.stringify(data)],
    ...["--ask", JSON.stringify(ask)],
  ]);
  expect(posted.questions).toHaveLength(4);

  await page.goto(`/a/${posted.thread}`);
  const bar = page.getByRole("group", { name: "Questions" });
  await expect(bar).toContainText("1 of 4 · 4 left");
  await page.getByRole("radio", { name: /Fixed.*Recommended/ }).click();
  await page.locator("#requests").getByRole("button", { name: "Add to queue" }).click();
  await expect(bar).toContainText("1 waiting");

  // The next ones are at the part they are about.
  await bar.getByRole("button", { name: "Next open question" }).click();
  await page.locator("#requests").getByRole("button", { name: "Skip" }).click();
  await expect(bar).toContainText("2 left");
  // Pressing Skip scrolls as far as each engine likes, and the bar names what is on screen.
  await page.evaluate(() => scrollTo(0, 0));
  await expect(bar).toContainText("2 of 4");
  await bar.getByRole("button", { name: "Next open question" }).click();
  const placed = page.locator(".cz-place");
  await expect(placed).toContainText("Refund in the old system?");
  await placed.getByRole("radio", { name: "No" }).click();
  await placed.getByRole("button", { name: "Add to queue" }).click();
  await bar.getByRole("button", { name: "Next open question" }).click();
  await placed.getByRole("radio", { name: "Change" }).click();
  await placed.getByRole("textbox", { name: "The new wording" }).fill("Your invoice changes in May.");
  await placed.getByRole("textbox", { name: "Add a reason…" }).fill("Says when");
  await placed.getByRole("button", { name: "Add to queue" }).click();

  // What waits is still there after a reload, and the agent has none of it.
  await page.reload();
  await expect(bar).toContainText("3 waiting");
  await bar.getByRole("button", { name: "Send all" }).click();
  await expect(app.toast("Sent to Claude Code")).toBeVisible();

  // A plan also asks for your OK, and the agent waits for that too.
  await page.getByRole("button", { name: "Approve", exact: true }).click();
  const got = await agent.run(["wait", posted.post, "--timeout", "5s", "--json"]);
  expect(got.code, got.stderr).toBe(0);
  const items = (JSON.parse(got.stdout) as { items: { key: string; answer: Record<string, unknown> }[] }).items;
  const by = Object.fromEntries(items.map((i) => [i.key, i.answer]));
  expect(by.rate).toMatchObject({ choice: "Fixed" });
  expect(by.refund).toMatchObject({ choice: "No" });
  expect(by.words).toMatchObject({ decision: "change", text: "Your invoice changes in May.", note: "Says when" });
  expect(by.logs).toMatchObject({ skipped: true });
  // The page knows them too.
  await expect(page.getByText("You changed it · “Your invoice changes in May.” · “Says when”")).toBeVisible();
});

test("a new version leaves an unfinished review comment to copy until discarded", async ({ app, page }) => {
  const first = await postAsking(app, [], { review: true });
  await openPost(page, first);
  await page.getByRole("button", { name: "Add a comment" }).click();
  const dialog = page.getByRole("dialog", { name: "Add a comment" });
  const part = dialog.locator(".cz-parts button").first();
  const label = await part.innerText();
  await part.click();
  await dialog.getByRole("textbox").fill("Keep “Friday”");
  await postAsking(app, [], { artifact: first.thread, title: "Updated report" });
  const card = page.getByRole("region", { name: "Not sent Your comment" });
  await expect(dialog).toBeHidden();
  await expect(card.getByRole("textbox")).toHaveValue(`${label}: Keep “Friday”`);
  await page.reload();
  await expect(card.getByRole("textbox")).toHaveValue(`${label}: Keep “Friday”`);
  await card.getByRole("button", { name: "Discard" }).click();
  await expect(card).toHaveCount(0);
  await page.reload();
  await expect(page.getByRole("tab", { name: /Version 2/ })).toBeVisible();
  await expect(card).toHaveCount(0);
});

test("comments collected in a review go with Approve", async ({ app, page }) => {
  const agent = app.agent("s1");
  const data = JSON.stringify(await exampleData("plan"));
  const posted = await agent.json<Posted>(["post", "--new", "--title", "Menu copy", "--template", "plan", "--data", data, "--review"]);
  await page.goto(`/a/${posted.thread}`);
  const review = app.card(/wants your OK/);
  for (const text of ["Shorter title", "Drop the last line"]) {
    await review.getByRole("button", { name: "Add a comment" }).click();
    await app.dialog().getByRole("textbox").fill(text);
    await app.dialog().getByRole("button", { name: "Add to queue" }).click();
  }
  await expect(review).toContainText("Sends 2 comments");
  await review.getByRole("button", { name: "Approve", exact: true }).click();
  await expect(app.toast("Sent to Claude Code")).toBeVisible();
  const inbox = await agent.run(["inbox", "--json"]);
  expect(inbox.stdout).toContain("Shorter title");
  expect(inbox.stdout).toContain("Drop the last line");
  expect(inbox.stdout).toContain("approve");
});

test("a question the agent takes back says so while you read", async ({ app, page }) => {
  const agent = app.agent("s1");
  const data = JSON.stringify(await exampleData("plan"));
  const ask = JSON.stringify([recommended, { text: "Keep the old logs?", choices: ["Yes", "No"] }]);
  const args = ["post", "--new", "--title", "Logs", "--template", "plan", "--data", data, "--ask", ask];
  const posted = await agent.json<Posted>(args);
  await page.goto(`/a/${posted.thread}`);
  const bar = page.getByRole("group", { name: "Questions" });
  await expect(bar).toContainText("2 left");
  await agent.json(["withdraw", posted.questions[0]!]);
  await expect(page.getByText(/Claude Code took this question back/)).toBeVisible();
  await expect(bar).toContainText("1 left");
});

test("Next after Skip goes to the question on screen, not past it", async ({ app, page }) => {
  const data = await exampleData("plan");
  const [first, last] = [Object.keys(data)[0]!, Object.keys(data).at(-1)!];
  const ask = JSON.stringify([
    { text: "Which rate?", choices: ["Fixed", "Other"] },
    { text: "Which day?", choices: ["Monday", "Friday"], at: first },
    { text: "Who watches it?", choices: ["Lan", "Minh"], at: last },
  ]);
  const summary = Array.from({ length: 30 }, (_, i) => `Line ${i + 1} of the plan.`).join("\n\n");
  const args = ["post", "--new", "--title", "Skipped plan", "--template", "plan", "--summary", summary];
  const posted = await app.agent("s1").json<Posted>([...args, "--data", JSON.stringify(data), "--ask", ask]);
  await page.goto(`/a/${posted.thread}`);
  const bar = page.getByRole("group", { name: "Questions" });
  await page.locator("#requests").getByRole("button", { name: "Skip" }).click();
  await expect(bar).toContainText("2 left");
  await page.getByText("Which day?").evaluate((el) => window.scrollBy({ top: el.getBoundingClientRect().top - 300, behavior: "instant" }));
  await expect(bar).toContainText("2 of 3");
  const next = bar.getByRole("button", { name: "Next open question" });
  await next.click();
  await expect(page.locator("[data-question]:focus-within")).toContainText("Which day?");
  await next.click();
  await expect(page.locator("[data-question]:focus-within")).toContainText("Who watches it?");
});

test("the bar names the question on screen while you scroll", async ({ app, page }) => {
  const agent = app.agent("s1");
  const data = await exampleData("plan");
  const parts = Object.keys(data);
  const long = Array.from({ length: 60 }, (_, i) => `Line ${i + 1} of the plan.`).join("\n\n");
  const [first, last] = [parts[0]!, parts.at(-1)!];
  const ask = JSON.stringify([
    { text: "Which rate?", choices: ["Fixed", "Other"] },
    { text: "Which day?", choices: ["Monday", "Friday"], at: first },
    { text: "Who watches it?", choices: ["Lan", "Minh"], at: last },
  ]);
  const args = ["post", "--new", "--title", "Long plan", "--template", "plan", "--summary", long];
  const posted = await agent.json<Posted>([...args, "--data", JSON.stringify(data), "--ask", ask]);
  await page.goto(`/a/${posted.thread}`);
  const bar = page.getByRole("group", { name: "Questions" });
  await expect(bar).toContainText("1 of 3");
  const scrollTo = (text: string) =>
    page.getByText(text).evaluate((el) => window.scrollBy({ top: el.getBoundingClientRect().top - 300, behavior: "instant" }));
  await scrollTo("Which day?");
  await expect(bar).toContainText("2 of 3");
  await page.evaluate(() => window.scrollTo({ top: document.documentElement.scrollHeight, behavior: "instant" }));
  await expect(bar).toContainText("3 of 3");
  await page.evaluate(() => window.scrollTo({ top: 0, behavior: "instant" }));
  await expect(bar).toContainText("1 of 3");
  await expect(page.locator(".cz-place")).toHaveCount(2);
});

test("Approve open proposals waits for Send all, and leaves the rest alone", async ({ app, page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const posted = await postAsking(app, [
    { key: "name", text: "Name?", proposal: "Call it Sync." },
    { key: "colour", text: "Colour?", proposal: "Blue." },
    { key: "price", text: "Price?", proposal: "Free." },
    { key: "gone", text: "Logo?", proposal: "A fox." },
    { key: "logs", ...recommended },
  ]);
  await openPost(page, posted);
  const bar = page.getByRole("group", { name: "Questions" });
  // You reject the first one yourself.
  await page.getByRole("radio", { name: "Reject" }).click();
  await page.getByRole("button", { name: "Add to queue" }).click();
  await bar.getByRole("button", { name: /left/ }).click();
  const list = app.dialog("Questions");
  await expect(list.getByRole("button", { name: "Approve open proposals (3)" })).toBeVisible();
  await app.agent("s1").json(["withdraw", posted.questions[3]!]);
  const approve = list.getByRole("button", { name: "Approve open proposals (2)" });
  await expect(approve).toBeVisible();
  // Send all comes up when nothing waited; a double click must not reach it.
  await approve.dblclick();
  await expect(list).toContainText("2 approved, not sent yet");
  expect(await list.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
  await list.getByRole("button", { name: "Undo" }).click();
  await approve.click();
  await expect(list.getByRole("button", { name: /^Remove:/ })).toHaveCount(3);
  await list.getByRole("button", { name: "Send all" }).click();
  await expect(app.toast("Sent to Claude Code")).toBeVisible();
  const got = await app.agent("s1").run(["wait", posted.post, "--timeout", "1s", "--json"]);
  const items = (JSON.parse(got.stdout) as { items: { key: string; answer?: Record<string, unknown> }[] }).items;
  const by = Object.fromEntries(items.map((i) => [i.key, i.answer?.decision]));
  expect(by).toMatchObject({ name: "reject", colour: "approve", price: "approve" });
  expect(by.logs).toBeUndefined();
  expect(by.gone).toBeUndefined();
});

test("a double click on Use recommended approves no proposal, also in a scrolled list", async ({ app, page }) => {
  await page.setViewportSize({ width: 390, height: 667 });
  const plain = [1, 2, 3].map((n) => ({ text: `Plain ${n}?`, choices: ["A", "B"], recommend: "A" }));
  // The list is long: what is added on top keeps the rest in place, and the next button comes under the pointer.
  const long = Array.from({ length: 6 }, (_, i) => ({ text: `Own ${i}? ${"Long words to read. ".repeat(15)}`, proposal: "Yes." }));
  const posted = await postAsking(app, [...plain, ...long]);
  await openPost(page, posted);
  await page.getByRole("group", { name: "Questions" }).getByRole("button", { name: /left/ }).click();
  const list = app.dialog("Questions");
  await list.getByRole("button", { name: "Approve open proposals (6)" }).click();
  for (const n of [4, 5]) await list.getByRole("button", { name: new RegExp(`^Remove: Own ${n}`) }).click();
  const use = list.getByRole("button", { name: "Use recommended for the rest (3)" });
  // Held back for a moment after the press above.
  await expect(use).toBeEnabled();
  await use.scrollIntoViewIfNeeded();
  const b = (await use.boundingBox())!;
  await page.mouse.dblclick(b.x + b.width / 2, b.y + b.height / 2, { delay: 40 });
  await expect(list.getByRole("button", { name: /^Remove: Plain/ })).toHaveCount(3);
  await expect(list.getByRole("button", { name: /^Remove: Own/ })).toHaveCount(4);
});
