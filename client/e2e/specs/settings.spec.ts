import { createHash } from "node:crypto";
import { createClient } from "@cadenza/app-transport";
import { canvasText, expectSaved, makeCanvas } from "../src/canvas.ts";
import { bareTest, expect, guideCase, peopleTest } from "../src/fixtures.ts";
import { canEncodeWebP, greyPng } from "../src/png.ts";
import { sendCanvas } from "../src/seed-people.ts";

// Test guide group "Settings".

guideCase(
  "v6-device",
  "Connect a phone (Local mode)",
  ["settings", "devices"],
  async ({ app, page, cadenza }) => {
    await app.settings("devices");
    await page.getByRole("button", { name: "Approve device" }).click();
    const dialog = app.dialog("Approve device");
    await expect(dialog.getByRole("img", { name: "QR code that adds http://192.168.1.5:7380 in the Cadenza app" })).toBeVisible();
    await expect(dialog).toContainText("Waiting for the new device…");
    // The phone asks, and shows the code to compare.
    const phone = createClient({ baseUrl: cadenza.server.url });
    const asked = await phone.call("trusted-device-request", {
      body: { name: "Pixel 9", kind: "phone", install_id: "e2e-pixel-9-install" },
    });
    const row = dialog.getByRole("listitem").filter({ hasText: "Pixel 9 wants to connect" });
    await expect(row).toContainText(asked.code, { timeout: 15_000 });
    await row.getByRole("button", { name: "Approve Pixel 9" }).click();
    // As a phone does, it asks until the answer is there: one question alone can come before the approval.
    await expect
      .poll(
        async () => (await phone.call("trusted-device-poll", { params: { id: asked.request_id }, body: { secret: asked.secret } })).status,
      )
      .toBe("approved");
    const phones = page.getByRole("list", { name: "Phones" });
    await expect(phones).toContainText("Pixel 9", { timeout: 10_000 });
    await phones.getByRole("button", { name: /^Remove/ }).click();
    await app
      .dialog()
      .getByRole("button", { name: /^Remove/ })
      .click();
    await expect(phones).toContainText("No phone yet.");
  },
  bareTest,
);

guideCase("v6-level-review", "Lowering your access level", ["settings"], async ({ app, page }) => {
  const revoke = await app.grant("a2", "macbook");
  await app.settings("access");
  const levels = page.getByRole("group", { name: "What agents can read without asking" });
  await levels.getByRole("radio", { name: /Own work/ }).click();
  await expect(levels.getByRole("radio", { name: /Own work/ })).toBeChecked();
  await expect(page.getByText(/1 artifact is still readable because you gave access/)).toBeVisible();
  await page.getByRole("button", { name: "Review", exact: true }).click();
  await expect(app.dialog("Still readable").getByRole("link", { name: "Checkout tests" })).toBeVisible();
  await app.dialog("Still readable").getByRole("button", { name: "Close" }).click();
  await levels.getByRole("radio", { name: /Same computer/ }).click();
  await expect(levels.getByRole("radio", { name: /Same computer/ })).toBeChecked();
  await revoke();
});

guideCase("v6-follow", "Follow my access level", ["artifact", "canvas"], async ({ app }) => {
  await app.open("u3");
  await app.moreMenu("Agent access");
  await app.choose(app.dialog("Agent access").getByRole("radio", { name: /Follow my access level/ }));
  await app.page.keyboard.press("Escape");
  await expect(app.artifact).toContainText("Agents see the title");
});

guideCase("v6-notify", "Notification settings", ["settings", "notifyPrefs"], async ({ app, page }) => {
  await app.settings("notifications");
  await expect(app.heading("Notifications")).toBeVisible();
  await expect(page.getByRole("radio", { name: /^Who and where/ })).toBeChecked();
  await expect(page.getByRole("switch", { name: "Quiet hours" })).toBeVisible();
  await expect(page.getByText(/share requests .* never notify/i)).toBeVisible();
});

guideCase(
  "v6-data",
  "Data",
  ["settings", "canvas"],
  async ({ app, page, cadenza }) => {
    // The server's owner can't delete their account, so this is someone else's.
    const kai = await cadenza.people!.join("kai", "Kai Mori");
    await app.become(kai.token);
    await app.settings("data");
    const keep = page.getByRole("radiogroup", { name: "Keep archived items" });
    await app.choose(keep.getByRole("radio", { name: "90 days" }));
    await page.reload();
    await expect(keep.getByRole("radio", { name: "90 days" })).toBeChecked();
    await app.choose(keep.getByRole("radio", { name: "Forever" }));
    await expect(page.getByText("Public pages on other sources stay.")).toBeVisible();
    await page.getByRole("button", { name: "Delete account" }).click();
    const dialog = app.dialog("Delete account?");
    const remove = dialog.getByRole("button", { name: "Delete account" });
    await expect(dialog.getByRole("link", { name: "Export everything first" })).toBeVisible();
    await expect(remove).toBeDisabled();
    await dialog.getByRole("textbox", { name: "Type kai@acme.dev to confirm" }).fill("kai@acme.dev");
    await expect(remove).toBeEnabled();
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(dialog).toBeHidden();
  },
  peopleTest,
);

guideCase(
  "v6-roles",
  "Roles and reports (Public mode)",
  ["settings", "publicMode"],
  async ({ app, page, cadenza }) => {
    // Someone sends you a page, and you block and report them.
    const rio = await cadenza.people!.join("rio", "Rio Sato");
    await sendCanvas(rio.client, "Free prizes");
    const { client } = cadenza.owner;
    const sent = (await client.call("shared", {})).items.find((it) => it.from.name === "Rio Sato")!;
    await client.call("shared-decide", { params: { id: sent.id }, body: { decision: "block", reason: "Spam" } });

    await page.goto("/admin/users");
    await expect(page.getByText(/Admins never see anyone's content/)).toBeVisible();
    await page.getByRole("button", { name: "rio@acme.dev, member" }).click();
    await app.dialog("rio@acme.dev").getByRole("button", { name: "Make admin" }).click();
    await expect(page.getByText("rio@acme.dev is now an admin")).toBeVisible();
    await page.getByRole("button", { name: "rio@acme.dev, admin" }).click();
    await app.dialog("rio@acme.dev").getByRole("button", { name: "Make member" }).click();
    await expect(page.getByText("rio@acme.dev is now a member")).toBeVisible();

    await page.getByRole("link", { name: /reports/i }).click();
    const reports = page.getByRole("list", { name: "Open reports" });
    const report = reports.getByRole("listitem").filter({ hasText: "A copy sent to a person" }).filter({ hasText: "rio@acme.dev" });
    // Every admin sees the list, so the page's own title waits in the snapshot.
    await expect(report).not.toContainText("Free prizes");
    await report.getByRole("button", { name: "Open" }).click();
    await expect(report).toContainText("Free prizes");
    await expect(report).toContainText("You see only this snapshot, not their other content.");
    await expect(report).toContainText("Blocked and reported by the person it was sent to: Spam");
    await report.getByRole("button", { name: "Take down the page" }).click();
    await app.dialog("Take down the page?").getByRole("button", { name: "Take down the page" }).click();
    await expect(page.getByText("Page taken down")).toBeVisible();
    await expect(report).toBeHidden();
  },
  peopleTest,
);

guideCase("v6-mute", "Mute a CLI", ["settings"], async ({ app, page }) => {
  await app.settings("clients");
  await page.getByRole("region", { name: "CLIs" }).getByRole("button", { name: /^vm0/ }).click();
  const dialog = app.dialog("vm0");
  const mute = dialog.getByRole("switch", { name: "Mute requests from vm0" });
  await expect(dialog).toContainText(/5 (open )?per session, 20 per CLI/);
  await mute.click();
  await expect(mute).toBeChecked();
  await mute.click();
  await expect(mute).not.toBeChecked();
});

guideCase("v6-send", "An agent asks to send yours", ["artifact", "canvas", "people"], async ({ app }) => {
  await app.asksToShare("u3", "s1", ["--to-person", "mai@acme.dev"], "Mai needs the logo rules for the new page.");
  await app.open("u3");
  const card = app.card(/Claude Code wants to send it/);
  await expect(card).toContainText("To mai@acme.dev, as from you. They get a read-only copy.");
  await expect(card).toContainText("Mai needs the logo rules for the new page.");
  await card.getByRole("button", { name: "Don't allow" }).click();
  await expect(app.toast("Not sent.")).toBeVisible();
  await expect(card).toBeHidden();
  await app.undo();
  await expect(card.getByRole("button", { name: "Allow sending" })).toBeVisible();
  await card.getByRole("button", { name: "Don't allow" }).click();
  await expect(card).toBeHidden();
});

guideCase("v6-delete-copies", "Delete with or without copies", ["artifact", "canvas", "sharing"], async ({ app, page, cadenza }) => {
  // Its own artifact: removing the copy of a seeded one would take it from other cases.
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Old copy rules", "# Old copy rules");
  await client.call("copy-publish", { params: { id }, body: { host_id: cadenza.seed.host!.id } });
  await page.goto(`/a/${id}`);
  await app.moreMenu("Delete");
  await app.dialog().getByRole("button", { name: "Delete" }).click();
  await expect(app.toast(/Copies elsewhere stay/)).toBeVisible();
  await app.undo();
  await expect(app.row(/Old copy rules/)).toBeVisible();
  await page.goto(`/a/${id}`);
  await app.moreMenu("Delete");
  await app.dialog().getByRole("checkbox", { name: "Also remove the copies" }).check();
  await app.dialog().getByRole("button", { name: "Delete" }).click();
  await expect(app.toast(/and its copies/)).toBeVisible();
  await app.undo();
});

guideCase("set-mach", "Machines", ["settings"], async ({ app, page }) => {
  await app.settings("clients");
  const machines = page.getByRole("region", { name: "CLIs" });
  await expect(machines.getByRole("button", { name: /^vm0/ })).toBeVisible();
  await expect(machines.getByRole("button", { name: /^macbook/ })).toBeVisible();
  await machines.getByRole("button", { name: /^macbook/ }).click();
  const dialog = app.dialog("macbook");
  await expect(dialog.getByRole("button", { name: /^Revoke / }).first()).toBeVisible();
  await expect(dialog.getByRole("button", { name: "Remove macbook" })).toBeVisible();
  await dialog.getByRole("button", { name: "Close" }).click();
  await machines.getByRole("button", { name: /Pair a CLI/ }).click();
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
  await app.settings("server");
  await expect(app.heading("About")).toBeVisible();
  await expect(page.getByText("Mutex Solutions").first()).toBeVisible();
  await expect(page.getByText(/Apache 2\.0/)).toBeVisible();
  // The library has no footer: About in Settings is where the maker shows.
  await app.gotoLibrary();
  await expect(page.getByRole("contentinfo")).toHaveCount(0);
});

guideCase("set-pictures", "Keep PNG pictures sharp", ["settings", "canvas"], async ({ app, page }) => {
  // What the web app uploads for one PNG attached to a new canvas.
  const attached = async (buffer: Buffer) => {
    await app.gotoLibrary();
    await app.add("New note");
    const sent = page.waitForRequest((r) => r.method() === "POST" && new URL(r.url()).pathname === "/api/v1/uploads");
    await expect(canvasText(page)).toBeVisible();
    await page.getByLabel("Choose pictures").setInputFiles({ name: "shot.png", mimeType: "image/png", buffer });
    const { files } = (await sent).postDataJSON() as { files: { name: string; type: string; sha256: string }[] };
    await expect(canvasText(page)).toContainText("shot.");
    await expectSaved(page);
    return files.find((f) => !f.name.includes(".preview."))!;
  };
  const choose = async (name: string, said: string) => {
    await app.settings("pictures");
    await app.choose(page.getByRole("radiogroup", { name: "Pictures" }).getByRole("radio", { name }));
    await expect(app.toast(said)).toBeVisible();
  };
  const shot = greyPng(3000, 40, "taken at home");
  // Without a WebP encoder even Smaller keeps the same pixels, without the note.
  const sha256 = createHash("sha256").update(greyPng(3000, 40)).digest("hex");
  const sharp = { name: "shot.png", type: "image/png", sha256 };
  const smaller = await attached(shot);
  expect(smaller).toMatchObject((await page.evaluate(canEncodeWebP)) ? { name: "shot.webp", type: "image/webp" } : sharp);
  await choose("Sharper", "New PNG pictures stay sharp");
  expect(await attached(shot)).toMatchObject(sharp);
  await choose("Smaller", "New pictures are made smaller");
});
