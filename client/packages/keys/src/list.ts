/**
 * The one list of keys: every action and what runs it. The matcher, the `?` list and the command bar all read it;
 * the words the last two show are in sheet.ts, which loads with them and not with the first screen.
 */

/**
 * What runs each action: "/", "ctrl K", "shift G", "g then i" (one key after the other). Where two actions share a
 * key, the one listed first runs first (j moves in a list before it scrolls).
 */
export const KEYS = {
  search: ["/", "ctrl K"],
  commands: [":", "ctrl ;"],
  help: ["?"],
  back: ["esc"],
  "go-back": ["u", "backspace"],
  undo: ["ctrl Z"],

  "go-library": ["g then l"],
  "go-inbox": ["g then i"],
  "go-recent": ["g then r"],
  "go-shared": ["g then h"],
  settings: ["g then s", ","],
  "go-clients": ["g then c"],
  "go-admin": ["g then a"],
  "artifact-next": ["g then n"],
  "artifact-prev": ["g then p"],

  "list-next": ["j", "↓"],
  "list-prev": ["k", "↑"],
  "list-first": ["g then g", "home"],
  "list-last": ["shift G", "end"],
  "list-page-down": ["control D", "pgdn"],
  "list-page-up": ["control U", "pgup"],
  open: ["o", "enter"],
  star: ["s", "*"],
  menu: ["."],
  filters: ["f"],
  "sidebar-toggle": ["shift L"],
  "sidebar-focus": ["shift H"],

  "scroll-down": ["j"],
  "scroll-up": ["k"],
  "scroll-half-down": ["control D"],
  "scroll-half-up": ["control U"],
  "scroll-top": ["g then g"],
  "scroll-bottom": ["shift G"],
  "section-next": ["] then ]", "shift J"],
  "section-prev": ["[ then [", "shift K"],
  versions: ["v"],
  "round-prev": ["h"],
  "round-next": ["l"],
  "page-prev": ["shift P"],
  "page-next": ["shift N"],
  contents: ["shift C"],
  comment: ["c"],
  share: ["shift S"],
  "copy-link": ["y"],
  "copy-id": ["i"],
  "who-can-read": ["w"],
  width: ["shift W"],
  edit: ["e"],
  export: ["x"],
  delete: ["d"],

  request: ["r"],
  "question-next": ["] then q"],
  "question-prev": ["[ then q"],
  pick: ["1", "2", "3", "4", "5", "6", "7", "8", "9"],
  approve: ["a"],
  deny: ["n"],
  queue: ["q"],
  "send-note": ["ctrl enter"],
} as const satisfies Record<string, readonly string[]>;

export type KeyId = keyof typeof KEYS;
