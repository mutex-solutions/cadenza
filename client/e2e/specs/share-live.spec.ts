// The installed app and server together, without adding anything to the server's feature list.
import { expect, peopleTest as test } from "../src/fixtures.ts";

// Enable this test when the server advertises the share feature.
test.skip("a public server offers the original alongside sending a copy and publishing", async ({ app, page }) => {
  await app.open("u1");
  await app.moreMenu("Share");
  const sheet = page.getByRole("dialog");
  await expect(sheet.getByRole("radio", { name: "Send a copy" })).toBeVisible();
  await expect(sheet.getByRole("radio", { name: "Publish" })).toBeVisible();
  await expect(sheet.getByRole("radio", { name: "Share" })).toBeVisible();
});
