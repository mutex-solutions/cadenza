/** Connecting a company account, and why a sign-in failed on the way back. */
export const companySignin = {
  title: "Company account",
  use: "Use for sign-in.",
  connect: "Connect",
  connectName: (name: string) => `Connect ${name}`,
  connected: "Connected",
  stale: "To connect it, sign in again first.",
  signInAgain: "Sign in again",
  testAgain: "Sign in again, then choose Test sign-in within 10 minutes.",
  stillIn: "You're still signed in.",
  /** By the code in /signin?error=…, which the server chooses. */
  failed: {
    sso_refused: "Your company didn't sign you in. Try again.",
    sso_failed: "Company sign-in failed. Try again.",
    sso_away: "Can't reach your company's sign-in. Try again later.",
    sso_off: "Company sign-in is off here. Sign in another way.",
    sso_other_answer: "This sign-in expired. Start again.",
    sso_may_not_join: "Your company account can't join here. Ask your admin.",
    sso_no_email: "Your company account has no verified email.",
    sso_account_exists: "Sign in another way, then connect it in Settings.",
    sso_elsewhere: "That company account belongs to another account here.",
    sso_sign_in_again: "To connect your company account, sign in again first.",
    sso_only: "An admin has to turn SSO only off first.",
    signin_used: "This sign-in was used already. Start again.",
    signin_expired: "This sign-in expired. Start again.",
    signin_elsewhere: "This sign-in began in another browser. Start again.",
    suspended: "This account is suspended. Ask your admin.",
  },
  failedOther: "Something went wrong while signing in. Try again.",
  /** The same under a title that says already that it didn't work. */
  failedAgain: "Try again.",
} as const;
