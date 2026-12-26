import { expect, test } from "../../src/fixtures.ts";

// Local mode only (CADENZA_E2E_MODE=local): no accounts; a new phone or
// browser connects when a trusted device approves the code it shows.

test("a new browser connects once the owner approves its code", async ({ page, cadenza, browser }) => {
  const api = cadenza.server.url;
  const asked = await fetch(`${api}/api/v1/trusted-devices/requests`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ name: "Pixel 6a (e2e)" }),
  });
  expect(asked.ok).toBe(true);
  const req = (await asked.json()) as { request_id: string; code: string; secret: string };

  await page.goto("/settings/clients");
  await page.getByRole("button", { name: /Approve a phone or browser/ }).click();
  const dialog = page.getByRole("dialog", { name: "Approve a phone or browser" });
  const row = dialog.getByRole("listitem").filter({ hasText: req.code });
  await expect(row).toContainText("Pixel 6a (e2e)");
  await row.getByRole("button", { name: "Approve" }).click();
  await expect(page.getByText("Pixel 6a (e2e) is approved")).toBeVisible();

  const polled = await fetch(`${api}/api/v1/trusted-devices/requests/${req.request_id}/poll`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ secret: req.secret }),
  });
  const out = (await polled.json()) as { status: string; device_id: string; token: string };
  expect(out.status).toBe("approved");

  // The new device, signed in with what it collected, sees the library.
  const device = await browser.newContext();
  try {
    await device.addCookies([{ name: "cadenza_session", value: out.token, url: api }]);
    const p = await device.newPage();
    await p.goto(cadenza.stack!.web);
    await expect(p.getByText("Checkout redesign").first()).toBeVisible();
  } finally {
    await device.close();
    await cadenza.owner.client.call("trusted-device-remove", { params: { id: out.device_id } });
  }
});

test("a server for one person asks nobody for a @name", async ({ app, page, cadenza }) => {
  expect(await cadenza.owner.client.call("people")).not.toHaveProperty("people_field");
  await app.gotoLibrary();
  await expect(page.getByText("Checkout redesign").first()).toBeVisible();
  await expect(page.getByRole("heading", { name: "Your @name" })).toHaveCount(0);
});
