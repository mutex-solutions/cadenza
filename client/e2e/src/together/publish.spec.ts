import { makeCanvas } from "../canvas.ts";
import { startShareHost, type RunningServer } from "../server.ts";
import { signInOwner } from "../owner.ts";
import { expect, test } from "./fixtures.ts";

test("two devices write the same canvas: the second is asked, and neither text is lost", async ({ cadenza, laptop, phone }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Copy rules", "Say Promo code.");
  await laptop.edit(id);
  await phone.edit(id);
  await laptop.body.fill("Written on the laptop.");
  await expect(laptop.page.getByText(/^Draft saved/)).toBeVisible();
  await phone.body.fill("Written on the phone.");
  await expect(phone.choices).toBeVisible();
  await expect(phone.page.getByRole("button", { name: "Publish" })).toBeDisabled();

  await laptop.publish("Written on the laptop.");
  await phone.choices.getByRole("button", { name: "Keep both" }).click();
  await expect(phone.toast("Your text is a new draft. The other one is unchanged.")).toBeVisible();
  await expect(phone.body).toHaveValue("Written on the phone.");
  const view = await client.call("thread-view", { params: { id } });
  expect(view.posts.map((p) => p.summary)).toEqual(["Say Promo code.", "Written on the laptop."]);
  const { drafts } = await client.call("drafts");
  const texts = await Promise.all(drafts.map(async (d) => (await client.call("draft", { params: { id: d.id } })).body));
  expect(texts).toEqual(["Written on the phone."]);
});

test("both devices press Publish at the same moment: one version for each press that worked", async ({ cadenza }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Copy rules", "Version 1");
  for (let n = 2; n <= 6; n++) {
    const draft = await client.call("draft-save", { body: { artifact_id: id, title: "Copy rules", body: `Version ${n}` } });
    const press = () =>
      client.call("draft-publish", { params: { id: draft.id }, query: { revision: draft.revision } }).then(
        () => true,
        () => false,
      );
    expect((await Promise.all([press(), press()])).filter(Boolean)).toHaveLength(1);
  }
  const view = await client.call("thread-view", { params: { id } });
  expect(view.posts.map((p) => p.summary)).toEqual([1, 2, 3, 4, 5, 6].map((n) => `Version ${n}`));
});

test.describe("a public copy", () => {
  let host: RunningServer;
  test.beforeEach(async () => {
    host = await startShareHost();
  });
  test.afterEach(async () => {
    await host.stop();
  });

  test("made while the agent posts holds one whole version, and says which", async ({ cadenza, claude, page }) => {
    const { client } = cadenza.owner;
    const key = await (await signInOwner(host.url, host.log())).client.call("host-key-add", { body: { label: "home" } });
    const { id: host_id } = await client.call("share-host-add", { body: { name: "Share host", url: host.url, key: key.key } });
    const { thread } = await claude.post("Checkout plan", "Text of version 1.");
    for (let n = 2; n <= 4; n++) {
      const args = await claude.postArgs("Checkout plan", `Text of version ${n}.`, "--artifact", thread);
      const [copy, posted] = await Promise.all([
        client.call("copy-publish", { params: { id: thread }, body: { host_id } }),
        claude.run(...args),
      ]);
      expect(posted.code, posted.stderr).toBe(0);
      expect([n - 1, n]).toContain(copy.version);
      await page.goto(copy.link!);
      await expect(page.getByText(/Text of version \d\./)).toHaveText(`Text of version ${copy.version}.`);
      await client.call("copy-remove", { params: { id: copy.id } });
    }
  });

  test("kept up to date ends on the last of many versions", async ({ cadenza, claude, page }) => {
    const { client } = cadenza.owner;
    const key = await (await signInOwner(host.url, host.log())).client.call("host-key-add", { body: { label: "home" } });
    const { id: host_id } = await client.call("share-host-add", { body: { name: "Share host", url: host.url, key: key.key } });
    const { thread } = await claude.post("Checkout plan", "Text of version 1.");
    const copy = await client.call("copy-publish", { params: { id: thread }, body: { host_id, sync: true } });
    const texts = [2, 3, 4, 5].map((n) => `Text of post ${n}.`);
    const posted = await Promise.all(texts.map((t) => claude.post("Checkout plan", t, "--artifact", thread)));
    const { posts } = await client.call("thread-view", { params: { id: thread } });
    const last = texts[posted.findIndex((p) => p.post === posts.at(-1)?.id)]!;
    // The server looks for copies to update every 30 seconds.
    test.slow();
    const current = async () => (await client.call("artifact-copies", { params: { id: thread } })).copies.find((c) => c.id === copy.id);
    await expect.poll(current, { timeout: 45_000 }).toMatchObject({ version: 5, behind: 0 });
    await page.goto(copy.link!);
    await expect(page.getByText(/Text of post \d\./)).toHaveText(last);
  });
});
