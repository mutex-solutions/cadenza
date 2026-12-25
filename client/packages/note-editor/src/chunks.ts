// How a build must cut the editor's packages into files so that each stays under the web app's limit for a
// later chunk: the view is the largest and needs a file of its own.

/** File name → the packages it holds. */
export const EDITOR_CHUNKS: Readonly<Record<string, readonly string[]>> = {
  "cm-view": ["@codemirror/view", "style-mod", "crelt", "w3c-keyname"],
  "cm-state": ["@codemirror/state", "@marijn/find-cluster-break"],
  "cm-commands": ["@codemirror/commands"],
  "cm-search": ["@codemirror/search"],
  "cm-vim": ["@replit/codemirror-vim", "@replit/codemirror-vim-core", "@codemirror/streamparser"],
  "cm-language": ["@codemirror/language", "@lezer/common", "@lezer/highlight"],
};

/** The package a module belongs to: under pnpm the last node_modules folder in its path names it. */
function packageOf(id: string): string {
  return /.*node_modules\/((?:@[^/]+\/)?[^/]+)/.exec(id)?.[1] ?? "";
}

/** The groups for Rolldown's `output.codeSplitting`. */
export function editorChunkGroups(): { name: string; test: (id: string) => boolean }[] {
  return Object.entries(EDITOR_CHUNKS).map(([name, packages]) => ({ name, test: (id: string) => packages.includes(packageOf(id)) }));
}
