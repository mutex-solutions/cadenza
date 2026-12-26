// The control that held focus can disappear when a change comes from elsewhere.
import { expect, peopleTest as test } from "../src/fixtures.ts";

test.use({ serviceWorkers: "block" });

test("the reader gets a keyboard dialog while the list of people loads", async ({ app, page, cadenza }) => {
  const mai = await cadenza.people!.join("mai", "Mai");
  const params = { id: app.id("u1") };
  await cadenza.owner.client.call("share-give", { params, body: { to: "@mai", role: "view" } });
  await mai.client.call("shared-decide", { params, body: { decision: "always" } });
  await app.become(mai.token);
  await app.serverNames("share");
  let requested!: () => void;
  const loading = new Promise<void>((resolve) => (requested = resolve));
  let release!: () => void;
  const wait = new Promise<void>((resolve) => (release = resolve));
  const part = "**/MemberDialogs-*.js";
  await page.route(part, async (route) => {
    requested();
    await wait;
    await route.continue();
  });
  await app.open("u1");
  await page.locator(".cz-member-line").press("Enter");
  await loading;
  try {
    await expect(app.dialog("Who can see it")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
  } finally {
    release();
  }
});

test("Share keeps keyboard focus when the open link is deleted in another window", async ({ app, page, cadenza }) => {
  await app.serverNames("share");
  const { client } = cadenza.owner;
  const link = await client.call("share-link-create", {
    params: { id: app.id("u1") },
    body: { role: "view", name: "Team", send_id: "create-team" },
  });
  await app.open("u1");
  await app.moreMenu("Share");
  await page.getByRole("button", { name: /^Who can see it/ }).press("Enter");
  await page.getByRole("button", { name: /^Links/ }).press("Enter");
  await page.getByRole("button", { name: /^Team/ }).press("Enter");
  const toggle = app.dialog("Team").getByRole("switch");
  await toggle.focus();
  await expect(toggle).toBeFocused();
  await client.call("share-link-delete", { params: { id: link.id } });
  const links = app.dialog("Links");
  await expect(links).toContainText("No links yet.");
  await expect.poll(() => links.evaluate((box) => box.contains(document.activeElement))).toBe(true);
});
