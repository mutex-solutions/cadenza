import { expect, test } from "@playwright/test";
import { sessionCookie, signInOwner, type Owner } from "../src/owner.ts";
import { startServer, type RunningServer } from "../src/server.ts";
import { startSmtpSink, type SmtpSink } from "../src/smtp-sink.ts";

// The server-rendered invite pages (/invite/, /invites/) post plain HTML
// forms. A browser decides the Origin header those posts carry from the
// page's referrer policy, so only a real browser proves them: under
// no-referrer, Chromium and WebKit post "Origin: null" and every form
// answered 403 while the API tests passed. Runs in Chromium and WebKit.

let server: RunningServer;
let sink: SmtpSink;
let owner: Owner;

test.beforeAll(async () => {
  sink = await startSmtpSink();
  server = await startServer({
    CADENZA_MODE: "",
    CADENZA_SMTP_URL: sink.url,
    CADENZA_SMTP_FROM: "Cadenza <cadenza@e2e.test>",
    CADENZA_WEB_SOURCES: "off",
  });
  owner = await signInOwner(server.url);
  await owner.client.call("server-mode-set", { body: { mode: "public" } });
  await owner.client.call("people-set", { body: { handle: "yuki", name: "You" } });
});

test.afterAll(async () => {
  await server?.stop();
  await sink?.stop();
});

/** The newest email to address, decoded from quoted-printable, waiting up to 10 s. */
async function mailTo(address: string, has: string): Promise<string> {
  const deadline = Date.now() + 10_000;
  while (Date.now() < deadline) {
    for (let i = sink.mail.length - 1; i >= 0; i--) {
      const m = sink.mail[i]!;
      const text = m.data.replace(/=\r?\n/g, "").replace(/=3D/gi, "=");
      if (m.to.includes(address) && text.includes(has)) return text;
    }
    await new Promise((r) => setTimeout(r, 50));
  }
  throw new Error(`no email to ${address} with ${has} (${sink.mail.length} caught)`);
}

test("an account invite is accepted from its page", async ({ page, browserName }) => {
  const email = `join-${browserName}@acme.dev`;
  const made = await owner.client.call("invite-create", { body: { email, role: "member" } });
  const link = made.link || /(https?:\/\/\S+\/invite\/\S+)/.exec(await mailTo(email, "/invite/"))![1]!;
  await page.goto(link);
  await expect(page.getByRole("heading", { name: "Join Cadenza" })).toBeVisible();
  await page.getByRole("button", { name: "Email me a sign-in link" }).click();
  await expect(page.getByRole("heading", { name: "Check your email" })).toBeVisible();
});

test("an account invite's page stops all invites to its address, after asking", async ({ page, browserName }) => {
  const email = `no-thanks-${browserName}@acme.dev`;
  const made = await owner.client.call("invite-create", { body: { email, role: "member" } });
  await page.goto(made.link);
  await page.getByRole("link", { name: "Stop all invites to this address" }).click();
  await page.getByRole("button", { name: "Stop all invites" }).click();
  await expect(page.getByRole("heading", { name: "Invites stopped" })).toBeVisible();
  await expect(owner.client.call("invite-create", { body: { email, role: "member" } })).rejects.toThrow(/asked not to get invites/);
});

test("a share invite's collect and stop forms post", async ({ page, browserName }) => {
  const email = `new-${browserName}@acme.dev`;
  const draft = await owner.client.call("draft-save", { body: { title: "Plan", body: "# Plan\n\n- [ ] First step" } });
  const made = await owner.client.call("draft-publish", { params: { id: draft.id } });
  await owner.client.call("copy-send", { params: { id: made.artifact_id }, body: { to: email } });
  const mail = await mailTo(email, "/invites/stop?token=");
  const collect = /(https?:\/\/\S+\/invites\/(?!stop)[^\s?]+)/.exec(mail)![1]!;
  const stop = /(https?:\/\/\S+\/invites\/stop\?token=\S+)/.exec(mail)![1]!;

  // Signed out there is no form, only the way to sign in.
  await page.goto(collect);
  await expect(page.getByRole("link", { name: /^Sign in/ })).toBeVisible();
  await expect(page.getByRole("button", { name: "Get it" })).toHaveCount(0);
  // The session ends with the form open: the post gets past the origin and form checks to "sign in first".
  await page.context().addCookies([{ name: sessionCookie, value: owner.token, url: server.url }]);
  await page.goto(collect);
  await expect(page.getByRole("button", { name: "Get it" })).toBeVisible();
  await page.context().clearCookies({ name: sessionCookie });
  await page.getByRole("button", { name: "Get it" }).click();
  await expect(page.getByRole("heading", { name: "Sign in first" })).toBeVisible();

  await page.goto(stop);
  await page.getByRole("button", { name: "Stop all invites" }).click();
  await expect(page.getByRole("heading", { name: "Invites stopped" })).toBeVisible();
});

test("an error on the sign-in page moves neither the title nor the field", async ({ page }) => {
  await page.goto(`${server.url}/signin`);
  const email = page.getByRole("textbox", { name: "Email" });
  await email.fill("khai@");
  const places = async () => [(await page.getByRole("heading", { level: 1 }).boundingBox())!.y, (await email.boundingBox())!.y];
  const before = await places();
  await page.getByRole("button", { name: "Email me a sign-in code" }).click();
  await expect(page.getByRole("alert")).toBeVisible();
  expect(await places()).toEqual(before);
});
