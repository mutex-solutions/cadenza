/** Which text a message about a key may hold, and how bytes stand in it. The helper and the server have the same rules. */

/**
 * Letters that don't show, or change how the rest shows. A fixed list, for Go and the phone know different versions of
 * Unicode. Half a letter (U+D800 to U+DFFF) is no text at all.
 */
const refused: readonly (readonly [number, number])[] = [
  [0x0000, 0x001f],
  [0x007f, 0x009f],
  [0x00ad, 0x00ad],
  [0x061c, 0x061c],
  [0x180e, 0x180e],
  [0x200b, 0x200f],
  [0x2028, 0x202e],
  [0x2060, 0x206f],
  [0xd800, 0xdfff],
  [0xe000, 0xf8ff],
  [0xfeff, 0xfeff],
  [0xfff9, 0xfffb],
  [0xe0000, 0x10ffff],
];

export const utf8 = (text: string): Uint8Array => new TextEncoder().encode(text);

/** For what a program wrote: visible ASCII and spaces. */
export const isPlain = (text: string): boolean => /^[ -~]*$/.test(text);

/** For what an agent or a person wrote. limit: in bytes. */
export const isReadable = (text: string, limit: number): boolean =>
  utf8(text).length <= limit &&
  Array.from(text, (letter) => letter.codePointAt(0) ?? 0).every((c) => !refused.some(([first, last]) => c >= first && c <= last));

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
