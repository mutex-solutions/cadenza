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
