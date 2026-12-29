import { it, expect } from "vitest";
import { mentionCases } from "../test/mentions.ts";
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

it("keeps names beside marks and tags that end with the word", () => {
  const text = "**@mai**: hi **@lan**. a <b> @thu </b>\n<b>\n@hoa</b> @mai<br> and (**@lan**)";
  const names = [...mentionProse(text).matchAll(new RegExp(mentionPattern, "gu"))].map((m) => m[1]).filter(Boolean);
  expect(names).toEqual(["mai", "lan", "thu", "hoa", "mai", "lan"]);
});

it("reads a long text of marks and tags at once", () => {
  for (const part of ["@mai**", "@mai<", "@mai<b>", "<b>\n", "\n\n<b", "<meta\n", " @mai*~_."]) {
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
