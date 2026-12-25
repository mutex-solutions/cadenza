import { makeCanvas, newVersion } from "../canvas.ts";
import { expect } from "./fixtures.ts";
import { asOwner, scenario } from "./next.ts";

// Nobody publishes over a version they haven't seen, and any version can be put back.

scenario(
  "put-back",
  "a canvas published from the other device meanwhile: Publish asks, and nothing is covered",
  async ({ cadenza, laptop, phone }) => {
    const { client } = cadenza.owner;
    const id = await makeCanvas(client, "Copy rules", "Say Promo code.");
    await laptop.edit(id);
    await phone.edit(id);
    // The phone hears nothing until it has written: an editor nothing was written in shows the new version instead.
    await phone.page.context().setOffline(true);
    await laptop.body.fill("Written on the laptop.");
    await laptop.publish("Written on the laptop.");
    await phone.body.fill("Written on the phone.");
    await phone.page.context().setOffline(false);
    const publish = phone.page.getByRole("button", { name: "Publish", exact: true });
    if (await publish.isEnabled()) await publish.click();
    for (const name of ["Keep both", "Use this text", "Use the other text"])
      await expect(phone.page.getByRole("button", { name })).toBeVisible();
    const texts = async () => (await client.call("thread-view", { params: { id } })).posts.map((p) => p.summary);
    expect(await texts()).toEqual(["Say Promo code.", "Written on the laptop."]);
    await phone.page.getByRole("button", { name: "Use this text" }).click();
    await phone.publish("Written on the phone.");
    expect(await texts()).toEqual(["Say Promo code.", "Written on the laptop.", "Written on the phone."]);
  },
);

scenario(
  "put-back",
  "Put this version back on one device: a new version on both, and nothing is erased",
  async ({ cadenza, claude, laptop, phone }) => {
    const { thread } = await claude.post("Checkout plan", "The first text.");
    await claude.post("Checkout plan", "The second text.", "--artifact", thread);
    for (const d of [laptop, phone]) await d.read(thread);
    await laptop.page.getByRole("tab", { name: /Version 1/ }).click();
    await laptop.page.getByRole("button", { name: "Put this version back" }).click();
    await expect(laptop.toast("Version 1 is back as version 3")).toBeVisible();
    await expect(phone.artifact.getByText("The first text.")).toBeVisible();
    const { posts } = await cadenza.owner.client.call("thread-view", { params: { id: thread } });
    expect(posts.map((p) => p.seq)).toEqual([1, 2, 3]);
    expect(posts[2]).toMatchObject({ restored_from: 1 });
  },
);

scenario("put-back", "two devices put a version back at the same moment: it comes back once", async ({ cadenza, laptop, phone }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Copy rules", "Say Promo code.");
  await newVersion(client, id);
  const press = { version: 1, base_version: 2 };
  const ends = await Promise.all([laptop, phone].map((d) => asOwner(cadenza.server, d.owner, "POST", `artifacts/${id}/put-back`, press)));
  expect(ends.map((e) => (e.status < 300 ? "done" : e.status)).sort()).toEqual([409, "done"]);
  expect((await client.call("thread-view", { params: { id } })).posts).toHaveLength(3);
});
