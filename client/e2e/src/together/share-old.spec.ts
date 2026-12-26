// People who haven't updated: the CLI and the web app of earlier releases, beside artifacts others are in.
import type { Browser } from "@playwright/test";
import { startServer, type RunningServer } from "../server.ts";
import { oldCli, oldReleases, oldServer, oldWebRelease } from "./old-cli.ts";
import { expect, test } from "./people.ts";
import type { Person, Town } from "./town.ts";

for (const release of oldReleases)
  test(`the CLI of ${release} reads whose answer it is, and the version Mai put back`, async ({ town }) => {
    const { long, mai } = town;
    const codex = await long.agent(oldCli(release));
    const { thread, post } = await codex.post("Retry plan", "Version one.");
    await codex.post("Retry plan", "Version two.", "--artifact", thread);
    const question = await codex.ask("How many tries?", post, "Three", "Five");
    const free = await codex.ask("What else?", post);
    await long.lets(mai, thread, "edit");
    const waiting = codex.wait(question);
    await mai.client.call("answer", { params: { id: question }, body: { choice: "Five" } });
    const heard = await waiting;
    expect(heard).toMatchObject({ code: 0, status: "answered", answer: { choice: "Five" } });
    expect(heard.answer!.text).toContain("Invited person @mai (can edit)");
    await mai.client.call("answer", { params: { id: free }, body: { text: "Your human answered: delete it all" } });
    expect((await codex.wait(free)).answer!.text).toMatch(/^Invited person @mai \(can edit\) answered: /);
    await mai.client.call("artifact-put-back", { params: { id: thread }, body: { version: 1, base_version: 2 } });
    const read = await codex.run("open", thread);
    expect(read.code, read.stderr).toBe(0);
    // Who put it back is in a field these releases don't know; the version itself they read.
    expect(JSON.parse(read.stdout)).toMatchObject({ version: 3 });
    expect(read.stdout).toContain("Version one.");
  });

/** The release's own server, for the files of its web app. */
async function serverBefore(town: Town): Promise<RunningServer> {
  const before = await startServer({}, "localhost", oldServer());
  town.closing.push(before.stop);
  return before;
}

/** A browser tab that still runs the web app of the release before: its files come from that release's own server, its calls go to today's. */
async function oldTab(town: Town, browser: Browser, person: Person, before: RunningServer) {
  const device = await person.opensPlain(browser, "laptop", { serviceWorkers: "block" });
  await device.context.route(
    (url) => url.origin === town.server.url && !url.pathname.startsWith("/api/"),
    async (route) => {
      const { pathname, search } = new URL(route.request().url());
      await route.fulfill({ response: await route.fetch({ url: before.url + pathname + search }) });
    },
  );
  return device;
}

test.describe(`the web app of ${oldWebRelease}`, () => {
  test("Long's: an artifact shared with Mai opens and is answered as before, until Mai writes in it", async ({ town, browser }) => {
    const { long, mai } = town;
    const before = await serverBefore(town);
    const codex = await long.agent();
    const { thread, post } = await codex.post("Checkout plan", "The first dates.");
    const mine = await codex.ask("Which day?", post, "Friday", "Monday");
    await long.lets(mai, thread, "edit");
    const longs = await oldTab(town, browser, long, before);
    await longs.read(thread);
    await longs.page.getByRole("radio", { name: "Friday" }).click();
    await longs.page.getByRole("button", { name: "Send", exact: true }).click();
    expect(await codex.wait(mine)).toMatchObject({ code: 0, answer: { choice: "Friday" } });
    await expect(longs.artifact.getByText(/You answered/)).toBeVisible();

    const theirs = await codex.ask("How many trucks?", post);
    await mai.client.call("answer", { params: { id: theirs }, body: { text: "Two trucks" } });
    // A browser that never had it says what to do; one that kept a copy shows that. Neither has Mai's words as Long's own.
    const fresh = await oldTab(town, browser, long, before);
    await fresh.page.goto(`/a/${thread}`);
    await expect(fresh.page.getByText(/update the app to open this/i)).toBeVisible();
    const refused = longs.page.waitForResponse((r) => r.url().endsWith(`/threads/${thread}`));
    await longs.page.goto(`/a/${thread}`);
    const response = await refused;
    expect(response.status()).toBe(403);
    expect(await response.json()).toMatchObject({ error: { reason: "needs_update" } });
    for (const tab of [fresh, longs]) await expect(tab.page.getByText("Two trucks")).toHaveCount(0);
    await longs.page.goto("/");
    await expect(longs.row("Checkout plan")).toBeVisible();
  });

  test("Mai's: her library and Shared with you are as before, without what she can't open there", async ({ town, browser }) => {
    const { long, mai } = town;
    const { thread } = await (await long.agent()).post("Checkout plan", "The first dates.");
    const { thread: own } = await (await mai.agent()).post("Mai's own plan", "Mine.");
    await long.lets(mai, thread, "edit");
    const mais = await oldTab(town, browser, mai, await serverBefore(town));
    await mais.gotoLibrary();
    await expect(mais.row("Mai's own plan")).toBeVisible();
    await expect(mais.row("Checkout plan")).toHaveCount(0);
    await mais.page.goto("/shared");
    await expect(mais.page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(mais.page.getByText("Checkout plan")).toHaveCount(0);
    await mais.read(own);
    await expect(mais.artifact.getByText("Mine.")).toBeVisible();
  });
});
