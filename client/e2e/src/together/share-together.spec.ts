// Long and Mai in one artifact at the same time, each with a browser and Long with an agent: who answers first, what
// is put back, and what happens on Mai's screen when she is out.
import type { Browser } from "@playwright/test";
import { makeCanvas } from "../canvas.ts";
import { expect, test } from "./people.ts";
import { rowJoined, waitsForRow, type Row } from "./next.ts";
import type { Town } from "./town.ts";

const byMai = "Invited person @mai (can edit)";

/** A plan of Long's agent with a question, open to Mai, in a browser of each. */
async function plan(town: Town, browser: Browser, role: "view" | "edit" = "edit") {
  const { long, mai } = town;
  const codex = await long.agent();
  const { thread, post } = await codex.post("Checkout plan", "The first dates.");
  const question = await codex.ask("Which day?", post, "Friday", "Monday");
  await long.lets(mai, thread, role);
  const [longs, mais] = [await long.opens(browser), await mai.opens(browser)];
  await Promise.all([longs.read(thread), mais.read(thread)]);
  return { codex, thread, post, question, longs, mais };
}

/** A case for a part that another row builds: it waits, by name, until that row is joined. */
function forRow(row: Row, title: string, body: Parameters<typeof test>[2]): void {
  if (rowJoined(row)) test(title, body);
  else test.fixme(title, waitsForRow(row), body);
}

test("Mai answers on her screen, and Long's waiting agent hears whose answer it is", async ({ town, browser }) => {
  const { codex, question, mais, longs } = await plan(town, browser);
  const waiting = codex.wait(question);
  await mais.page.getByRole("radio", { name: "Monday" }).click();
  await mais.page.getByRole("button", { name: "Send", exact: true }).click();
  expect(await waiting).toMatchObject({ code: 0, status: "answered", answer: { choice: "Monday", from: byMai } });
  // Nothing on Long's screen says that Long answered.
  await expect(longs.artifact.getByRole("radio", { name: "Friday" })).toHaveCount(0);
  await expect(longs.artifact.getByText(/You answered/)).toHaveCount(0);
});

test("both answer at the same moment: one counts, the other is told, and the agent hears the one", async ({ town, browser }) => {
  const { codex, question, thread, mais, longs } = await plan(town, browser);
  await longs.page.getByRole("radio", { name: "Friday" }).click();
  await mais.page.getByRole("radio", { name: "Monday" }).click();
  const statuses = [longs, mais].map((d) => d.page.waitForResponse((r) => r.request().method() === "POST" && r.url().includes("/answer")));
  await Promise.all([longs, mais].map((d) => d.page.getByRole("button", { name: "Send", exact: true }).click()));
  const codes = (await Promise.all(statuses)).map((r) => r.status());
  expect([...codes].sort()).toEqual([200, 409]);
  const choice = codes[0] === 200 ? "Friday" : "Monday";
  expect(await codex.wait(question)).toMatchObject({ code: 0, answer: { choice } });
  const { replies } = await town.long.client.call("thread-view", { params: { id: thread } });
  expect(replies.map((r) => r.choice)).toEqual([choice]);
});

test("with Can view Mai reads the open question and can't answer it", async ({ town, browser }) => {
  const { mais } = await plan(town, browser, "view");
  await expect(mais.artifact.getByText("Which day?").first()).toBeVisible();
  await expect(mais.page.getByRole("radio")).toHaveCount(0);
  await expect(mais.page.getByRole("button", { name: "Send", exact: true })).toHaveCount(0);
});

test("Mai is removed while she writes a comment: the artifact goes from her screen, and nothing of hers is stored", async ({
  town,
  browser,
}) => {
  const { long, mai } = town;
  const { thread, mais } = await plan(town, browser);
  await mais.page.keyboard.press("c");
  await mais.dialog().getByRole("textbox").fill("Eleven days, not ten.");
  await long.client.call("share-person-set", { params: { id: thread, person: await mai.idOn(thread, long) }, body: { removed: true } });
  await expect(mais.page.getByRole("alert").filter({ hasText: "This isn't shared with you any more" })).toBeVisible();
  await expect(mais.page.getByText("The first dates.")).toHaveCount(0);
  await mais.page.goto("/");
  await expect(mais.row("Checkout plan")).toHaveCount(0);
  expect((await long.client.call("thread-view", { params: { id: thread } })).replies).toEqual([]);
});

test("another role reaches Mai's open page without a reload", async ({ town, browser }) => {
  const { long, mai } = town;
  const { thread, mais } = await plan(town, browser, "view");
  const person = await mai.idOn(thread, long);
  const loads = mais.loads();
  await long.client.call("share-person-set", { params: { id: thread, person }, body: { role: "edit" } });
  await expect(mais.page.getByRole("button", { name: /^Long's · you can edit/ })).toBeVisible();
  await expect(mais.page.getByRole("radio", { name: "Monday" })).toBeVisible();
  await long.client.call("share-person-set", { params: { id: thread, person }, body: { role: "view" } });
  await expect(mais.page.getByRole("button", { name: /^Long's · you can view/ })).toBeVisible();
  await expect(mais.page.getByRole("radio")).toHaveCount(0);
  expect(loads()).toBe(0);
});

test("Mai leaves, and is let in again only by a new invitation", async ({ town, browser }) => {
  const { long, mai } = town;
  const { thread, mais, longs } = await plan(town, browser);
  await expect(longs.page.getByRole("button", { name: "2 people" })).toBeVisible();
  await mais.moreMenu(/^Leave/);
  await mais.dialog("Leave “Checkout plan”?").getByRole("button", { name: "Leave" }).click();
  await expect(mais.page.getByText("You left “Checkout plan”")).toBeVisible();
  await expect(mais.row("Checkout plan")).toHaveCount(0);
  // Long's page hears it: nobody but Long is in.
  await expect(longs.page.getByRole("button", { name: "2 people" })).toHaveCount(0);
  expect(await mai.standing(thread)).toBe("not_found");
  await long.lets(mai, thread, "view");
  await mais.read(thread);
  await expect(mais.page.getByRole("button", { name: /^Long's · you can view/ })).toBeVisible();
});

test("Long deletes and undoes: the note comes back for Long alone", async ({ town, browser }) => {
  const { long, mai } = town;
  const id = await makeCanvas(long.client, "Trip", "# Trip\n\nTen days.");
  await long.lets(mai, id, "edit");
  const [longs, mais] = [await long.opens(browser), await mai.opens(browser)];
  await Promise.all([longs.read(id), mais.read(id)]);
  await longs.moreMenu(/^Delete/);
  await longs
    .dialog()
    .getByRole("button", { name: /^Delete/ })
    .click();
  await expect(mais.page.getByRole("alert").filter({ hasText: "This isn't shared with you any more" })).toBeVisible();
  await longs.undo();
  await expect.poll(() => long.standing(id)).toBe("owner");
  expect(await mai.standing(id)).toBe("not_found");
  await mais.page.goto(`/a/${id}`);
  await expect(mais.page.getByRole("alert")).toContainText("That artifact isn't here (any more)");
  await longs.read(id);
  await expect(longs.page.getByRole("button", { name: /^Readable by/ })).toBeVisible();
});

test("Mai blocks Long: what Long shared goes from the screen, and Long is not told", async ({ town, browser }) => {
  const { long, mai } = town;
  const { thread, mais } = await plan(town, browser);
  const { owner } = await mai.client.call("sharing", { params: { id: thread } });
  await mai.client.call("person-block", { params: { id: owner.id } });
  await expect(mais.page.getByRole("alert").filter({ hasText: "This isn't shared with you any more" })).toBeVisible();
  expect(await mai.standing(thread)).toBe("not_found");
  const given = await long.client.call("share-give", { params: { id: thread }, body: { to: "@mai", role: "view" } });
  expect(given.with.state).toBe("invited");
  expect(await mai.standing(thread)).toBe("not_found");
  expect((await mai.client.call("shared", { query: { what: "copy,page,original" } })).items).toEqual([]);
});

forRow("2.18", "after Mai's answer both screens say who answered, and Long can go on", async ({ town, browser }) => {
  const { mais, longs } = await plan(town, browser);
  await mais.page.getByRole("radio", { name: "Monday" }).click();
  await mais.page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(longs.artifact.getByText(/Mai answered/)).toBeVisible();
  await expect(mais.artifact.getByText(/You answered/)).toBeVisible();
});

forRow("2.18", "the second of two answers is not lost: Mai reads that Long just answered", async ({ town, browser }) => {
  const { question, mais } = await plan(town, browser);
  await mais.page.getByRole("radio", { name: "Monday" }).click();
  await mais.page.route("**/api/v1/threads/**", (r) => (r.request().method() === "GET" ? r.abort() : r.continue()));
  await town.long.client.call("answer", { params: { id: question }, body: { choice: "Friday" } });
  await mais.page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(mais.page.getByText(/Long just answered/)).toBeVisible();
});

forRow("2.18", "Mai puts a version back on her screen, and it carries her name on Long's", async ({ town, browser }) => {
  const { codex, thread, mais, longs } = await plan(town, browser);
  await codex.post("Checkout plan", "The second dates.", "--artifact", thread);
  await mais.page.getByRole("tab", { name: /Version 1/ }).click();
  await mais.page.getByRole("button", { name: "Put this version back" }).click();
  await expect(longs.artifact.getByText("The first dates.")).toBeVisible();
  await expect(longs.artifact.getByText(/Mai/).first()).toBeVisible();
});

forRow("2.12", "Mai writes in Long's note while Long reads it", async ({ town, browser }) => {
  const { long, mai } = town;
  const id = await makeCanvas(long.client, "Trip", "# Trip\n\nTen days.");
  await long.lets(mai, id, "edit");
  const [longs, mais] = [await long.opens(browser), await mai.opens(browser)];
  await longs.read(id);
  await mais.edit(id);
  await mais.type("Two bags.");
  await expect(mais.page.getByText("Saved in this browser")).toBeVisible();
  // It goes out after a pause, or at once when Mai leaves the page.
  await mais.page.getByRole("button", { name: /Back/ }).click();
  await expect(longs.artifact.getByText("Two bags.")).toBeVisible();
});

// The phone app's own screens; its web build is not part of this suite, so the case is kept by name.
forRow("2.23", "Mai answers in the phone app, and Long's phone says who answered", async () => {});
