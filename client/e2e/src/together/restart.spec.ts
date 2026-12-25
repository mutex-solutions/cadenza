import type { Posted } from "./agent.ts";
import { canvasBody, expectSaved, makeCanvas, notSaved } from "../canvas.ts";
import { expect, test } from "./fixtures.ts";

for (const signal of ["SIGTERM", "SIGKILL"] as const) {
  const how = signal === "SIGTERM" ? "restarts" : "crashes and starts again";

  test(`the server ${how} while an agent waits: the answer still arrives, on an open page`, async ({ cadenza, claude, codex, laptop }) => {
    const { thread, post } = await claude.post("Checkout plan", "Version one.");
    const question = await claude.ask("Where does the promo field go?", post, "Behind a link", "Always open");
    const waiting = claude.waitThroughCut(question);
    await laptop.read(thread);
    const loads = laptop.loads();
    await cadenza.server.outage(() => waiting.cut, signal);

    await laptop.page.getByRole("radio", { name: "Always open" }).click();
    await laptop.page.getByRole("button", { name: "Send" }).click();
    expect(await waiting.answer).toMatchObject({ code: 0, status: "answered", answer: { choice: "Always open" } });
    // The live connection is back as well: what an agent posts next shows by itself.
    await codex.post("Retry plan", "After the restart.");
    await claude.post("Checkout plan", "Version two, after the restart.", "--artifact", thread);
    await expect(laptop.artifact.getByText("Version two, after the restart.")).toBeVisible({ timeout: 45_000 });
    expect(loads()).toBe(0);
  });

  test(`the server ${how} during posts: sent again, each is there exactly once`, async ({ cadenza, claude, codex }) => {
    const posts = await Promise.all(
      [claude, codex, claude, codex].map(async (agent, i) => ({
        agent,
        args: await agent.postArgs(`Plan ${i}`, `Text ${i}.`, "--retry-id", `restart-${i}`),
      })),
    );
    const first = Promise.all(posts.map(({ agent, args }) => agent.run(...args)));
    await cadenza.server.outage(async () => {}, signal);
    const before = await first;
    const again = await Promise.all(posts.map(({ agent, args }) => agent.json<Posted>(...args)));
    before.forEach((r, i) => {
      // One that was told "done" before the stop is still there, as the same post.
      if (r.code === 0) expect((JSON.parse(r.stdout) as Posted).post).toBe(again[i]!.post);
      else expect(r.code, r.stderr).toBe(5);
    });
    const { threads } = await cadenza.owner.client.call("threads");
    expect(threads.map((t) => [t.title, t.posts]).sort()).toEqual([0, 1, 2, 3].map((i) => [`Plan ${i}`, 1]));
  });
}

test("text typed while the server is away is saved once it is back", async ({ cadenza, laptop }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Copy rules", "Say Promo code.");
  await laptop.edit(id);
  await cadenza.server.outage(async () => {
    await laptop.type("Typed while the server was away.");
    await expect(notSaved(laptop.page)).toBeVisible();
  });
  // Nothing to press: it is sent again by itself.
  await expectSaved(laptop.page);
  expect(await canvasBody(client, id)).toContain("Typed while the server was away.");
  await laptop.leave("Typed while the server was away.");
});

test("an agent told the server is away can carry on, and hears so in the exit code", async ({ cadenza, claude }) => {
  await claude.post("Checkout plan", "Before.");
  await cadenza.server.outage(async () => {
    const r = await claude.run(...(await claude.postArgs("Checkout plan 2", "During.")));
    expect(r.code).toBe(5);
    expect(JSON.parse(r.stderr)).toMatchObject({ kind: "unavailable" });
  });
  await claude.post("Checkout plan 2", "After.");
});
