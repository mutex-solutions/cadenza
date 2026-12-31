// Admin → Sign-in saves only what the admin changed, so a page opened long ago never undoes another admin's change.
import { askServerHas, heardHas } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { SigninSettings, SigninSettingsChange, SSOSettings, SSOSettingsChange } from "@cadenza/app-transport/api";

/**
 * Changes the named sign-in settings. An older server takes company SSO only whole, or only everything at once: what it has is
 * read again first. When the server can't say which it is, nothing is saved.
 */
export async function changeSigninSettings(client: Client, change: SigninSettingsChange): Promise<SigninSettings> {
  const { sso_change, ...rest } = change;
  if (await askServerHas(client, sso_change ? "one-sso-setting" : "one-setting"))
    return client.call("signin-settings-change", { body: change });
  const now = await client.call("signin-settings");
  if (sso_change) rest.sso = wholeSSO(now.sso, sso_change);
  if (heardHas(client, "one-setting")) return client.call("signin-settings-change", { body: rest });
  return client.call("signin-settings-set", { body: { ...now, ...rest } });
}

/** Company SSO with the change. The client ID there is belongs to its issuer, so another one doesn't take it over. */
function wholeSSO(now: SSOSettings = { on: false, name: "", issuer: "", client_id: "" }, change: SSOSettingsChange): SSOSettings {
  const another = change.issuer !== undefined && change.issuer !== now.issuer;
  return { ...now, ...(another && { client_id: "" }), ...change };
}
