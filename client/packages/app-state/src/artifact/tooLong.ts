import { ApiError } from "@cadenza/app-transport";

const WHAT: Record<string, string> = { title: "title", body: "note", "the text": "note" };

/**
 * What is too long in a text the server refused, and by how much; "" when it said no for another reason. Every server
 * says it in these words (library's checkText and kernel.CheckTitle), and sending the same text again can't help.
 */
export function tooLong(e: unknown): string {
  if (!(e instanceof ApiError)) return "";
  const m = /^(title|body|the text) is too long \((\d+) (characters|bytes); the limit is (\d+)\)$/.exec(e.message);
  if (!m) return "";
  const what = WHAT[m[1] ?? ""];
  const [has, limit] = [Number(m[2]), Number(m[4])];
  // Nobody can count bytes.
  if (m[3] === "bytes") return `The ${what} takes up too much space. Shorten it.`;
  const text = (n: number) => n.toLocaleString("en-US");
  return `The ${what} has ${text(has)} of ${text(limit)} characters. Shorten it by ${text(has - limit)}.`;
}
