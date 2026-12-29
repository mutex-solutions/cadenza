/* What /signin?error=… says. Anyone can write a link, so its own words are never shown: a code chooses ours. */
import { S } from "@cadenza/strings";

const { failed, failedOther } = S.companySignin;
type Code = keyof typeof failed;

/** How the sentences begin that servers up to v0.3.19 put in the link, and the code that says the same now. */
const OLD: readonly (readonly [RegExp, Code])[] = [
  [/^Connecting .+ to your account needs .+ Turn SSO only off/, "sso_only"],
  [/^Connecting .+ to your account needs a sign-in from the last 10 minutes/, "sso_sign_in_again"],
  [/^the provider did not sign you in/, "sso_refused"],
  [/^SSO sign-in failed: /, "sso_failed"],
  [/^could not reach the SSO provider/, "sso_away"],
  [/^company SSO is off on this server/, "sso_off"],
  [/^the sign-in answer (was not for this attempt|came from another provider)/, "sso_other_answer"],
  [/^Your company account may not join this server/, "sso_may_not_join"],
  [/^Your company account has no verified email/, "sso_no_email"],
  [/^an account with your email exists already/, "sso_account_exists"],
  [/^this sign-in was already used or never started/, "signin_used"],
  [/^this sign-in expired/, "signin_expired"],
  [/^this sign-in was started in another browser/, "signin_elsewhere"],
  [/^this account is suspended/, "suspended"],
];

/** Our words for the failed sign-in in an address, or undefined when it names none. */
export function failedWords(search: string): string | undefined {
  const said = new URLSearchParams(search).get("error");
  if (!said) return undefined;
  const code = Object.hasOwn(failed, said) ? (said as Code) : OLD.find(([old]) => old.test(said))?.[1];
  return code ? failed[code] : failedOther;
}
