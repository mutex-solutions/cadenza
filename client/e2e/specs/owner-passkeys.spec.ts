import { execFile } from "node:child_process";
import { join } from "node:path";
import { expect, test } from "@playwright/test";
import { sessionCookie, signInOwner } from "../src/owner.ts";
import { serverBin } from "../src/paths.ts";
import { startServer, type RunningServer } from "../src/server.ts";

const password = "a brand new password 1";

/** Runs an owner command on the server's own computer; the output, whatever the exit code. */
function owner(server: RunningServer, command: string, input = ""): Promise<string> {
  const env = {
    ...process.env,
    CADENZA_PUBLIC_URL: server.url,
    CADENZA_DATA_DIR: join(server.dir, "data"),
    CADENZA_DATABASE: `sqlite:${join(server.dir, "data", "cadenza.db")}`,
  };
  return new Promise((resolve) => {
    const p = execFile(serverBin(), ["owner", command], { env }, (_err, stdout, stderr) => resolve(stdout + stderr));
    p.stdin?.end(input);
  });
}

test("the owner lost every passkey: the server's command lets the password in again", async ({ browser, browserName }) => {
  test.skip(browserName !== "chromium", "only Chromium lends a test a passkey (DevTools' virtual authenticator)");
  test.slow();
  // By name, not number: passkeys need a domain.
  const server = await startServer({ CADENZA_MODE: "public", CADENZA_WEB_SOURCES: "off" }, "localhost");
  try {
    const { token } = await signInOwner(server.url, server.log());
    const mine = await browser.newContext({ baseURL: server.url });
    await mine.addCookies([{ name: sessionCookie, value: token, url: server.url }]);
    const page = await mine.newPage();
    const cdp = await mine.newCDPSession(page);
    await cdp.send("WebAuthn.enable");
    await cdp.send("WebAuthn.addVirtualAuthenticator", {
      options: {
        protocol: "ctap2",
        transport: "internal",
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: true,
        automaticPresenceSimulation: true,
      },
    });
    await page.goto("/settings/account");
    await page.getByRole("button", { name: "Add a passkey" }).last().click();
    await page.getByRole("button", { name: "I saved them" }).click();

    const fresh = await (await browser.newContext({ baseURL: server.url })).newPage();
    await fresh.goto("/");
    await expect(fresh.getByRole("button", { name: "Continue with a passkey" })).toBeVisible();
    await expect(fresh.getByRole("button", { name: "Sign in with a password" })).toHaveCount(0);

    expect(await owner(server, "remove-passkeys")).toContain("another Cadenza server is using this database");
    await server.outage(async () => {
      expect(await owner(server, "remove-passkeys")).toMatch(
        /Removed the owner's passkey\.\nSigned the owner out on every browser and phone\.[^]*sign in with the owner's password/,
      );
      await owner(server, "reset-password", `${password}\n`);
    });
    await page.goto("/"); // the browser that had the passkey
    await expect(page.getByRole("button", { name: "Sign in with a password" })).toBeVisible();
    await fresh.reload();
    await fresh.getByRole("button", { name: "Sign in with a password" }).click();
    await fresh.getByLabel("Password").fill(password);
    await fresh.getByRole("button", { name: "Sign in with the password" }).click();
    await expect(fresh.getByRole("heading", { name: /^Library/ })).toBeVisible();
    await fresh.goto("/settings/account");
    await fresh.getByRole("button", { name: /^Security log/ }).click();
    await expect(fresh.getByText("Passkey removed, on the server's command line")).toBeVisible();
  } finally {
    await server.stop();
  }
});
