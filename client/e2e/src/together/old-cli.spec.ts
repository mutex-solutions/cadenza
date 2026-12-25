import { Machine } from "../agent.ts";
import { Agent } from "./agent.ts";
import { expect, test } from "./fixtures.ts";
import { oldCli, oldReleases } from "./old-cli.ts";

for (const release of oldReleases) {
  test.describe(`the CLI of ${release}`, () => {
    const old = test.extend<{ earlier: Agent }>({
      earlier: async ({ cadenza }, use) => {
        const { server, owner } = cadenza;
        const machine = await Machine.pair(server.url, owner, "oldbox", server.dir, oldCli(release));
        await use(new Agent(machine, { agent: "codex", id: "together-earlier", repo: "payments-api" }));
      },
    });

    old("pairs, posts, asks, gets the answer and posts a version", async ({ earlier, laptop }) => {
      const version = await earlier.run("version");
      expect(version.stdout).toContain(release.slice(1));
      const { thread, post } = await earlier.post("Retry plan", "Version one.");
      const question = await earlier.ask("How many tries?", post, "Three", "Five");
      const waiting = earlier.wait(question);
      await laptop.read(thread);
      await laptop.page.getByRole("radio", { name: "Five" }).click();
      await laptop.page.getByRole("button", { name: "Send" }).click();
      expect(await waiting).toMatchObject({ code: 0, status: "answered", answer: { choice: "Five" } });
      await earlier.post("Retry plan", "Version two.", "--artifact", thread);
      await expect(laptop.artifact.getByText("Version two.")).toBeVisible();
      await earlier.json("done", "--artifact", thread, "--summary", "Five tries");
    });

    old("works beside today's CLI: asks to read its work, and reads it once allowed", async ({ cadenza, claude, earlier }) => {
      const { client } = cadenza.owner;
      const { thread } = await claude.post("Checkout plan", "Dates for the checkout.");
      expect((await earlier.run("open", thread, "--reason", "I need the dates")).code).toBe(2);
      const { requests } = await client.call("access-requests");
      expect(requests).toHaveLength(1);
      await client.call("access-request-decide", { params: { id: requests[0]!.id }, body: { decision: "allow-session" } });
      const read = await earlier.run("open", thread);
      expect(read.code, read.stderr).toBe(0);
    });

    old("waits through a restart of the server", async ({ cadenza, earlier }) => {
      const { post } = await earlier.post("Retry plan", "Version one.");
      const question = await earlier.ask("How many tries?", post, "Three", "Five");
      const waiting = earlier.waitThroughCut(question);
      await cadenza.server.outage(() => waiting.cut);
      await cadenza.owner.client.call("answer", { params: { id: question }, body: { choice: "Three" } });
      expect(await waiting.answer).toMatchObject({ code: 0, status: "answered", answer: { choice: "Three" } });
    });
  });
}
