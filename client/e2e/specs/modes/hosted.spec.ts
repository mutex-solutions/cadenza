import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { makeCanvas } from "../../src/canvas.ts";
import { expect, test } from "../../src/fixtures.ts";

// Hosted rehearsal only (CADENZA_E2E_MODE=hosted; scripts/modes/hosted.sh):
// the web app and the API on two HTTPS hosts, with terms and the public
// report form. The terms checkbox on first-run setup is accepted by the mode
// script through the real setup call (it is refused without it).

test("the server publishes its terms, and the owner accepted them at setup", async ({ cadenza }) => {
  const { dir } = cadenza.stack!;
  const legalFile = join(dir, "legal.json");
  if (!existsSync(legalFile)) throw new Error(`no legal.json in ${dir}: run scripts/modes/hosted.sh start`);
  const expectedLegal = JSON.parse(readFileSync(legalFile, "utf8"));
  const version = await cadenza.owner.client.call("version");
  expect(version.setup_needed).toBe(false);
  expect(version.legal).toMatchObject(expectedLegal);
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

// No email leaves this stack, so nobody can sign up here: the owner's browser is told that they are new. The API's
// host takes the @name from the web host as the first change this browser makes.
test("the screen that asks for a @name saves it from the web host", async ({ page, cadenza }) => {
  await page.route("**/api/v1/people", async (route) => {
    if (route.request().method() !== "GET") return route.continue();
    const answer = await route.fetch();
    await route.fulfill({ response: answer, json: { ...(await answer.json()), handle: "", suggested: "owner.here", ask_handle: true } });
  });
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1, name: "Your @name" })).toBeVisible();
  await page.getByRole("textbox", { name: "@name" }).fill("owner.here");
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: /^Library/ })).toBeVisible();
  expect((await cadenza.owner.client.call("people")).handle).toBe("owner.here");
});

// A change from the web host passes the API's origin check because the
// check accepts CADENZA_WEB_URL's origin.
test("anyone can send a report from the web host; the owner sees it", async ({ browser, cadenza }) => {
  const { client } = cadenza.owner;
  const { web, api } = cadenza.stack!;
  const host = await client.call("share-host-here");
  const details = `e2e report ${Date.now()}`;
  const title = "Hosted report check";
  const id = await makeCanvas(client, title, "A public page for the hosted report check.");
  try {
    const { link } = await client.call("copy-publish", { params: { id }, body: { host_id: host.id } });
    if (!link) throw new Error("Publishing the canvas returned no public link");
    const publicURL = new URL(link, api);
    const ctx = await browser.newContext({ ignoreHTTPSErrors: true });
    try {
      const page = await ctx.newPage();
      await page.goto(publicURL.href);
      await expect(page.getByRole("heading", { name: title, exact: true })).toBeVisible();
      await page.goto(`${web}/report`);
      await expect(page.getByRole("heading", { name: "Report content" })).toBeVisible();
      await page.getByLabel("Address of the content").fill(publicURL.href);
      await page.getByLabel("What is wrong").selectOption("malware");
      await page.getByLabel("Details").fill(details);
      await page.getByLabel("Your name").fill("Rae Porter");
      await page.getByLabel("Your email").fill("rae@example.com");
      await page.getByRole("button", { name: "Send report" }).click();
      await expect(page.getByRole("heading", { name: "Report received" })).toBeVisible();
      const reports = await client.call("reports");
      const report = reports.reports.find((entry) => entry.details === details);
      try {
        expect(report).toMatchObject({ path: publicURL.pathname, reason: "malware" });
      } finally {
        if (report) await client.call("report-decide", { params: { id: report.id }, body: { action: "reject" } });
      }
    } finally {
      await ctx.close();
    }
  } finally {
    await client.call("artifact-delete-copies", { params: { id } });
  }
});
