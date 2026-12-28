import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "@playwright/test";
import { e2eDir } from "../src/paths.ts";

// Every case of the test guide, by group and spec file. A case added to the guide is added here and to its spec.
const guide: Record<string, string[]> = {
  "library.spec.ts": [
    "lib-land",
    "lib-filter",
    "lib-chips",
    "lib-one-agent",
    "lib-search",
    "lib-groupby",
    "lib-order",
    "lib-star",
    "lib-rowmenu",
    "lib-arrive",
    "lib-rows",
  ],
  "reading.spec.ts": [
    "web-sidebar",
    "web-crumb",
    "web-collapse",
    "web-library",
    "web-menu",
    "web-menus-dialogs",
    "web-theme",
    "web-upload",
    "web-late",
  ],
  "phone.spec.ts": ["ph-basics", "ph-long", "ph-fold", "ph-frame"],
  "ask.spec.ts": ["ask-q", "ask-ok", "ask-change", "ask-read", "ask-pub"],
  "own.spec.ts": ["own-canvas", "own-edit", "own-manage", "acc-levels", "own-who"],
  "sharing.spec.ts": ["sh-copy", "sh-new", "sh-hosts"],
  "people.spec.ts": [
    ...["pl-shared", "pl-notify", "pl-consent", "pl-people", "pl-send", "pl-link", "pl-signin", "acct", "pl-mode"],
    ...["au-sso", "au-devices", "au-page", "perm-person", "perm-all", "file-export", "file-open", "pl-applinks"],
  ],
  "sources.spec.ts": [
    ...["src-bands", "src-one", "src-filter", "src-filter-phone", "src-empty", "src-path", "src-copy", "src-copy-gone"],
    ...["src-import-dup", "src-agent-cross", "src-signout", "src-share", "src-settings", "src-notify", "src-address"],
  ],
  "settings.spec.ts": [
    ...["v6-device", "v6-level-review", "v6-follow", "v6-notify", "v6-data", "v6-roles", "v6-mute", "v6-send"],
    ...["v6-delete-copies", "set-mach", "set-keys", "set-about", "set-pictures"],
  ],
  "keyboard.spec.ts": ["kb-tab", "kb-keys", "kb-scroll", "kb-sr", "kb-motion"],
  "look.spec.ts": ["look-schemes", "look-text", "look-fonts"],
};

const declared = /(?:guideCase|manualCase)\(\s*"([^"]+)"/g;

test("every test-guide case has exactly one test, in its group's spec", () => {
  const specs = readdirSync(join(e2eDir, "specs")).filter((f) => f.endsWith(".spec.ts"));
  for (const file of specs) {
    const ids = [...readFileSync(join(e2eDir, "specs", file), "utf8").matchAll(declared)].map((m) => m[1]);
    expect(ids, file).toEqual(guide[file] ?? []);
  }
  expect(Object.keys(guide).filter((f) => !specs.includes(f))).toEqual([]);
});
