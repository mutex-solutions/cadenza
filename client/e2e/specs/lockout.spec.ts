import { expect, test, type Page } from "@playwright/test";
import { sessionCookie } from "../src/owner.ts";
import { startServer, type RunningServer } from "../src/server.ts";
import { startSmtpSink, type SmtpSink } from "../src/smtp-sink.ts";

const email = "owner@acme.dev";

/** Signs the owner in with an emailed code; the first time makes the owner. */
async function signIn(server: RunningServer, mail: SmtpSink): Promise<string> {
  const post = (path: string, body: object, cookie = "") =>
    fetch(`${server.url}/api/v1${path}`, {
      method: "POST",
      headers: { "content-type": "application/json", ...(cookie && { cookie }) },
      body: JSON.stringify(body),
    });
  const before = mail.mail.length;
  const asked = await post("/auth/email", { email });
  const cookie = asked.headers
    .getSetCookie()
    .map((c) => c.split(";")[0])
    .join("; ");
  const { attempt } = (await asked.json()) as { attempt: string };
  const signedIn = await post("/auth/email/code", { attempt, code: await mail.codeFor(email, before) }, cookie);
  const token = new RegExp(`${sessionCookie}=([^;]+)`).exec(signedIn.headers.getSetCookie().join("\n"))?.[1];
  if (!token) throw new Error(`no session: ${signedIn.status} ${await signedIn.text()}`);
  return token;
}

async function offersEmail(page: Page): Promise<void> {
  await page.goto("/");
  await expect(page.getByLabel("Email", { exact: true })).toBeVisible();
}

// An address with a number has no passkeys; with a name they are on, but this owner has none.
for (const host of ["127.0.0.1", "localhost"]) {
  test(`the email code stays on while the owner has no other way in, on ${host}`, async ({ browser }) => {
    const mail = await startSmtpSink();
    const env = {
      CADENZA_MODE: "public",
      CADENZA_OWNER_EMAIL: email,
      CADENZA_SMTP_URL: mail.url,
      CADENZA_SMTP_FROM: "Cadenza <c@e2e.test>",
    };
    const server = await startServer(env, host);
    try {
      const mine = await browser.newContext({ baseURL: server.url });
      await mine.addCookies([{ name: sessionCookie, value: await signIn(server, mail), url: server.url }]);
      const page = await mine.newPage();
      await page.goto("/admin/signin");
      const code = page.getByRole("switch", { name: "Email code" });
      await code.click();
      const why = page.getByRole("alert");
      await expect(why).toHaveText("Add a passkey or a password first.");
      await expect(code).toHaveAttribute("aria-checked", "true");
      const said = (await why.boundingBox())!;
      const next = (await page.getByRole("switch", { name: "Password" }).boundingBox())!;
      expect(said.y).toBeGreaterThan((await code.boundingBox())!.y);
      expect(said.y + said.height).toBeLessThan(next.y);

      await offersEmail(await (await browser.newContext({ baseURL: server.url })).newPage());
      expect(await signIn(server, mail)).not.toBe("");
    } finally {
      await server.stop();
      await mail.stop();
    }
  });
}
