import type { Page } from "@playwright/test";
import type { SmtpSink } from "./smtp-sink.ts";

/** Signs up in the browser with the emailed code, up to the press on Sign in. */
export async function signUp(page: Page, sink: SmtpSink, email: string): Promise<void> {
  await page.context().clearCookies();
  await page.goto("/");
  const before = sink.mail.length;
  await page.getByRole("textbox", { name: "Email" }).fill(email);
  await page.getByRole("button", { name: "Email me a sign-in code" }).click();
  await page.getByLabel("Code").fill(await sink.codeFor(email, before));
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
}
