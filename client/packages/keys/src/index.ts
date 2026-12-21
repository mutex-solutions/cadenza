/**
 * @packageDocumentation
 * The keyboard shortcut registry: which keys do what on each screen, the
 * rows of the help sheet and the lines of the command bar.
 */
export type { KeyId } from "./list.ts";
export { createMatcher } from "./registry.ts";
export { commands, helpRows } from "./sheet.ts";
