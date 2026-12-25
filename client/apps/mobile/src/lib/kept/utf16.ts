// The text of a file saved as UTF-16, as Windows often does: the phone's own reader takes every file for UTF-8.
import { base64Bytes } from "@cadenza/app-transport";

/** Base64 of the mark such a file starts with: FF FE, or FE FF with the high byte first. */
const MARKED = /^\/(\/[4-7]|v[89+/])/;
const AT_ONCE = 8192;

/** The text without its mark, or undefined for any other file. */
export function utf16Text(base64: string): string | undefined {
  if (!MARKED.test(base64)) return undefined;
  const bytes = base64Bytes(base64);
  const high = bytes[0] === 0xfe ? 0 : 1;
  let text = "";
  for (let at = 2; at + 1 < bytes.length; at += 2 * AT_ONCE) {
    const units: number[] = [];
    for (let i = at; i + 1 < bytes.length && units.length < AT_ONCE; i += 2)
      units.push(((bytes[i + high] ?? 0) << 8) | (bytes[i + 1 - high] ?? 0));
    text += String.fromCharCode(...units);
  }
  return text;
}
