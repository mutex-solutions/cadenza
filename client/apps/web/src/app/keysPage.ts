// Keys for agents has a page of its own, with a policy and hashes that no other screen has (scripts/keys-page.mjs). It is
// entered and left by loading it, never by a move inside the app.

const HOME = "/settings/agent-keys";
export const isKeysPath = (path: string): boolean => path === HOME || path.startsWith(`${HOME}/`);

/**
 * Whether this is that page, at an address it is sent with its policy for: static files are also found by their own name,
 * in any spelling. The development server has only one page.
 */
export const onKeysPage = (): boolean =>
  isKeysPath(location.pathname) && (import.meta.env.DEV || !!document.querySelector('meta[name="cadenza-page"]'));
