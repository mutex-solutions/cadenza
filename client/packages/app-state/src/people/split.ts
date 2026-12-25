/** Finds the people in typed or pasted text: "a@x.com, @bao", a column from a sheet, or a mail's "Mai Tran <mai@x.com>". */

/** What separates people, as a comma does. A space doesn't: "Mai Tran" is one wrong entry, not two people. */
const ENDS_LINE = /[;\n\r]/;
const BRACKETED = /<\s*([^<>\s]+@[^<>\s]+)\s*>/;
/** A name in quotes before an address in <>; it may hold commas. */
const QUOTED_NAME = /"[^"\n\r]*"(?=[^",;\n\r<>]*<)/g;

const tidy = (part: string): string => part.trim().replace(/^mailto:/i, "");

/** The entries between commas. With surnameFirst the entry before "Mai <mai@x.com>" is her surname, unless it has an @. */
function splitLine(line: string, surnameFirst: boolean): string[] {
  const parts = line.replaceAll(">", ">,").split(",");
  return parts.flatMap((part, i) => {
    const address = BRACKETED.exec(part)?.[1];
    // The rest is a name, whatever it holds: "Mai @work <mai@x.com>" is one person.
    if (address) return [address];
    if (surnameFirst && !part.includes("@") && BRACKETED.test(parts[i + 1] ?? "")) return [];
    // Spaces separate only addresses that say what they are: each has an @.
    const words = part.trim().split(/\s+/);
    return words.every((w) => w.includes("@")) ? words : [part];
  });
}

/**
 * The entries in text, in order. "Tran, Mai <mai@x.com>" is one person in a list whose people a semicolon or a line
 * break separates; else the comma does, and Tran is an entry to look at.
 */
export function splitPeople(text: string): string[] {
  const lines = text
    .replace(QUOTED_NAME, "")
    .split(ENDS_LINE)
    .filter((line) => line.trim());
  return lines
    .flatMap((line) => splitLine(line, lines.length > 1))
    .map(tidy)
    .filter(Boolean);
}

/** Text that holds a list, or a person as mail programs copy one: it is taken as a whole. */
export const isPeople = (text: string): boolean => splitPeople(text).length > 1 || BRACKETED.test(text);

/** Where the last ended entry of text ends, 0 for none. */
export const endOfPeople = (text: string): number => Math.max(...[",", ";", "\n", "\r"].map((end) => text.lastIndexOf(end))) + 1;
