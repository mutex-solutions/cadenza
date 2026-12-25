import { makeCanvas } from "../canvas.ts";
import type { Cadenza } from "../fixtures.ts";
import { signInOwner } from "../owner.ts";
import { startShareHost, type RunningServer } from "../server.ts";
import type { Agent } from "./agent.ts";
import { expect, test } from "./fixtures.ts";
import { asOwner, scenario } from "./next.ts";

// An agent may make a public link to whatever it can open.

let host: RunningServer;
test.beforeEach(async () => {
  host = await startShareHost();
});
test.afterEach(async () => {
  await host.stop();
});

async function addHost({ owner }: Cadenza): Promise<string> {
  const key = await (await signInOwner(host.url, host.log())).client.call("host-key-add", { body: { label: "home" } });
  return (await owner.client.call("share-host-add", { body: { name: "Share host", url: host.url, key: key.key } })).id;
}

/** Shares as an agent does: told that another one is publishing the same there, it does so again once that is done. */
async function shareTogether(agents: Agent[], args: string[]): Promise<{ link: string }[]> {
  const first = await Promise.all(agents.map((a) => a.run(...args)));
  expect(first.map((r) => r.code)).toContain(0);
  return Promise.all(
    first.map((r, i) => {
      if (r.code === 0) return JSON.parse(r.stdout) as { link: string };
      expect(JSON.parse(r.stderr)).toMatchObject({ kind: "conflict", error: expect.stringContaining("published there right now") });
      return agents[i]!.json<{ link: string }>(...args);
    }),
  );
}

/** Lets this agent's session read an artifact, as Only this session does. */
async function letRead({ owner }: Cadenza, agent: Agent, id: string): Promise<void> {
  expect((await agent.run("open", id, "--reason", "To share it")).code).toBe(2);
  const { requests } = await owner.client.call("access-requests");
  await owner.client.call("access-request-decide", { params: { id: requests[0]!.id }, body: { decision: "allow-session" } });
}

scenario(
  "agent-publishing",
  "an agent publishes your canvas it may read without asking; the copy names no agent, and Remove link ends it",
  async ({ cadenza, codex, page }) => {
    const { client } = cadenza.owner;
    await addHost(cadenza);
    const id = await makeCanvas(client, "Copy rules", "Say Promo code.");
    await letRead(cadenza, codex, id);
    const { link } = await codex.json<{ link: string }>("share", id, "--to", "Share host");
    await page.goto(link);
    await expect(page.getByText("Say Promo code.")).toBeVisible();
    expect(await page.content()).not.toMatch(/codex|macbook/i);

    const links = (await asOwner(cadenza.server, cadenza.owner, "GET", "agent-links")).body as {
      copies: { id: string; sent_by: string }[];
    };
    expect(links.copies).toHaveLength(1);
    await client.call("copy-remove", { params: { id: links.copies[0]!.id } });
    expect((await page.goto(link))?.ok()).toBe(false);
  },
);

scenario(
  "agent-publishing",
  "seeing a title is not enough, and with the switch off the agent asks first",
  async ({ cadenza, claude, codex }) => {
    const { client } = cadenza.owner;
    const hostId = await addHost(cadenza);
    const { thread } = await claude.post("Checkout plan", "Version one.");
    expect((await codex.run("share", thread, "--to", "Share host", "--reason", "For review")).code).not.toBe(0);
    await letRead(cadenza, codex, thread);
    await client.call("share-host-set", { params: { id: hostId }, body: { agents_may_publish: false } });
    expect((await codex.run("share", thread, "--to", "Share host", "--reason", "For review")).code).toBe(2);
    expect((await client.call("artifact-copies", { params: { id: thread } })).copies).toEqual([]);
  },
);

scenario(
  "agent-publishing",
  "two agents publish the same work at the same moment while it gets a new version: each link holds one whole version",
  async ({ cadenza, claude, codex, page }) => {
    await addHost(cadenza);
    const { thread } = await claude.post("Checkout plan", "Text of version 1.");
    await letRead(cadenza, codex, thread);
    const args = await claude.postArgs("Checkout plan", "Text of version 2.", "--artifact", thread);
    const [posted, links] = await Promise.all([
      claude.run(...args),
      shareTogether([claude, codex], ["share", thread, "--to", "Share host"]),
    ]);
    expect(posted.code, posted.stderr).toBe(0);
    const { copies } = await cadenza.owner.client.call("artifact-copies", { params: { id: thread } });
    for (const { link } of links) {
      const copy = copies.find((c) => c.link === link);
      await page.goto(link);
      await expect(page.getByText(/Text of version \d\./)).toHaveText(`Text of version ${copy?.version}.`);
    }
  },
);
