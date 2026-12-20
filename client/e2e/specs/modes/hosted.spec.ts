import { expect, test } from "../../src/fixtures.ts";

// Hosted rehearsal only (CADENZA_E2E_MODE=hosted; scripts/modes/hosted.sh):
// the web app and the API on two HTTPS hosts, with terms and the public
// report form. The terms checkbox on first-run setup is accepted by the mode
// script through the real setup call (it is refused without it).

test("the server publishes its terms, and the owner accepted them at setup", async ({ cadenza }) => {
  const version = await cadenza.owner.client.call("version");
  expect(version.setup_needed).toBe(false);
  expect(version.legal?.terms_version).toBe("rehearsal-1");
  expect(version.legal?.terms_url).toMatch(/terms\.md$/);
  expect(version.legal?.privacy_url).toMatch(/privacy\.md$/);
});

test("the signed-in web app on its own host talks to the API host", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(page.getByText("Checkout redesign").first()).toBeVisible();
});

// The API's CSRF cookie is out of the web host's reach, so the app learns
// the value from /api/v1/me and sends it with each change.
test("the signed-in web app on its own host makes changes", async ({ app, page }) => {
  await app.open("a2");
  const ask = page.getByRole("region", { name: "Claude Code wants your OK" });
  const approve = ask.getByRole("button", { name: "Approve" });
  const answered = page.getByRole("region", { name: "Your answer" });
  const change = answered.getByRole("button", { name: "Change" });
  await expect(approve.or(change)).toBeVisible();
  if (await change.isVisible()) await change.click(); // an earlier run left it approved
  await approve.click();
  await expect(app.toast("Approved. Sent to Claude Code")).toBeVisible();
  await change.click();
  await expect(ask.getByRole("button", { name: "Approve" })).toBeVisible();
});

// A change from the web host passes the API's origin check because the
// check accepts CADENZA_WEB_URL's origin (#74).
test("anyone can send a report from the web host; the owner sees it", async ({ browser, cadenza }) => {
  const ctx = await browser.newContext({ ignoreHTTPSErrors: true });
  const details = `e2e report ${Date.now()}`;
  try {
    const page = await ctx.newPage();
    await page.goto(`${cadenza.stack!.web}/report`);
    await expect(page.getByRole("heading", { name: "Report content" })).toBeVisible();
    await page.getByLabel("Address of the content").fill(`${cadenza.stack!.web}/a/does-not-matter`);
    await page.getByLabel("What is wrong").selectOption("malware");
    await page.getByLabel("Details").fill(details);
    await page.getByLabel("Your name").fill("Rae Porter");
    await page.getByLabel("Your email").fill("rae@example.com");
    await page.getByRole("button", { name: "Send report" }).click();
    await expect(page.getByRole("heading", { name: "Report received" })).toBeVisible();
  } finally {
    await ctx.close();
  }
  const reports = await cadenza.owner.client.call("reports");
  expect(reports.reports.some((r) => r.details === details)).toBe(true);
});
