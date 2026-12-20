/**
 * An app waiting for this sign-in, from ?app_challenge=…&app_redirect=….
 * Its own module so the shell, which reads it on every load, doesn't pull the sign-in wording into its chunk.
 */
export function appRequest(search: string): { challenge: string; redirect: string } | undefined {
  const q = new URLSearchParams(search);
  const challenge = q.get("app_challenge");
  const redirect = q.get("app_redirect");
  return challenge && redirect ? { challenge, redirect } : undefined;
}
