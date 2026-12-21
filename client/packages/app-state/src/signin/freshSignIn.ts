// Deleting an account or changing how it signs in needs a sign-in from the last 10 minutes; these spot the server's
// refusal and send the person to sign in again.
import { ApiError } from "@cadenza/app-transport";

export function needsFreshSignIn(e: unknown): boolean {
  return e instanceof ApiError && e.status === 403 && /sign-in from the last/i.test(e.message);
}

/** Sign out here and come back to `back` after signing in again. */
export async function signInAgain(client: { call: (name: "logout") => Promise<unknown> }, go: (url: string) => void, back: string) {
  await client.call("logout").catch(() => undefined);
  go(`/signin?return=${encodeURIComponent(back)}`);
}
