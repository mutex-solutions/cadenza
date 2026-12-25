// Admin → Sign-in saves only what the admin changed, so a page opened long ago never undoes another admin's change.
import { askServerHas } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { SigninSettings, SigninSettingsChange } from "@cadenza/app-transport/api";

/**
 * Changes the named sign-in settings. An older server takes only all of them at once: they are read again first. When the server
 * can't say which it is, nothing is saved.
 */
export async function changeSigninSettings(client: Client, change: SigninSettingsChange): Promise<SigninSettings> {
  if (await askServerHas(client, "one-setting")) return client.call("signin-settings-change", { body: change });
  const now = await client.call("signin-settings");
  return client.call("signin-settings-set", { body: { ...now, ...change } });
}
