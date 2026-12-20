import { expect, guideCase } from "../src/fixtures.ts";

// Test guide group "Settings" (design/test-guide.html).

guideCase("v6-device", "Connect a phone (Local mode)", ["settings", "devices"], async ({ app, page }) => {
  await app.settings("devices");
  await page.getByRole("button", { name: "Connect a phone or browser" }).click();
  const dialog = app.dialog();
  await expect(dialog.getByRole("img", { name: /QR/ })).toBeVisible();
  await expect(dialog).toContainText(/\d{3} \d{3}/);
});

guideCase("v6-level-review", "Narrowing the level", ["settings"], async ({ app, page }) => {
  const revoke = await app.grant("a2", "macbook");
  await app.settings("access");
  const levels = page.getByRole("group", { name: "What agents can read without asking" });
  await levels.getByRole("radio", { name: /Own work/ }).click();
  await expect(levels.getByRole("radio", { name: /Own work/ })).toBeChecked();
  await expect(page.getByText(/1 artifact is still readable through permissions you gave/)).toBeVisible();
  await page.getByRole("button", { name: "Review", exact: true }).click();
  // The mock's "Still readable" sheet: what the permissions you gave keep readable.
  await expect(app.dialog("Still readable").getByRole("link", { name: "Checkout tests" })).toBeVisible();
  await app.dialog("Still readable").getByRole("button", { name: "Close" }).click();
  await levels.getByRole("radio", { name: /Same machine/ }).click();
  await expect(levels.getByRole("radio", { name: /Same machine/ })).toBeChecked();
  await revoke();
});

guideCase("v6-follow", "Follow the level", ["artifact", "canvas"], async ({ app }) => {
  await app.open("u3");
  await app.moreMenu("Who can read this");
  await app.choose(app.dialog("Who can read this").getByRole("radio", { name: /Follow the level/ }));
  await app.page.keyboard.press("Escape");
  await expect(app.artifact).toContainText("Same machine (your default)");
});

guideCase("v6-notify", "Notification settings", ["settings", "notifyPrefs"], async ({ app, page }) => {
  await app.settings("notifications");
  await expect(app.heading("Notifications")).toBeVisible();
  await expect(page.getByRole("switch", { name: "Private titles" })).toBeChecked();
  await expect(page.getByRole("switch", { name: "Quiet hours" })).toBeVisible();
  await expect(page.getByText(/share requests .* never notify/i)).toBeVisible();
});

guideCase("v6-data", "Data", ["settings", "canvas"], async ({ app, page }) => {
  await app.settings("data");
  const keep = page.getByRole("radiogroup", { name: "Keep archived artifacts" });
  await app.choose(keep.getByRole("radio", { name: "90 days" }));
  await page.reload();
  await expect(keep.getByRole("radio", { name: "90 days" })).toBeChecked();
  await app.choose(keep.getByRole("radio", { name: "Keep archived forever" }));
  await page.getByRole("button", { name: "Delete account" }).click();
  const dialog = app.dialog();
  await expect(dialog.getByRole("button", { name: "Delete" })).toBeDisabled();
  await expect(dialog).toContainText(/public copies stay/i);
  await dialog.getByRole("textbox").fill("delete");
  await expect(dialog.getByRole("button", { name: "Delete" })).toBeEnabled();
  await page.keyboard.press("Escape");
});

guideCase("v6-roles", "Roles and reports (Public mode)", ["settings", "publicMode"], async ({ app, page }) => {
  await app.settings("accounts");
  await expect(page.getByText(/never see content/i)).toBeVisible();
  await page.getByRole("button", { name: /Reports/ }).click();
  await page.getByRole("button", { name: "Remove the page" }).click();
  await expect(app.toast(/./)).toBeVisible();
});

guideCase("v6-mute", "Mute a machine", ["settings"], async ({ app, page }) => {
  await app.settings("machines");
  await page.getByRole("region", { name: "Machines" }).getByRole("button", { name: /^vm0/ }).click();
  const dialog = app.dialog("vm0");
  const mute = dialog.getByRole("switch", { name: "Mute requests from vm0" });
  await expect(dialog).toContainText(/5 (open )?per session, 20 per machine/);
  await mute.click();
  await expect(mute).toBeChecked();
  await mute.click();
  await expect(mute).not.toBeChecked();
});

guideCase("v6-send", "An agent asks to send yours", ["artifact", "canvas", "people"], async ({ app }) => {
  await app.open("u3");
  const card = app.card(/wants to send this to/);
  await expect(card).toContainText(/from Long, sent by Claude Code/);
  await card.getByRole("button", { name: "Don't allow" }).click();
  await app.undo();
});

guideCase("v6-delete-copies", "Delete with or without copies", ["artifact", "canvas", "sharing"], async ({ app }) => {
  await app.open("u1");
  await app.moreMenu("Delete");
  await app.dialog().getByRole("button", { name: "Delete" }).click();
  await expect(app.toast(/Copies elsewhere stay/)).toBeVisible();
  await app.undo();
  await app.open("u1");
  await app.moreMenu("Delete");
  await app.dialog().getByRole("checkbox", { name: "Also remove the copies" }).check();
  await app.dialog().getByRole("button", { name: "Delete" }).click();
  await expect(app.toast(/and its copies/)).toBeVisible();
  await app.undo();
});

guideCase("set-mach", "Machines", ["settings"], async ({ app, page }) => {
  await app.settings("machines");
  const machines = page.getByRole("region", { name: "Machines" });
  await expect(machines.getByRole("button", { name: /^vm0/ })).toBeVisible();
  await expect(machines.getByRole("button", { name: /^macbook/ })).toBeVisible();
  await machines.getByRole("button", { name: /^macbook/ }).click();
  const dialog = app.dialog("macbook");
  await expect(dialog.getByRole("button", { name: /^Revoke / }).first()).toBeVisible();
  await expect(dialog.getByRole("button", { name: "Remove macbook" })).toBeVisible();
  await dialog.getByRole("button", { name: "Close" }).click();
  await machines.getByRole("button", { name: /Pair a machine/ }).click();
  await expect(app.dialog()).toBeVisible();
});

guideCase("set-keys", "Single-key shortcuts off", ["settings", "keyboard", "library"], async ({ app, page }) => {
  await app.settings("keyboard");
  await page.getByRole("switch", { name: "Single-key shortcuts" }).click();
  await app.gotoLibrary();
  await page.keyboard.press("?");
  await expect(app.dialog("Keys")).toBeHidden();
  await page.keyboard.press("Control+K");
  await expect(app.search).toBeFocused();
  // Artifact keys follow the same switch: a digit picks nothing and c opens nothing.
  await app.open("a3");
  const card = app.card(/asks/);
  await page.keyboard.press("2");
  await expect(card.getByRole("radio", { name: /River/ })).toHaveAttribute("aria-checked", "false");
  await expect(card.getByRole("radio", { name: /Asynq/ })).toHaveAttribute("aria-checked", "false");
  await page.keyboard.press("c");
  await expect(app.dialog()).toHaveCount(0);
  await app.settings("keyboard");
  await page.getByRole("switch", { name: "Single-key shortcuts" }).click();
});

guideCase("set-about", "About", ["settings", "library"], async ({ app, page }) => {
  await app.settings();
  await expect(app.heading("About")).toBeVisible();
  await expect(page.getByText("Mutex Solutions").first()).toBeVisible();
  await expect(page.getByText(/Apache 2\.0/)).toBeVisible();
  // The library has no footer, as in the mock (U-38): About in Settings is where the maker shows.
  await app.gotoLibrary();
  await expect(page.getByRole("contentinfo")).toHaveCount(0);
});
