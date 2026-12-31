/** The alphabet of text on a key card, including joined emoji. */
export const hidden =
  /\u200d|[\u{e0100}-\u{e01ef}]|[\u034f\u17b4\u17b5\u180b-\u180d\u180f\ufe00-\ufe0f]|[\u115f\u1160\u2800\u3164\uffa0\u{1d159}]/u;
// Emoji bases exclude keycap characters, regional indicators and modifiers.
const emoji = String.raw`(?![0-9#*\p{Regional_Indicator}\p{Emoji_Modifier}])\p{Emoji}[\ufe0e\ufe0f]?\p{Emoji_Modifier}?`;
export const joined = new RegExp(`${emoji}(?:\\u200d${emoji})*`, "gu");

/**
 * Whether a name or a reason has something that shows by itself: more than spaces, the signs that go onto a letter and
 * the letters that show nothing.
 */
export const showsLetter = (text: string): boolean => Array.from(text).some((c) => /[^\p{Z}\p{M}\p{C}]/u.test(c) && !hidden.test(c));

export const visibleText = (text: string): boolean =>
  !/[^ \p{L}\p{Nd}\p{M}\p{P}\p{S}\u200d]/u.test(text) && (!hidden.test(text) || !hidden.test(text.replace(joined, "*")));
