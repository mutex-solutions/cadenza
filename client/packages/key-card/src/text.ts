/** Which text a message about a key may hold, and how bytes stand in it. The helper and the server have the same rules. */

import { hidden, showsLetter, visibleText } from "@cadenza/app-transport/keyText";

export const utf8 = (text: string): Uint8Array => new TextEncoder().encode(text);

/** For what a program wrote: visible ASCII and spaces. */
export const isPlain = (text: string): boolean => /^[ -~]*$/.test(text);

/** @internal Exported for tests. For what an agent or a person wrote. limit: in bytes. */
export const isReadable = (text: string, limit: number): boolean => utf8(text).length <= limit && visibleText(text);

export const isPathText = (text: string, limit: number): boolean => isReadable(text, limit) && !hidden.test(text);

/** One rule for everything an agent says, its name, its reason and its labels: it fits and has a letter that shows. */
export const isWords = (text: string, limit: number): boolean => isReadable(text, limit) && showsLetter(text);

/** The same rule for a part of a command, which may also be empty or plain spaces: a card shows both. */
export const isArgument = (text: string, limit: number): boolean => isReadable(text.replace(/[\t\n]/g, " "), limit);

/** Whether the text has half a letter, which would silently become another one on its way. */
export const isBroken = (text: string): boolean => /[\ud800-\udfff]/u.test(text);

export const toBase64 = (bytes: Uint8Array): string =>
  btoa(Array.from(bytes, (b) => String.fromCharCode(b)).join(""))
    .replaceAll("+", "-")
    .replaceAll("/", "_")
    .replaceAll("=", "");

/** Reads the one spelling toBase64 writes, or nothing. */
export function fromBase64(text: string): Uint8Array | undefined {
  try {
    const bytes = Uint8Array.from(atob(text.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));
    return toBase64(bytes) === text ? bytes : undefined;
  } catch {
    return undefined;
  }
}
