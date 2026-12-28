/**
 * Whether library search finds a text by anything: a letter, a digit or a sign (searchWords.ts, which the web app's first
 * load leaves out). U+FFFD stands for broken text.
 */
export const hasWords = (text: string): boolean => /(?!\ufffd)[\p{L}\p{Nd}\p{So}]/u.test(text);
