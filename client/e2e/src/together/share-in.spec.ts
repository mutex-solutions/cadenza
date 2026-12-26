// Long shares an artifact itself with Mai and others: by name, by email and by link, each from the press to the page.
import { expect, test } from "./people.ts";
import type { Device } from "./device.ts";

/** Opens an artifact and its Share. */
async function share(device: Device, id: string) {
  await device.read(id);
  await device.moreMenu("Share");
  await expect(device.share.getByRole("radio", { name: "Share" })).toBeChecked();
  await expect(device.share).toContainText("No password or key was found");
  return device.share;
}

async function mayEdit(device: Device) {
  await device.share.getByRole("button", { name: "Change what they may do and more" }).click();
  await device.dialog("Change").getByRole("radio", { name: "Can edit" }).click();
  await device.dialog("Change").getByRole("button", { name: "Done" }).click();
}

/** What the people of an artifact are, as Long's list says it. */
async function people(device: Device) {
  await device.share.getByRole("button", { name: /^Who can see it/ }).click();
  return device.dialog("Who can see it").getByRole("list", { name: "People" });
}

test("by name: Mai accepts, reads it as it is, and sees the next version by herself; her agent waits for her OK", async ({
  town,
  browser,
}) => {
  const { long, mai } = town;
  const [codex, claude] = [await long.agent(), await mai.agent()];
  const { thread } = await codex.post("Checkout plan", "The first dates.");
  const [longs, mais] = [await long.opens(browser), await mai.opens(browser, "phone")];
  const sheet = await share(longs, thread);
  await mayEdit(longs);
  await sheet.getByRole("combobox", { name: "Email or @name" }).fill("@mai");
  await sheet.getByRole("button", { name: /^Send/ }).click();
  await expect(sheet.getByRole("button", { name: /^Who can see it/ })).toBeVisible();

  await mais.page.goto("/shared");
  const request = mais.page.getByRole("listitem").filter({ hasText: "Long wants to share" });
  await expect(request).toContainText(
    "You can edit it. You will see everything in it, also older versions. Everybody who has it sees your name.",
  );
  await expect(request).not.toContainText("Checkout plan");
  await request.getByRole("button", { name: "Accept this time" }).click();
  await expect(mais.page.getByRole("list", { name: "Shared with you" })).toContainText("From Long · can edit");
  await mais.read(thread);
  await expect(mais.page.getByRole("button", { name: /^Long's · you can edit/ })).toBeVisible();
  await expect(mais.artifact.getByText("The first dates.")).toBeVisible();
  const loads = mais.loads();
  await codex.post("Checkout plan", "The second dates.", "--artifact", thread);
  await expect(mais.artifact.getByText("The second dates.")).toBeVisible();
  expect(loads()).toBe(0);

  await expect(await people(longs)).toContainText("Mai");
  const asked = await claude.run("open", thread, "--reason", "my human was invited");
  expect(asked.code, asked.stdout).toBe(2);
  expect(JSON.parse(asked.stdout)).toMatchObject({ status: "waiting" });
  await mai.client.call("member-agents-set", { params: { id: thread }, body: { on: false } });
  const opened = await claude.run("open", thread, "--reason", "my human was invited");
  expect(opened.code, opened.stdout).toBe(3);
  expect((await claude.run("list")).stdout).not.toContain(thread);
});

test("by email: the address it was sent to comes in through the link, and nobody it was passed on to", async ({ town, browser }) => {
  const { long } = town;
  const { thread } = await (await long.agent()).post("Checkout plan", "The first dates.");
  const longs = await long.opens(browser);
  const sheet = await share(longs, thread);
  const before = town.sink.mail.length;
  await sheet.getByRole("combobox", { name: "Email or @name" }).fill("lan@acme.dev");
  await sheet.getByRole("button", { name: /^Send/ }).click();
  const address = await town.sink.linkFor("lan@acme.dev", "/invites/", before);
  expect(town.sink.mail.slice(before).filter((m) => m.data.includes("Checkout"))).toEqual([]);

  // Mai got the email passed on.
  const mais = await town.mai.opens(browser);
  await mais.page.goto(address);
  await mais.page.getByRole("button", { name: "Collect it" }).click();
  await expect(mais.page.getByText(/sent to another address/)).toBeVisible();
  const lan = await town.join("lan", "Lan");
  const lans = await lan.opens(browser, "phone");
  await lans.page.goto(address);
  await lans.page.getByRole("button", { name: "Collect it" }).click();
  const card = lans.page.getByRole("listitem").filter({ hasText: "Long wants to share" });
  await expect(card).toContainText("You can view it.");
  expect(await lan.standing(thread)).toBe("not_found");
  await card.getByRole("button", { name: "Accept this time" }).click();
  await expect(card).toHaveCount(0);
  await lans.read(thread);
  await expect(lans.artifact.getByText("The first dates.")).toBeVisible();
  await expect(lans.page.getByRole("button", { name: /^Long's · you can view/ })).toBeVisible();
  expect(await town.mai.standing(thread)).toBe("not_found");
});

test("by link: whoever has it signs in, sees who shares and accepts; switched off it keeps new people out and the others in", async ({
  town,
  browser,
}) => {
  const { long, mai } = town;
  const { thread } = await (await long.agent()).post("Checkout plan", "The first dates.");
  const longs = await long.opens(browser);
  await longs.context.grantPermissions(["clipboard-read", "clipboard-write"]);
  const sheet = await share(longs, thread);
  await sheet.getByRole("button", { name: "Copy link" }).click();
  await expect(sheet.getByRole("button", { name: "Copied" })).toBeVisible();
  const address = await longs.page.evaluate(() => navigator.clipboard.readText());

  const mais = await mai.opens(browser);
  await mais.page.goto(address);
  await expect(mais.page.getByRole("heading", { level: 1 })).toHaveText(/^Long shares/);
  await expect(mais.page.getByRole("main")).not.toContainText("Checkout plan");
  expect(await mai.standing(thread)).toBe("not_found");
  await mais.page.getByRole("button", { name: "Accept" }).click();
  await mais.page.getByRole("link", { name: "Open it" }).click();
  await expect(mais.artifact.getByText("The first dates.")).toBeVisible();

  const { links } = await long.client.call("sharing", { params: { id: thread } });
  await long.client.call("share-link-set", { params: { id: links[0]!.id }, body: { on: false } });
  const lans = await (await town.join("lan", "Lan")).opens(browser);
  await lans.page.goto(address);
  await expect(lans.page.getByRole("heading", { level: 1 })).toHaveText("This link is no longer active");
  await mais.page.reload();
  await expect(mais.artifact.getByText("The first dates.")).toBeVisible();
});
