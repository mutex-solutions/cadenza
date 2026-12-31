import { it, expect } from "vitest";
import { mentionCases, severalLines } from "../test/mentions.ts";
import { mentionPeople, mentionPattern, mentionProse } from "./mentionPattern.ts";

it("lights only current people and distinguishes a waiting invitation from an owner", () => {
  const person = { id: "p1", handle: "mai", name: "Mai", server: "example.org" };
  const invited = { state: "invited", role: "view", person };
  const roster = mentionPeople(
    [
      invited,
      { ...invited, closed: true, person: { ...person, handle: "bao" } },
      { ...invited, state: "removed", person: { ...person, handle: "tam" } },
    ],
    { name: "Lan", handle: "lan" },
  );
  expect([...roster.keys()]).toEqual(["mai", "lan"]);
  expect(roster.get("mai")).toEqual(invited);
  expect(roster.get("lan")?.role).toBe("owner");
});
it("distinguishes bracketed or numeric-leading names from code and addresses", () => {
  const text = "(@mai), @7lan. abc@mai foo(@mai) @mai:host @media print @mai/abc @mai@host @mai…";
  expect([...text.matchAll(new RegExp(mentionPattern, "gu"))].map((m) => m[1])).toEqual(["mai", "7lan", "mai"]);
});

it("keeps prose offsets around code and reference links, including a later definition", () => {
  const text =
    "Chị [@mai] ơi.\n~~~js\n@bao\n```\n~~~\n\n    @anh\n\n[ask @lan][Doc] [@chi][] [@thu] `@minh` ask @hoa\n\n[doc]: /x\n[@chi]: /y\n[@thu]: /z";
  const prose = mentionProse(text);
  expect(prose.length).toBe(text.length);
  const names = [...prose.matchAll(new RegExp(mentionPattern, "gu"))].map((m) => m[1]).filter(Boolean);
  expect(names).toEqual(["mai", "hoa"]);
  expect(prose.indexOf("@hoa")).toBe(text.indexOf("@hoa"));
});

it.each(mentionCases)("keeps the server's names in raw reply prose for $why", ({ text, expected }) => {
  const matches = [...mentionProse(text).matchAll(new RegExp(mentionPattern, "gu"))];
  expect(matches.flatMap((m) => (m[1] ? [`@${m[1]}`] : []))).toEqual(expected);
});

const namesIn = (text: string) => {
  const prose = mentionProse(text);
  expect(prose.length).toBe(text.length);
  return [...prose.matchAll(new RegExp(mentionPattern, "gu"))].flatMap((m) => (m[1] ? [m[1]] : []));
};

// The rows shared with the server leave out names beside a backtick.
it.each([
  ["a|b|c\n-|-\n1 |x`@mail.de and @mai `", []],
  ["a|b|c\n-|-\n1 |x`@mail.de` and @mai `", ["mai"]],
  ["a|b\n-|-\n2|3\n1 |x`@mail.de` and @mai `", []],
  ["a\n2. [x]x`@mail.de and @mai `", []],
  ["- [foo @bao\n- x`@mail.de and @mai `", ["bao", "mai"]],
  ["- [x]x`@mail.de and @mai `", ["mai"]],
  ["- [x]x`@mail.de` and @mai `", []],
  ["[x]x`@mail.de and @mai `", []],
  ["[x]x`@mail.de` and @mai `", ["mai"]],
  ["a |x`@mail.de and @mai `", []],
  ["a |x`@mail.de` and @mai `", ["mai"]],
  ["[foo @bao x`@mail.de and @mai `", ["bao"]],
  ["[foo @bao x`@mail.de` and @mai `", ["bao", "mai"]],
  ["- first\n\n  [x]x`@mail.de and @mai `", []],
  ["- first\n\n  [x]x`@mail.de` and @mai `", ["mai"]],
  ["> 1. [X]x`@mail.de and @mai `", ["mai"]],
  ["> 1. [X]x`@mail.de` and @mai `", []],
  ["-\n  [ ]x`@mail.de and @mai `", ["mai"]],
  ["-\n  [ ]x`@mail.de` and @mai `", []],
  ["- [x]x`@mail.de` @mai `", []],
  ["- [x]@mai `note`", []],
  ["- [x]x`@mail.de @mai", ["mai"]],
  ["a|b\n-|-\n1 |x`@mail.de` and @mai `", []],
  ["x`@mail.de and @mai here `", ["mai"]],
  ["x`@mail.de` and @mai here `", []],
  ["éx`@mail.de` @mai `", ["mai"]],
  ["x`@mail.de-` @mai `", ["mai"]],
  ["x`@mail` @mai `", ["mai"]],
  ["a\tx`@mail.de` @mai `", ["mai"]],
  ["\\*x`@mail.de` @mai `", ["mai"]],
  ["\\\\*x`@mail.de` @mai `", []],
  ["[ x`@mail.de` @mai `", ["mai"]],
  ["www.`@mail.de and @mai `", ["mai"]],
  ["|x`@mail.de` @mai `", []],
])("reads a backtick in an email as the server does: %s", (text, names) => expect(namesIn(text)).toEqual(names));

// The rows shared with the server leave out names that stand in a text of several lines.
it.each([
  ["a bullet inside an empty bullet", "*\n  *\n    @mai", ["mai"]],
  ["a bullet too far in for its own words", "*\n   *\n    @mai", ["mai"]],
  ["a tab under a bullet after a table", "a|b\n-|-\n-\n\t@mai", ["mai"]],
  ["four spaces under a bullet after a table", "a|b\n-|-\n-\n    @mai", ["mai"]],
  ["code under a bullet after a table", "a|b\n-|-\n-\n      @mai", []],
  ["a table with a body before a bullet", "|a|b|\n|:-|-:|\nc|d\n-\n    @mai", ["mai"]],
  ["a heading ending in indented dashes", "a\n\t---\n-\n    @mai", []],
  ["a row after indented dashes before a bullet", "a\n\t---\nb\n-\n    @mai", ["mai"]],
  ["a heading before a table", "title\na|b\n-|-\n-\n    @mai", []],
  ["a heading with too many cells for a table", "a|b|c\n-|-\n-\n    @mai", []],
  ["three empty bullets", "-\n  -\n    -\n      @mai", ["mai"]],
  ["a number inside an empty number", "1.\n   1.\n      @mai", ["mai"]],
  ["another kind of list under an empty bullet", "*\n   +\n    @mai", []],
  ["a number under an empty bullet", "*\n  1.\n    @mai", []],
  ["a second paragraph of an item", "1. one\n\n    @mai\n\n- two\n\n\t@lan", ["mai", "lan"]],
  ["code in an item", "- one\n\n      @mai\n\n  @lan", ["lan"]],
  ["an item inside an item", "- one\n    - @mai\n\n      @lan\n\n          @thu", ["mai", "lan"]],
  ["a mark right before a Windows line end", "-\r\n===\n    @mai\n\n-\r\n\t@lan", ["lan"]],
  ["a mark behind a tab in a quote", "> \t*     @mai", ["mai"]],
  ["a tab behind the second bullet", "- -\t@mai\n- -\t  @lan", ["mai"]],
  ["a line that goes on with a paragraph", "one\n    @mai\n\n    @lan", ["mai"]],
  ["a paragraph after a list", "- one\n\n@mai\n\n    @lan", ["mai"]],
  ["a fence that ends with its item", "- ```\n  @mai\n\n@lan", ["lan"]],
  ["a fence inside an item", "- one\n  ```\n  @mai\n  ```\n  @lan", ["lan"]],
  ["a quote and code in it", "> one\n>     @mai\n>\n>     @lan\n>\n> @thu", ["mai", "thu"]],
  ["lines that end as on Windows", "- one\r\n\r\n    @mai\r\n\r\n1. two\r\n\r\n       @lan", ["mai"]],
])("finds the names in %s", (_, text, names) => expect(namesIn(text)).toEqual(names));

it.each(severalLines)("finds the server's names in several lines: $why", ({ text, names }) => expect(namesIn(text)).toEqual(names));

it("follows no more lists inside each other than the server", () => {
  expect(namesIn(`${"- ".repeat(100)}@mai`)).toEqual(["mai"]);
  expect(namesIn(`${"- ".repeat(101)}one\n\n@mai`)).toEqual([]);
});

it("keeps names beside marks and tags that end with the word", () => {
  const text = "**@mai**: hi **@lan**. a <b> @thu </b>\n<b>\n@hoa</b> @mai<br> and (**@lan**)";
  const names = [...mentionProse(text).matchAll(new RegExp(mentionPattern, "gu"))].map((m) => m[1]).filter(Boolean);
  expect(names).toEqual(["mai", "lan", "thu", "hoa", "mai", "lan"]);
});

it("reads a long text of marks and tags at once", () => {
  for (const part of [
    "@mai**",
    "@mai<",
    "@mai<b>",
    "<b>\n",
    "\n\n<b",
    "<meta\n",
    " @mai*~_.",
    "_a",
    "_a`",
    "(a`@b.c-",
    "\n- ",
    "\n> 1",
    "[a",
    " www.a",
    "\\",
  ]) {
    const text = part.repeat(60_000 / part.length);
    const start = performance.now();
    [...text.matchAll(new RegExp(mentionPattern, "gu"))].length.toFixed();
    expect(performance.now() - start, part).toBeLessThan(2_000);
  }
});

it("reads a long text of unfinished links without going to its end from each", () => {
  const text = `${"[x](".repeat(25_000)} @mai`;
  const start = performance.now();
  const names = [...mentionProse(text).matchAll(new RegExp(mentionPattern, "gu"))].map((m) => m[1]).filter(Boolean);
  expect(names).toEqual(["mai"]);
  expect(performance.now() - start).toBeLessThan(1200);
});
