/**
 * The screens of the v0.2 web app and whether main has them yet. A test-guide
 * case whose screens are not all here runs as test.fixme (reported, never
 * failing). When a screen's branch merges, set it to true, run the specs and
 * fix the locators in src/app.ts until its cases pass.
 */
const screens = {
  /** Full-page library, sidebar, filters, groups, row menus, routes (build/web-shell-library). */
  library: true,
  /** Artifact page: header path, ⋯ menu, question and review cards, Share, Who can read (build/web-artifact). */
  artifact: true,
  /** Canvas editor, drop and paste uploads, rename, unpublish, delete (owner artifacts in the web app). */
  canvas: true,
  /** v0.2 Settings: access levels, permissions review, machines, requests, notifications, about (build/web-settings). */
  settings: true,
  /** Public copies and share hosts (v0.2.2). */
  sharing: true,
  /** People: sending to a person, share requests, contacts, blocking (v0.2.2). */
  people: true,
  /** More than one source, bands, copies across sources (v0.2.3). */
  sources: true,
  /** Public mode: sign-in page, SSO, accounts and roles, signed-in devices, security log (v0.2.2). */
  publicMode: true,
  /** Local mode device approval: connect a phone or browser with a code (v0.2.1). */
  devices: true,
  /** Export as a .cadenza file and open one (v0.2.1). */
  files: true,
  /** Phone and Fold layouts of the web app: edge swipe, pull to check, long-press sheets. */
  phone: true,
  /** Themes, text size and fonts. */
  look: true,
  /** Keyboard shortcuts, the ? list and the Keyboard setting. */
  keyboard: true,
  /** Settings → Notifications beyond the browser switch: private titles, quiet hours. */
  notifyPrefs: true,
} satisfies Record<string, boolean>;

export type Screen = keyof typeof screens;

/** The screens a case needs that main does not have yet. */
export function missing(needs: readonly Screen[]): Screen[] {
  return needs.filter((s) => !screens[s]);
}

/**
 * Cases whose screens are on main but which fail on a known gap against the
 * test guide: fixme with the reason, until the gap is fixed.
 */
export const knownGaps: Record<string, string> = {
  "perm-all": "Settings → Access → All permissions: Remove has no Undo yet",
  "ask-q": "Answer again once the agent has the answer needs a correction reply on the server (#ISSUE_ANSWER_AGAIN)",
  "ask-change": "Change… on a review can't point at a block yet (#ISSUE_REVIEW_BLOCK)",
  "own-edit": "The editor can't say how many agents read the canvas: the server gives no reader count yet (#ISSUE_READERS)",
  "own-manage": "Delete is immediate on the server, so its message has no Undo yet (#ISSUE_DELETE_UNDO)",
  "sh-copy": "Remove copy is immediate on the host, so it has no Undo yet (#ISSUE_DELETE_UNDO)",
  "v6-delete-copies": "Delete is immediate on the server, so its message has no Undo yet (#ISSUE_DELETE_UNDO)",
  "ask-pub":
    "An agent's publish request shows only on the Shared page: no card on the artifact, and no reason from the agent (#ISSUE_PUBLISH_CARD)",
  "pl-shared": "Needs a Public-mode source in the seed where Mai Tran and Alex Le share with you (#ISSUE_PEOPLE_SEED)",
  "pl-notify": "Needs a Public-mode source in the seed where Mai Tran and Alex Le share with you (#ISSUE_PEOPLE_SEED)",
  "pl-consent": "Needs a Public-mode source in the seed where Mai Tran and Alex Le share with you (#ISSUE_PEOPLE_SEED)",
  "pl-people": "Needs a Public-mode source in the seed where Mai Tran and Alex Le share with you (#ISSUE_PEOPLE_SEED)",
  "perm-person": "Needs a Public-mode source in the seed where Mai Tran and Alex Le share with you (#ISSUE_PEOPLE_SEED)",
  "pl-send": "Needs a Public-mode source in the seed where Alex Le has an account to send to (#ISSUE_PEOPLE_SEED)",
  "pl-link": "Open a link is a page, not the mock's dialog, and a public link has no Save to library (#ISSUE_OPEN_LINK)",
  "v6-send": "An agent's send request shows only on the Shared page: no card on the artifact (#ISSUE_PUBLISH_CARD)",
  ...Object.fromEntries(
    [
      "acct",
      "pl-signin",
      "src-bands",
      "src-path",
      "src-copy",
      "src-copy-gone",
      "src-agent-cross",
      "src-signout",
      "src-share",
      "src-settings",
      "src-notify",
      "src-address",
    ].map((id) => [
      id,
      "The web app has one source: more than one (bands, the source in paths and messages, Save a copy) is phone-only (#ISSUE_WEB_SOURCES)",
    ]),
  ),
  "au-page": "The sign-in page in Public mode needs a Public-mode server; each worker runs a Local one (#ISSUE_PUBLIC_E2E)",
  "v6-roles": "Accounts and reports need a Public-mode server with a second account and a report (#ISSUE_PUBLIC_E2E)",
  "pl-mode":
    "Switching Local ↔ Public in Settings would change the worker's shared server; it is locked by CADENZA_MODE there (#ISSUE_PUBLIC_E2E)",
  "au-devices": "Signing a device out has no Undo yet, and the seed has no second signed-in device (#ISSUE_DELETE_UNDO)",
  "v6-device": "Connect a phone shows no QR code of this server's address, as the mock does (#ISSUE_DEVICE_QR)",
  "src-import-dup": "Opening a .cadenza file you already have doesn't say so, and has no Add anyway (#ISSUE_FILE_DUP)",
  ...Object.fromEntries(
    ["ph-basics", "ph-long", "ph-fold", "src-filter-phone"].map((id) => [
      id,
      "The web app at phone and Fold widths has no touch layer yet: edge swipe, pull to check, long-press and filter sheets (#ISSUE_WEB_PHONE)",
    ]),
  ),
  "v6-data": "Settings → Data has no Delete account yet (#83)",
  "ask-read": "Undo after answering an access request removes the grant but doesn't reopen the request (#ISSUE_DELETE_UNDO)",
};
