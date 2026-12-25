/** The file name an export gets, as the server names it: the title's letters and digits in any language, at most 40 characters. */
export function cadenzaFileName(title: string): string {
  // Without what shows nothing: joiners inside Persian and Sinhala words, an emoji's selector, marks that turn text around.
  const seen = title.replace(/[\p{Cf}\p{Default_Ignorable_Code_Point}]+/gu, "").normalize("NFC");
  // One letter at a time and its first character only, as the server lowers them ("İ" is "i", a last "Σ" is "σ").
  const lower = Array.from(seen, (c) => Array.from(c.toLowerCase())[0]).join("");
  // A word starts with a letter or digit, so a mark without its letter, as after an emoji, is left out.
  const letters = Array.from((lower.match(/[\p{L}\p{N}][\p{L}\p{M}\p{N}]*/gu) ?? []).join("-"));
  let end = Math.min(40, letters.length);
  while (end > 0 && /^\p{M}/u.test(letters[end] ?? "")) end--;
  return `${letters.slice(0, end).join("").replace(/-$/, "") || "artifact"}.cadenza`;
}
