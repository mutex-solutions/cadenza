import { expect, test } from "../src/fixtures.ts";

// What you still see and hear after you answered an agent: Undo on a no it waits for, and the reasons of a question.

test("Undo at once: the agent that waits hears only the yes", async ({ page, app, cadenza }) => {
  const title = "Release plan";
  const { request, row } = await askToPublish({ page, app, cadenza }, "undo-no-at-once", title);
  const heard = app.agent("s3").run(["wait", request, "--timeout", "25s"]);
  await row.getByRole("button", { name: "Don't allow" }).click();
  await page.getByRole("button", { name: "Undo", exact: true }).click();
  await row.getByRole("button", { name: "Allow publishing" }).click();
  const answer = await heard;
  expect(answer.code, `the agent heard: ${answer.stdout}`).toBe(0);
});

test("a late Undo says that the agent may have heard the no", async ({ page, app, cadenza }) => {
  await page.clock.install();
  const { row } = await askToPublish({ page, app, cadenza }, "undo-no-late", "Release notes");
  await row.getByRole("button", { name: "Don't allow" }).click();
  // The message stays while the pointer is on it.
  const undo = page.getByRole("button", { name: "Undo", exact: true });
  await undo.hover();
  await page.clock.fastForward(12_000);
  await undo.click();
  await expect(app.toast(/It waits for you again\. Codex may have heard no already/)).toBeVisible();
  await expect(row.getByRole("button", { name: "Allow publishing" })).toBeVisible();
});

test("an answered question opens to why it was asked and what each answer meant", async ({ page, app }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  const id = await app.arrive("reasons-stay", { session: "s1", title: "Deploy the parser", template: "plan" });
  const { post } = await app
    .agent("s1")
    .json<{ post: string }>([
      ...["post", "--artifact", id, "--title", "Deploy the parser", "--template", "plan"],
      ...["--data", '{"goal":"Ship it","steps":[{"text":"Deploy"}]}'],
    ]);
  const link = `https://ci.example.com/${"a".repeat(140)}`;
  const reasons = ["--why", `All tests pass: ${link}`, "--if-yes", "I deploy to every server", "--if-no", "I wait until Monday"];
  await app.agent("s1").json(["ask", "Ship it tonight?", "--about", post, ...reasons]);
  await page.goto(`/a/${id}`);
  const question = page.locator(".cz-ask-q").filter({ hasText: "Ship it tonight?" });
  await expect(question).toContainText("I wait until Monday");
  // A long link stays inside the card.
  expect(await question.evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0);
  await page.getByPlaceholder("Your answer").fill("Yes");
  await page.getByRole("button", { name: "Send" }).click();
  const answered = page.getByRole("region").filter({ hasText: "You answered" });
  const hidden = () => answered.locator(".cz-asked").evaluate((e) => e.scrollHeight - e.clientHeight);
  expect(await hidden()).toBeGreaterThan(1);
  await answered.getByRole("button", { name: "Show all" }).click();
  expect(await hidden()).toBeLessThanOrEqual(1);
  await expect(answered.getByText("I wait until Monday")).toBeInViewport();
});

type Fixtures = Pick<Parameters<Parameters<typeof test>[2]>[0], "page" | "app" | "cadenza">;

/** Codex asks to publish what Claude Code made, and Shared with you shows it. */
async function askToPublish({ page, app, cadenza }: Fixtures, key: string, title: string) {
  const { client } = cadenza.owner;
  const id = await app.arrive(key, { session: "s1", title, template: "plan" });
  const { machines } = await client.call("machines");
  await client.call("grant-add", {
    body: { artifact_id: id, scope: "machine", subject_id: machines.find((m) => m.name === "macbook")!.id },
  });
  // An agent asks only where agents may not publish: the switch is off just while it asks.
  const { hosts } = await client.call("share-hosts");
  const host = hosts.find((h) => h.name === "Mutex share")!;
  await client.call("share-host-set", { params: { id: host.id }, body: { agents_may_publish: false } });
  const asked = await app.agent("s3").run(["share", id, "--to", "Mutex share"]);
  await client.call("share-host-set", { params: { id: host.id }, body: { agents_may_publish: host.agents_may_publish } });
  expect(asked.code, asked.stderr).toBe(2);
  await page.goto("/shared");
  const { request_id: request } = JSON.parse(asked.stdout) as { request_id: string };
  return { request, row: page.getByRole("listitem").filter({ hasText: title }) };
}
