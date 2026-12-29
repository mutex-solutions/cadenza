/**
 * Where a line may end: at a space, after a hyphen or an invisible break, and at any letter of the scripts that put no
 * space between words.
 */
const BREAKS =
  /[\s\u200b]+|(?<=-)|[\u0e00-\u0eff\u1000-\u109f\u1780-\u17ff\u2e80-\u312f\u3130-\u318f\u31a0-\u9fff\ua000-\ua4cf\uac00-\ud7af\uf900-\ufaff\uff00-\uffef]/;

/** How many letters the longest part of a title has that a line can't end in. */
export const longestWord = (title: string): number => Math.max(1, ...title.split(BREAKS).map((w) => [...w].length));
