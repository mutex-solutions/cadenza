/**
 * The screens of the v0.2 web app and whether main has them yet. A test-guide
 * case whose screens are not all here runs as test.fixme (reported, never
 * failing). When a screen's branch merges, set it to true, run the specs and
 * fix the locators in src/app.ts until its cases pass.
 */
export const screens = {
  /** Full-page library, sidebar, filters, groups, row menus, routes (build/web-shell-library). */
  library: false,
  /** Artifact page: header path, ⋯ menu, question and review cards, Share, Who can read (build/web-artifact). */
  artifact: false,
  /** Canvas editor, drop and paste uploads, rename, unpublish, delete (owner artifacts in the web app). */
  canvas: false,
  /** v0.2 Settings: access levels, permissions review, machines, requests, notifications, about (build/web-settings). */
  settings: false,
  /** Public copies and share hosts (v0.2.2). */
  sharing: false,
  /** People: sending to a person, share requests, contacts, blocking (v0.2.2). */
  people: false,
  /** More than one source, bands, copies across sources (v0.2.3). */
  sources: false,
  /** Public mode: sign-in page, SSO, accounts and roles, signed-in devices, security log (v0.2.2). */
  publicMode: false,
  /** Local mode device approval: connect a phone or browser with a code (v0.2.1). */
  devices: false,
  /** Export as a .cadenza file and open one (v0.2.1). */
  files: false,
  /** Phone and Fold layouts of the web app: edge swipe, pull to check, long-press sheets. */
  phone: false,
  /** Themes, text size and fonts. */
  look: false,
  /** Keyboard shortcuts, the ? list and the Keyboard setting. */
  keyboard: false,
} satisfies Record<string, boolean>;

export type Screen = keyof typeof screens;

/** The screens a case needs that main does not have yet. */
export function missing(needs: readonly Screen[]): Screen[] {
  return needs.filter((s) => !screens[s]);
}
