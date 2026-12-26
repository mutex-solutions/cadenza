import { expect, test } from "./fixtures.ts";
import type { Posted } from "./agent.ts";

test("two agents post at the same moment: both show on both devices without a reload", async ({ claude, codex, laptop, phone }) => {
  const devices = [laptop, phone];
  const loads = [];
  for (const d of devices) {
    await d.gotoLibrary();
    await expect(d.heading(/^Library/)).toBeVisible();
    loads.push(d.loads());
  }
  const [a, b] = await Promise.all([claude.post("Checkout plan", "From vm0."), codex.post("Retry plan", "From the macbook.")]);
  expect(a.thread).not.toBe(b.thread);
  for (const d of devices) {
    await expect(d.heading(/^Library 2/)).toBeVisible();
    // The first shows at once in an empty library; one that comes a moment later waits behind "1 new", so no row moves.
    if (await d.newArtifacts.isVisible()) await d.showNew();
    await expect(d.row(/Checkout plan/).first()).toBeVisible();
    await expect(d.row(/Retry plan/).first()).toBeVisible();
  }
  expect(loads.map((count) => count())).toEqual([0, 0]);
});

// The order is set by hand: the library is read, the agent posts, and only then does the live connection open.
test("posted after a device read its library and before its live connection opened: it shows without a reload", async ({
  claude,
  laptop,
}) => {
  let open = () => {};
  const held = new Promise<void>((go) => (open = go));
  await laptop.page.route("**/api/v1/events/stream*", async (route) => {
    await held;
    await route.continue();
  });
  const read = laptop.page.waitForResponse((r) => new URL(r.url()).pathname === "/api/v1/library");
  await laptop.gotoLibrary();
  await read;
  await expect(laptop.heading(/^Library/)).toBeVisible();
  const loads = laptop.loads();
  await claude.post("Checkout plan", "From vm0.");
  open();
  await expect(laptop.row(/Checkout plan/).first()).toBeVisible();
  expect(loads()).toBe(0);
});

test("versions posted at the same moment are all kept, each with its own number", async ({ cadenza, claude, laptop }) => {
  const { thread } = await claude.post("Checkout plan", "Version one.");
  await laptop.read(thread);
  const texts = ["Pay by card", "Pay by invoice", "Pay later", "Pay in store"];
  const posted = await Promise.all(texts.map((t) => claude.post("Checkout plan", t, "--artifact", thread)));
  expect(new Set(posted.map((p) => p.thread))).toEqual(new Set([thread]));

  const view = await cadenza.owner.client.call("thread-view", { params: { id: thread } });
  expect(view.posts.map((p) => p.seq)).toEqual([1, 2, 3, 4, 5]);
  expect(new Set(view.posts.slice(1).map((p) => p.id))).toEqual(new Set(posted.map((p) => p.post)));
  // The open page moves on to the last one stored, whichever that was.
  const last = texts[posted.findIndex((p) => p.post === view.posts.at(-1)?.id)];
  await expect(laptop.artifact.getByText(last!)).toBeVisible();
  await expect(laptop.page.getByRole("tablist", { name: "Versions" }).getByRole("tab")).toHaveCount(5);
});

test("one post sent several times at the same moment makes one artifact", async ({ cadenza, claude }) => {
  // A session's first command gets its key: that is not what this looks at.
  await claude.json("list");
  // The moment is short: several senders and many rounds meet it.
  const rounds = 15;
  for (let round = 1; round <= rounds; round++) {
    const args = await claude.postArgs(`Plan ${round}`, "Sent again by a retry.", "--retry-id", `together-${round}`);
    const sent = await Promise.all(Array.from({ length: 6 }, () => claude.json<Posted>(...args)));
    expect(new Set(sent.map((p) => p.post)).size).toBe(1);
  }
  const { threads } = await cadenza.owner.client.call("threads");
  expect(threads.map((t) => t.posts)).toEqual(Array(rounds).fill(1));
});

// Each new session key ends the one before, so the commands have to share one.
test("the first commands of a new session, started together, all work", async ({ claude }) => {
  const ends = await Promise.all(Array.from({ length: 12 }, () => claude.run("list")));
  expect(ends.filter((e) => e.code !== 0).map((e) => e.stderr)).toEqual([]);
});

test("another agent can't add a version to work it doesn't hold", async ({ cadenza, claude, codex }) => {
  const { thread } = await claude.post("Checkout plan", "Mine.");
  const [own, other] = await Promise.all([
    claude.post("Checkout plan", "Still mine.", "--artifact", thread),
    codex.run(...(await codex.postArgs("Checkout plan", "Not yours.", "--artifact", thread))),
  ]);
  expect(own.thread).toBe(thread);
  expect(other.code).not.toBe(0);
  const view = await cadenza.owner.client.call("thread-view", { params: { id: thread } });
  expect(view.posts).toHaveLength(2);
});
