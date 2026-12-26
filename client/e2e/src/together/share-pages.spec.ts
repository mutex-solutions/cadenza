// A public page and a copy by link beside an artifact Mai can edit: on Long's own server, and on a share host.
import { expect, test } from "./people.ts";
import { hostHere, shareHost } from "./town.ts";

for (const [where, open] of [
  ["on this server", hostHere],
  ["on a share host", shareHost],
] as const)
  test.describe(where, () => {
    test("the public page stops at what it shows once Mai can edit, and goes on when Long says so", async ({ town, browser, page }) => {
      const { long, mai } = town;
      const host = await open(town);
      const codex = await long.agent();
      const { thread } = await codex.post("Checkout plan", "The first dates.");
      const made = await long.client.call("copy-publish", { params: { id: thread }, body: { host_id: host.id, sync: true } });
      // The page has no cookie of anybody.
      await page.goto(made.link!);
      await expect(page.getByText("The first dates.")).toBeVisible();

      await long.lets(mai, thread, "edit");
      await codex.post("Checkout plan", "The second dates.", "--artifact", thread);
      const one = async () => (await long.client.call("artifact-copies", { params: { id: thread } })).copies.find((c) => c.id === made.id);
      expect(await one()).toMatchObject({ sync: "manual", sync_paused: true, behind: 1 });
      await page.reload();
      await expect(page.getByText("The first dates.")).toBeVisible();

      const mais = await mai.opens(browser);
      await mais.read(thread);
      await expect(mais.artifact.getByText("The second dates.")).toBeVisible();
      await long.client.call("copy-sync", { params: { id: made.id }, body: { sync: true } });
      await page.reload();
      await expect(page.getByText("The second dates.")).toBeVisible();
      await expect(page.getByText(/Mai/)).toHaveCount(0);
    });

    test("an agent's page made while Mai can edit does not keep itself up to date, and the agent is told", async ({ town, page }) => {
      const { long, mai } = town;
      const host = await open(town);
      await long.client.call("share-host-set", { params: { id: host.id }, body: { agents_may_publish: true } });
      const codex = await long.agent();
      const { thread } = await codex.post("Checkout plan", "The first dates.");
      await long.lets(mai, thread, "edit");
      const out = await codex.json<{ status: string; link: string; sync?: boolean; note?: string }>(
        "share",
        thread,
        "--to",
        host.name,
        "--sync",
      );
      expect(out).toMatchObject({ status: "published", note: expect.stringContaining("other people could edit this") });
      expect(out.sync).toBeFalsy();
      await codex.post("Checkout plan", "The second dates.", "--artifact", thread);
      await page.goto(out.link);
      await expect(page.getByText("The first dates.")).toBeVisible();
    });

    test("a copy by link shows one version to who accepts it, and never the artifact", async ({ town, browser, page }) => {
      const { long, mai } = town;
      const host = await open(town);
      const codex = await long.agent();
      const { thread } = await codex.post("Checkout plan", "The first dates.");
      const copy = await long.client.call("copy-link-create", {
        params: { id: thread },
        body: { host_id: host.id, name: "For the shop", send_id: "press-0001", one_person: true },
      });
      await page.goto(copy.link!);
      await expect(page.getByRole("main")).not.toContainText("Checkout plan");
      const context = await browser.newContext({ baseURL: host.server.url });
      town.closing.push(() => context.close());
      await context.addCookies([{ name: "cadenza_session", value: host.reader.token, url: host.server.url }]);
      const door = await context.newPage();
      await door.goto(copy.link!);
      await door.getByRole("button", { name: "Accept" }).click();
      await codex.post("Checkout plan", "The second dates.", "--artifact", thread);
      await door.goto(copy.link!);
      await expect(door.getByText("The first dates.")).toBeVisible();
      await expect(door.getByText("The second dates.")).toHaveCount(0);
      expect(await mai.standing(thread)).toBe("not_found");
      const { people, used } = await long.client.call("copy-readers", { params: { id: copy.id } });
      expect(people).toHaveLength(1);
      expect(used).toBe(true);
    });
  });
