/**
 * An app waiting for this sign-in: from ?app_challenge=…&app_redirect=…
 * Its own module: the web app's shell reads it on every load, and a module
 * goes whole into one chunk, so the sign-in wording stays with the lazy pages.
 */
export function appRequest(search: string): { challenge: string; redirect: string } | undefined {
  const q = new URLSearchParams(search);
  const challenge = q.get("app_challenge");
  const redirect = q.get("app_redirect");
  return challenge && redirect ? { challenge, redirect } : undefined;
}
