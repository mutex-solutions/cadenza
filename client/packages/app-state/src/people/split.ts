/** Finds the people in typed or pasted text: "a@x.com, @bao", a column from a sheet, or a mail's "Mai Tran <mai@x.com>". */

/** What ends one person while you type. A space doesn't: "Mai Tran" is one wrong entry, not two people. */
const ENDS_PERSON = /[,;\n\r]/;
const BRACKETED = /<\s*([^<>\s]+@[^<>\s]+)\s*>/;

const tidy = (part: string): string => part.trim().replace(/^mailto:/i, "");

/**
 * The entries in text, in order. Spaces separate only addresses that say what they are: each has an @. In a list
 * copied from a mail, with addresses in <>, what has no @ is somebody's name and is left out.
 */
export function splitPeople(text: string): string[] {
  const mail = BRACKETED.test(text);
  const parts = text
    .replace(new RegExp(BRACKETED, "g"), ",$1,")
    .split(ENDS_PERSON)
    .flatMap((part) => {
      const words = part.trim().split(/\s+/);
      if (words.every((w) => w.includes("@"))) return words;
      return mail ? words.filter((w) => w.includes("@")) : [part];
    });
  return parts.map(tidy).filter(Boolean);
}

/** Text that holds a list, or a person as mail programs copy one: it is taken as a whole. */
export const isPeople = (text: string): boolean => splitPeople(text).length > 1 || BRACKETED.test(text);

/** Where the last ended entry of text ends, 0 for none. */
export const endOfPeople = (text: string): number => Math.max(...[",", ";", "\n", "\r"].map((end) => text.lastIndexOf(end))) + 1;
