// Two people in one artifact, each in a browser of their own: who answered, who was first, and what each may change.
import { canvasText, makeCanvas, newVersion } from "../src/canvas.ts";
import { expect, peopleTest } from "../src/fixtures.ts";
import { Machine } from "../src/agent.ts";
import { exampleData } from "../src/seed.ts";
import { twoPeople, type TwoPeople } from "../src/two-people.ts";
import { axeProblems } from "../src/ui/axe.ts";

// These two windows must stop asking for updates before the worker restores the server for the next case.
const test = peopleTest.extend<{ people: TwoPeople }>({
  people: async ({ browser, cadenza }, use) => {
    const people = await twoPeople(browser, cadenza);
    try {
      await use(people);
    } finally {
      for (const { page } of [people.long, people.mai]) {
        await page.unrouteAll({ behavior: "wait" });
        await page.context().close();
      }
    }
  },
});

test("an answer carries the name of who gave it, and one that came second stays to copy", async ({ people: { long, mai, post } }) => {
  const id = await post("Webhook outage", [
    { key: "tries", text: "How many tries?", choices: ["Three", "Five"] },
    { key: "when", text: "When do we switch?", choices: ["Today", "Tomorrow"] },
  ]);
  await long.page.goto(`/a/${id}`);
  await mai.page.goto(`/a/${id}`);
  await expect(long.page.getByText("You or Mai can answer. The first answer counts.").first()).toBeVisible();
  await expect(mai.page.getByText("You or Long can answer. The first answer counts.").first()).toBeVisible();

  // Long has begun an answer when Mai's arrives.
  await long.page.getByRole("radio", { name: "Three" }).click();
  await long.page.getByRole("textbox", { name: /note/i }).first().fill("As before, after one minute and then again at five minutes.");
  await mai.page.getByRole("radio", { name: "Five" }).click();
  await mai.page.getByRole("button", { name: /^Send/ }).first().click();
  await expect(mai.page.getByText("You answered Five")).toBeVisible();
  await expect(long.page.getByText("Mai answered Five")).toBeVisible();
  await expect(long.page.getByText("Mai just answered. Your text is still here to copy.")).toBeVisible();
  await expect(long.page.getByRole("textbox", { name: "What you wrote" })).toHaveValue(
    "Three\nAs before, after one minute and then again at five minutes.",
  );
  expect(await axeProblems(long.page)).toEqual([]);
  expect(await axeProblems(mai.page)).toEqual([]);

  await long.page.setViewportSize({ width: 390, height: 844 });
  const answer = long.page.locator(".cz-answered-text").filter({ hasText: "Mai answered" });
  const action = long.page.getByRole("button", { name: "Take back" });
  expect
    .soft(await action.evaluate((el) => el.getBoundingClientRect().top))
    .toBeGreaterThanOrEqual(await answer.evaluate((el) => el.getBoundingClientRect().bottom));
  const gap = await long.page
    .getByRole("textbox", { name: "What you wrote" })
    .evaluate((el) => el.getBoundingClientRect().top - el.previousElementSibling!.getBoundingClientRect().bottom);
  expect.soft(gap).toBeGreaterThanOrEqual(6);
  await long.page.addStyleTag({ content: ":root { font-size: 200% !important; }" });
  const copy = long.page.getByRole("textbox", { name: "What you wrote" });
  expect.soft(await copy.evaluate((el) => el.scrollHeight - el.clientHeight)).toBeLessThanOrEqual(1);
  await long.page.locator(".cz-qbar-where").click();
  const title = long.page.getByRole("heading", { name: "Questions", exact: true });
  await expect(title).toBeVisible();
  expect.soft(await title.evaluate((el) => el.clientHeight / parseFloat(getComputedStyle(el).lineHeight))).toBeLessThan(1.1);
  await long.page.keyboard.press("Escape");
  await long.page.setViewportSize({ width: 768, height: 1024 });
  expect.soft(await answer.evaluate((el) => el.clientWidth)).toBeGreaterThan(150);
  expect.soft(await long.page.locator(".side-h").evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);

  // The owner may take it back while the agent doesn't have it; then the question is open for both.
  await long.page.getByRole("button", { name: "Take back" }).click();
  await expect(mai.page.getByRole("radio", { name: "Five" })).toBeVisible();

  await long.page.getByRole("radio", { name: "Three" }).click();
  await long.page.getByRole("button", { name: /^Send/ }).first().click();
  const his = mai.page.locator(".cz-ask.answered").filter({ hasText: "Long answered Three" });
  await expect(his).toBeVisible();
  await expect(his.getByRole("button", { name: /Change|Take back|Answer again/ })).toHaveCount(0);
});

test("a comment carries a name and an artifact, and the page says first who can read that then", async ({
  people: { long, mai, post },
}) => {
  const rules = await makeCanvas(long.client, "Price list", "# Price list\n\nTwo prices.");
  const id = await post("Billing outage", [{ key: "tries", text: "How many tries?" }]);
  await long.page.goto(`/a/${id}`);
  await mai.page.goto(`/a/${id}`);
  await mai.page.getByRole("heading", { level: 1 }).first().waitFor();
  await mai.page.keyboard.press("c");
  // Answering has a box of its own; the comment is the dialog's.
  const comment = mai.page.getByRole("dialog", { name: "Comment" });
  await comment.getByRole("textbox").fill("Too long");
  await comment.getByRole("button", { name: "Send" }).click();
  await expect(comment).toHaveCount(0);
  await expect(long.page.getByLabel("Replies on this post")).toContainText("Mai");

  await long.page.getByRole("button", { name: "Attach an artifact" }).click();
  await long.page.getByRole("dialog", { name: "Attach an artifact" }).getByRole("button", { name: "Price list" }).click();
  await expect(long.page.getByText("Every agent on vm-03 can read this artifact from now on.")).toBeVisible();
  await long.page.getByRole("textbox", { name: "Your answer" }).fill("As it says there");
  await long.page.getByRole("button", { name: /^Send/ }).click();
  await expect(long.page.getByText("You answered · “As it says there”")).toBeVisible();
  const { grants } = await long.client.call("artifact-access", { params: { id: rules } });
  expect(grants).toHaveLength(1);
});

test("two people write in one note: each save is a version by name, and no word is lost", async ({ people: { long, mai, give } }) => {
  const id = await makeCanvas(long.client, "Trip", "Two bags\n\nTen days");
  await give(id);
  await mai.page.goto(`/a/${id}`);
  await mai.page.getByRole("button", { name: "Edit", exact: true }).click();
  await expect(mai.page.getByText("Long's · you can edit")).toBeVisible();
  const text = canvasText(mai.page);
  await text.click();
  await mai.page.keyboard.press("ControlOrMeta+End");
  await mai.page.keyboard.insertText("\n\nOne umbrella");
  const saved = mai.page.getByText("Saved in this browser");
  await expect(saved).toBeVisible();
  // With large text on a phone the line breaks and stays inside the page's margins.
  await mai.page.setViewportSize({ width: 390, height: 800 });
  const large = await mai.page.addStyleTag({ content: ":root { font-size: 32px !important; font-family: monospace !important; }" });
  const past = await saved.evaluate((el) => {
    const head = el.closest("header")!;
    const edge = head.getBoundingClientRect().right - parseFloat(getComputedStyle(head).paddingRight);
    return el.getBoundingClientRect().right - edge;
  });
  expect(past).toBeLessThanOrEqual(1);
  await large.evaluate((el: Element) => el.remove());
  await mai.page.setViewportSize({ width: 1280, height: 800 });
  // Long adds a version meanwhile; Mai's goes when she leaves the page, with both.
  await newVersion(long.client, id);
  await mai.page.getByRole("button", { name: /Back/ }).click();
  await expect(mai.page.getByText("By you")).toBeVisible();
  await expect(mai.page.getByText("One umbrella")).toBeVisible();
  await expect(mai.page.getByText("Order total")).toBeVisible();

  await long.page.goto(`/a/${id}`);
  await expect(long.page.getByText("By Mai")).toBeVisible();
  await expect(long.page.getByText("One umbrella")).toBeVisible();
  await long.page.getByRole("button", { name: "Edit", exact: true }).click();
  await expect(long.page.getByRole("button", { name: "Versions, now v3 · Mai" })).toBeVisible();
  // Nothing of it became a note or a draft of Mai's own.
  expect((await mai.client.call("library", {})).items.filter((it) => it.title === "Trip")).toEqual([]);
  expect((await mai.client.call("drafts", {})).drafts).toEqual([]);
});

test("an artifact is picked from a list on top of the comment, and Escape closes only that list", async ({ people: { long, post } }) => {
  await makeCanvas(long.client, "Price list", "# Price list\n\nTwo prices.");
  await makeCanvas(long.client, "Other note", "Different");
  const { page } = long;
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/a/${await post("Outage", [{ key: "a", text: "Tries?" }])}`);
  await page.getByRole("button", { name: "Attach an artifact" }).waitFor();
  await page.keyboard.press("c");
  const comment = page.getByRole("dialog", { name: "Comment" });
  const list = page.getByRole("dialog", { name: "Attach an artifact" });
  await comment.getByRole("textbox").fill("See this");
  await comment.getByRole("button", { name: "Attach an artifact" }).click();
  await expect(list).toBeVisible();
  expect.soft(await comment.isVisible()).toBe(false);
  const field = list.getByRole("searchbox");
  await list.getByRole("button", { name: "Other note" }).waitFor();
  const top = () => field.evaluate((el) => el.getBoundingClientRect().top);
  const before = await top();
  await field.fill("Price");
  await expect(list.getByRole("button", { name: "Other note" })).toHaveCount(0);
  await expect(list.getByRole("button", { name: "Price list" })).toBeVisible();
  expect.soft(await top()).toBe(before);
  await page.keyboard.press("Escape");
  await expect(list).toHaveCount(0);
  await expect(comment).toBeVisible();
  await comment.getByRole("button", { name: "Attach an artifact" }).click();
  await list.getByRole("button", { name: "Price list" }).click({ timeout: 5_000 });
  await expect(comment.getByText("Every agent on vm-03 can read this artifact from now on.")).toBeVisible();
});

test("changes with an artifact wait until it is removed, when a comment goes with them", async ({ people: { long }, cadenza }) => {
  await makeCanvas(long.client, "Price list", "# Price list");
  const machine = await Machine.pair(cadenza.server.url, long, "vm-04", cadenza.server.dir);
  const data = JSON.stringify(await exampleData("plan"));
  const { thread } = await machine.json<{ thread: string }>({ agent: "claude-code", id: "together-2", repo: "shop-web" }, [
    ...["post", "--new", "--title", "Menu copy", "--template", "plan", "--data", data, "--review"],
  ]);
  const { page } = long;
  await page.goto(`/a/${thread}`);
  const review = page.getByRole("region", { name: /wants your OK/ });
  const dialog = page.getByRole("dialog");
  await review.getByRole("button", { name: "Request changes" }).click();
  await dialog.getByRole("textbox").fill("Use the price list");
  await dialog.getByRole("button", { name: "Attach an artifact" }).click();
  await page.getByRole("dialog", { name: "Attach an artifact" }).getByRole("button", { name: "Price list" }).click();
  await expect(page.getByText("Every agent on vm-04 can read this artifact from now on.")).toBeVisible();
  await page.keyboard.press("Escape");
  await review.getByRole("button", { name: "Add a comment" }).click();
  await dialog.getByRole("textbox").fill("Shorter");
  await dialog.getByRole("button", { name: "Add to queue" }).click();
  await expect(review).toContainText("Sends 1 comment");
  await review.getByRole("button", { name: "Request changes" }).click();
  await expect(dialog.getByText("Queued answers can't include an artifact. Remove it to continue.")).toBeVisible();
  await expect(dialog.getByRole("button", { name: /^Send/ })).toBeDisabled();
  await dialog.getByRole("button", { name: /Remove .*Price list/ }).click();
  await dialog.getByRole("button", { name: /^Send/ }).click();
  await expect(page.getByText(/You requested changes/).first()).toBeVisible();
});

test("removing a person locks their open editor even with no changes waiting", async ({ people: { long, mai, give } }) => {
  const id = await makeCanvas(long.client, "Trip", "Two bags");
  await give(id);
  const { page } = mai;
  await page.goto(`/a/${id}/edit`);
  await expect(canvasText(page)).toBeEditable();
  const { people } = await long.client.call("sharing", { params: { id } });
  const person = people.find((p) => p.person?.handle === "mai")!.person!.id;
  await long.client.call("share-person-set", { params: { id, person }, body: { removed: true } });
  await expect(page.getByRole("alert")).toContainText("Long no longer shares this with you");
  await expect(page.getByText(/you can edit/)).toHaveCount(0);
  await expect(page.getByRole("toolbar")).toHaveCount(0);
  await expect(canvasText(page)).not.toBeEditable();
});

test("somebody lowered to Can view while writing is told that, and finds the words again", async ({ people: { long, mai, give } }) => {
  const id = await makeCanvas(long.client, "Trip", "Two bags");
  await give(id);
  const { page } = mai;
  await page.goto(`/a/${id}/edit`);
  await canvasText(page).click();
  await page.keyboard.press("ControlOrMeta+End");
  await page.keyboard.insertText("\n\nMy words");
  await expect(page.getByText("Saved in this browser")).toBeVisible();
  const { people } = await long.client.call("sharing", { params: { id } });
  const person = people.find((p) => p.person?.handle === "mai")!.person!.id;
  await long.client.call("share-person-set", { params: { id, person }, body: { role: "view" } });
  await page.getByRole("button", { name: /Back/ }).click();
  await expect(page.getByText("you can view")).toBeVisible();
  await expect(page.getByText("Not saved · Show my text")).toBeVisible();
  // The library leads there too.
  await page.goto("/");
  await page.getByRole("link", { name: "Trip, not saved" }).click();
  await expect(page.getByText("Your text is still here to copy.")).toBeVisible();
  await expect(canvasText(page)).toContainText("My words");
  await expect(page.getByText("Long's · you can view")).toBeVisible();
  await expect(page.getByText("Long no longer shares this with you")).toHaveCount(0);
  const actions = page.locator(".cz-col button").filter({ hasText: /^(Copy|Delete my text|Discard|Save)$/ });
  const boxes = await actions.evaluateAll((els) =>
    els.map((el) => el.getBoundingClientRect().toJSON() as { height: number; left: number; right: number }),
  );
  expect.soft(boxes).toHaveLength(3);
  for (const box of boxes) expect.soft(box.height).toBeGreaterThanOrEqual(44);
  // Firefox places boxes on fractions of a pixel.
  expect.soft(boxes[1]!.left - boxes[0]!.right).toBeGreaterThan(7.9);
  expect.soft(boxes[2]!.left - boxes[1]!.right).toBeGreaterThan(8);
  await page.getByRole("button", { name: "Discard" }).click();
  await expect(page.getByText("Your text was deleted")).toBeVisible();
  await expect(page.getByText("Not saved · Show my text")).toHaveCount(0);
});

test("a long writer name fits, typing keeps the heading still and Versions brings its first row into view", async ({
  people: { long, mai, give },
}) => {
  await long.client.call("people-set", { body: { handle: "long", name: "Nguyễn Đình Long" } });
  const id = await makeCanvas(long.client, "Bảng giá tháng Mười Hai — phí xử lý đơn hàng và hoàn tiền cho khách quốc tế", "Two bags");
  await give(id);
  const page = mai.page;
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/a/${id}`);
  const member = page.locator(".cz-member-line");
  await expect(member).toContainText("you can edit");
  await expect(member).not.toContainText("people");
  await page.evaluate(() => document.fonts.ready);
  const lines = await member.getByText("you can edit", { exact: true }).evaluate((el) => {
    const range = document.createRange();
    range.selectNodeContents(el);
    return range.getClientRects().length;
  });
  expect.soft(lines).toBe(1);
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  const versions = page.getByRole("button", { name: /Versions, now .*Đình Long/ });
  await expect(versions).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
  const heading = page.getByRole("heading", { level: 1 });
  const top = () => heading.evaluate((el) => el.getBoundingClientRect().top + scrollY);
  const before = await top();
  await canvasText(page).click();
  await page.keyboard.insertText("More ");
  await expect(page.getByText("Saved in this browser")).toBeVisible();
  expect.soft(await top()).toBe(before);
  await page.addStyleTag({ content: ":root { font-size: 200% !important; }" });
  expect.soft(await versions.evaluate((el) => el.getBoundingClientRect().right)).toBeLessThanOrEqual(390 - 32);
  await versions.click();
  await expect(page.locator(".cz-note-vlist button").first()).toBeInViewport({ ratio: 0.95 });
});

test("a reader sees the answer state below every choice", async ({ people: { long, mai, post } }) => {
  const id = await post("Review", [{ key: "when", text: "When?", choices: ["Friday", "Monday"] }]);
  const { people } = await long.client.call("sharing", { params: { id } });
  await long.client.call("share-person-set", { params: { id, person: people[0]!.person!.id }, body: { role: "view" } });
  await mai.page.goto(`/a/${id}`);
  const list = mai.page.locator(".cz-read-choices").first();
  await expect(list).toBeVisible();
  expect(
    await list.evaluate((el) => el.nextElementSibling!.getBoundingClientRect().top - el.getBoundingClientRect().bottom),
  ).toBeGreaterThanOrEqual(0);
});
