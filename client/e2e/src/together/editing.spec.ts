import { makeCanvas } from "../canvas.ts";
import type { Cadenza } from "../fixtures.ts";
import { Machine } from "../agent.ts";
import { Agent, type Posted } from "./agent.ts";
import { expect } from "./fixtures.ts";
import { asOwner, scenario } from "./next.ts";
import { oldCli } from "./old-cli.ts";

// Agents you allow add versions to the same artifact, and to your canvases.

/** The agent asks to edit; the owner allows it through the API, as the button does. */
async function allowEditing(cadenza: Cadenza, agent: Agent, thread: string): Promise<void> {
  const asked = await agent.run("open", thread, "--edit", "--reason", "I bring your answer in");
  expect(asked.code, asked.stderr).toBe(2);
  const { requests } = await cadenza.owner.client.call("access-requests");
  const decided = await asOwner(cadenza.server, cadenza.owner, "POST", `access-requests/${requests[0]!.id}/decide`, {
    decision: "allow-edit",
  });
  expect(decided.status).toBeLessThan(300);
  const open = await agent.run("open", thread, "--edit");
  expect(open.code, open.stderr).toBe(0);
}

async function bodies(cadenza: Cadenza, id: string): Promise<(string | undefined)[]> {
  return (await cadenza.owner.client.call("thread-view", { params: { id } })).posts.map((p) => p.summary);
}

async function versions(cadenza: Cadenza, id: string): Promise<string[]> {
  return (await cadenza.owner.client.call("thread-view", { params: { id } })).posts.map((p) => p.id);
}

scenario(
  "editing",
  "Allow editing on one device: the other agent's version shows on both, and the maker has to read it first",
  async ({ claude, codex, laptop, phone }) => {
    const { thread } = await claude.post("Checkout plan", "Version one.");
    for (const d of [laptop, phone]) await d.read(thread);
    expect((await codex.run("open", thread, "--edit", "--reason", "I bring your answer in")).code).toBe(2);
    for (const d of [laptop, phone]) await expect(d.card(/wants to edit this/)).toContainText("Codex");
    await laptop.page.getByRole("button", { name: "Allow editing" }).click();
    await expect(phone.page.getByRole("button", { name: "Allow editing" })).toBeHidden();

    expect((await codex.run("open", thread, "--edit")).code).toBe(0);
    await codex.post("Checkout plan", "Version two, by Codex.", "--artifact", thread);
    for (const d of [laptop, phone]) await expect(d.artifact.getByText("Version two, by Codex.")).toBeVisible();

    const stale = await claude.run(...(await claude.postArgs("Checkout plan", "Written over version one.", "--artifact", thread)));
    expect(stale.code).toBe(1);
    expect(JSON.parse(stale.stderr)).toMatchObject({ kind: "conflict" });
    await claude.json("open", thread);
    await claude.post("Checkout plan", "Version three, by both.", "--artifact", thread);
    await expect(laptop.artifact.getByText("Version three, by both.")).toBeVisible();
  },
);

scenario("editing", "View only: the agent reads the work and can't add to it", async ({ cadenza, claude, codex, laptop }) => {
  const { thread } = await claude.post("Checkout plan", "Version one.");
  await laptop.read(thread);
  await codex.run("open", thread, "--edit", "--reason", "I bring your answer in");
  await laptop.page.getByRole("button", { name: "View only" }).click();
  await expect(laptop.card(/wants to edit this/)).toBeHidden();
  expect((await codex.run("open", thread)).code).toBe(0);
  expect((await codex.run("open", thread, "--edit")).code).toBe(3);
  expect((await codex.run(...(await codex.postArgs("Checkout plan", "No.", "--artifact", thread)))).code).not.toBe(0);
  expect(await versions(cadenza, thread)).toHaveLength(1);
});

scenario(
  "editing",
  "two agents build on the same version at the same moment: one is stored, the other has to read it",
  async ({ cadenza, claude, codex }) => {
    const { thread } = await claude.post("Checkout plan", "Version 1.");
    await allowEditing(cadenza, codex, thread);
    for (let round = 0; round < 5; round++) {
      const agents = [claude, codex];
      for (const a of agents) await a.json("open", thread);
      const before = await versions(cadenza, thread);
      const args = await Promise.all(
        agents.map((a, i) => a.postArgs("Checkout plan", `Round ${round}, agent ${i}.`, "--artifact", thread)),
      );
      const ends = await Promise.all(agents.map((a, i) => a.run(...args[i]!)));
      const stored = ends.filter((r) => r.code === 0).map((r) => (JSON.parse(r.stdout) as Posted).post);
      expect(stored).toHaveLength(1);
      expect(JSON.parse(ends.find((r) => r.code !== 0)!.stderr)).toMatchObject({ kind: "conflict" });
      expect(await versions(cadenza, thread)).toEqual([...before, ...stored]);
    }
  },
);

scenario("editing", "a restart keeps the permission; Remove ends it at once, and the versions stay", async ({ cadenza, claude, codex }) => {
  const { thread } = await claude.post("Checkout plan", "Version one.");
  await allowEditing(cadenza, codex, thread);
  await cadenza.server.outage(async () => {}, "SIGKILL");
  await codex.post("Checkout plan", "Version two, by Codex.", "--artifact", thread);
  const { client } = cadenza.owner;
  const grant = (await client.call("grants")).grants.find((g) => g.artifact_id === thread)!;
  await client.call("grant-remove", { params: { id: grant.id } });
  expect((await codex.run(...(await codex.postArgs("Checkout plan", "Too late.", "--artifact", thread)))).code).not.toBe(0);
  expect(await versions(cadenza, thread)).toHaveLength(2);
});

scenario("editing", "after /clear the allowed agent has to ask again", async ({ cadenza, claude, codex }) => {
  const { thread } = await claude.post("Checkout plan", "Version one.");
  await allowEditing(cadenza, codex, thread);
  const cleared = new Agent(codex.machine, { ...codex.session, id: "together-codex-cleared" });
  expect((await cleared.run(...(await cleared.postArgs("Checkout plan", "Not asked.", "--artifact", thread)))).code).not.toBe(0);
  expect((await cleared.run("open", thread, "--edit", "--reason", "New session")).code).toBe(2);
  expect(await versions(cadenza, thread)).toHaveLength(1);
});

scenario(
  "editing",
  "an answer goes to the agent that asked, not to the other one that edits",
  async ({ cadenza, claude, codex, laptop }) => {
    const { thread, post } = await claude.post("Checkout plan", "Version one.");
    const question = await claude.ask("Where does the promo field go?", post, "Behind a link", "Always open");
    await allowEditing(cadenza, codex, thread);
    await laptop.read(thread);
    await laptop.page.getByRole("radio", { name: "Always open" }).click();
    await laptop.page.getByRole("button", { name: "Send", exact: true }).click();
    await expect(laptop.card(/You answered/)).toBeVisible();
    expect((await codex.run("inbox", "--no-ack")).stdout).not.toContain(question);
    expect(await claude.wait(question)).toMatchObject({ code: 0, answer: { choice: "Always open" } });
    // Once picked up, the others that edit can read it as history.
    expect((await codex.run("open", thread)).stdout).toContain("Always open");
  },
);

scenario(
  "editing",
  "an agent adds a version to a canvas you are writing: your text stays, and Publish asks first",
  async ({ cadenza, codex, laptop, phone }) => {
    const id = await makeCanvas(cadenza.owner.client, "Copy rules", "Say Promo code.");
    await allowEditing(cadenza, codex, id);
    await laptop.edit(id);
    await laptop.body.fill("Written on the laptop.");
    await expect(laptop.page.getByText(/^Draft saved/)).toBeVisible();
    await phone.read(id);
    await codex.post("Copy rules", "Written by Codex.", "--artifact", id);
    await expect(phone.artifact.getByText("Written by Codex.")).toBeVisible();
    await expect(laptop.body).toHaveValue("Written on the laptop.");

    const publish = laptop.page.getByRole("button", { name: "Publish", exact: true });
    // The page may have asked already, when it heard of the version.
    if (await publish.isEnabled()) await publish.click();
    await expect(laptop.page.getByRole("button", { name: "Keep both" })).toBeVisible();
    expect((await bodies(cadenza, id)).at(-1)).toContain("Written by Codex.");
    await laptop.page.getByRole("button", { name: "Use this text" }).click();
    await laptop.publish("Written on the laptop.");
    const all = await bodies(cadenza, id);
    expect(all).toHaveLength(3);
    expect(all[1]).toContain("Written by Codex.");
  },
);

scenario("editing", "an old CLI allowed to edit is refused, and nothing changes", async ({ cadenza, claude }) => {
  const { server, owner } = cadenza;
  const machine = await Machine.pair(server.url, owner, "oldbox", server.dir, oldCli("v0.3.3"));
  const earlier = new Agent(machine, { agent: "codex", id: "together-earlier", repo: "payments-api" });
  const { thread } = await claude.post("Checkout plan", "Version one.");
  await earlier.json("list");
  const session = (await owner.client.call("sessions")).sessions.find((s) => s.machine === "oldbox")!;
  const grant = { artifact_id: thread, scope: "session", subject_id: session.id, can_edit: true };
  expect((await asOwner(server, owner, "POST", "grants", grant)).status).toBeLessThan(300);
  expect((await earlier.run("open", thread)).code).toBe(0);
  expect((await earlier.run(...(await earlier.postArgs("Checkout plan", "From before.", "--artifact", thread)))).code).not.toBe(0);
  expect(await versions(cadenza, thread)).toHaveLength(1);
});
