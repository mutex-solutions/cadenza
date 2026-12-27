/** The rules and words of @names both apps share. The API says "handle" for the name without its @. */
import { ApiError, errorLine } from "@cadenza/app-transport";
import type { PeopleSettings, Person, SourceHandle } from "@cadenza/app-transport/api";
import { validEmail, validHandle } from "../sharing/recipient.ts";

export const NAME_RULE = "Use 2–32 lowercase letters, digits, dots, dashes or underscores. Start with a letter or digit.";

/** The longest name made from other words, so that two digits still fit behind it. */
const MADE_LENGTH = 28;

/** Whether this server gives everybody a name. One before v0.3.8 and a Local one don't, and get no screen and no line. */
export function knowsNames(p: PeopleSettings): boolean {
  return p.people_field !== undefined;
}

/** The name kept for you that nobody sees yet, or "" when yours is live or there is none. */
export function keptName(p: Pick<SourceHandle, "handle" | "suggested">): string {
  return p.handle ? "" : (p.suggested ?? "");
}

/** Under the field of the screen after sign-up: what the server made the name from, until another one is typed. */
export function madeFrom(p: PeopleSettings, typed = startName(p)): string {
  if (startName(p) && typed !== startName(p)) return "You can change it later.";
  const later = "You can change it now or later.";
  switch (p.suggested_from) {
    case "email":
      return `Made from your email. ${later}`;
    case "company":
      return `Made from your company account. ${later}`;
    case "name":
      return `Made from your name. ${later}`;
    case "export":
      return `From the account you moved here. ${later}`;
    default:
      return startName(p)
        ? `Made up, so that you have one. ${later}`
        : "For example your first name. 2–32 lowercase letters, digits, dots, dashes or underscores.";
  }
}

/** What the field of that screen starts with: nothing when the name was made up and there is no email to tell you apart by. */
export function startName(p: PeopleSettings): string {
  return p.suggested_from === "nothing" && !p.email ? "" : keptName(p);
}

/** A name as it was typed, without its @; capitals, which phones put first, become small. */
export function typedName(text: string): string {
  return text.trim().replace(/^@/, "").toLowerCase();
}

/**
 * A name made from other words: "Mai Trần" gives "mai.tran", an email what is before its @. "" when nothing is left.
 * @internal Exported for its tests.
 */
export function nameFrom(text: string): string {
  const words = validEmail(text) ? text.trim().replace(/[+@].*$/, "") : text;
  const name = words
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .toLowerCase()
    .replace(/đ/g, "d")
    .replace(/[^a-z0-9_-]+/g, ".")
    .replace(/^[._-]+/, "")
    .slice(0, MADE_LENGTH)
    .replace(/[._-]+$/, "");
  return validHandle(name) ? name : "";
}

/** Why a typed name was not taken, and names to press on instead. */
export interface NameRefusal {
  error: string;
  /** `Available:` for names the server says are free, `Try:` for one nobody has checked. */
  offer: "Available:" | "Try:";
  names: readonly string[];
}

export const NO_REFUSAL: NameRefusal = { error: "", offer: "Available:", names: [] };

/** What is wrong with the letters of a typed name, or undefined. Whether it is free is only asked when you go on. */
export function letterProblem(text: string): NameRefusal | undefined {
  if (validHandle(typedName(text))) return undefined;
  const made = nameFrom(text);
  return { error: NAME_RULE, offer: "Try:", names: made ? [made] : [] };
}

/** What the server says against a name; undefined when the error is not about the name. */
export function nameRefusal(e: unknown, name: string): NameRefusal | undefined {
  if (!(e instanceof ApiError)) return undefined;
  if (e.reason === "handle_not_free") return { error: `@${name} isn't available.`, offer: "Available:", names: e.free };
  if (e.reason === "handle_too_soon" || e.kind === "invalid") return { ...NO_REFUSAL, error: errorLine(e) };
  if (e.rateLimited) return { ...NO_REFUSAL, error: `Too many tries. Try again in ${waitWords(e.retryAfter ?? 60)}.` };
  return undefined;
}

function waitWords(seconds: number): string {
  const minutes = Math.ceil(seconds / 60);
  return minutes === 1 ? "a minute" : `${minutes} minutes`;
}

const YEAR_AFTER = 300 * 24 * 60 * 60 * 1000;

const dateWords = (ms: number, now: number, parts: Intl.DateTimeFormatOptions): string =>
  new Date(ms).toLocaleDateString("en-GB", Math.abs(ms - now) > YEAR_AFTER ? { ...parts, year: "numeric" } : parts);

/** A day as it is said, "26 March", with its year only when it is far off. */
export function dayOf(ms: number, now: number = Date.now()): string {
  return dateWords(ms, now, { day: "numeric", month: "long" });
}

/** "was @long.dinh until 26 March" for somebody you know who changed their name, or "". */
export function wasLine(p: Pick<Person, "was" | "was_until">, now: number = Date.now()): string {
  if (!p.was) return "";
  return `was @${p.was}${p.was_until ? ` until ${dayOf(p.was_until, now)}` : ""}`;
}

/** The warning on somebody who has the name a person you know had before, or "". */
export function usedBeforeLine(p: Pick<Person, "used_before" | "used_before_until">, now: number = Date.now()): string {
  if (!p.used_before) return "";
  const until = p.used_before_until ? `until ${dateWords(p.used_before_until, now, { month: "long" })}` : "before";
  return `${p.used_before} used this name ${until}. This is somebody else.`;
}
