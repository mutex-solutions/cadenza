import { expect, it } from "vitest";
import { problemsOf } from "./catalog.ts";
import { valuesFor } from "./fields.ts";

const GAP = " ".repeat(128 * 1024);

it("takes a numbered line of problems apart", () => {
  expect(problemsOf("2 things: (1) no name; (2) no title (fix: (1) add a name (2) add a title)")).toEqual([
    { what: "no name", fix: "add a name" },
    { what: "no title", fix: "add a title" },
  ]);
  expect(problemsOf("no name (fix: add one)")).toEqual([{ what: "no name", fix: "add one" }]);
  expect(problemsOf("(1) f(2) is wrong:  (2)  (3) stays")).toEqual([{ what: "f(2) is wrong" }, { what: "(3) stays" }]);
});

it("puts each list item on one line", () => {
  const said = valuesFor([{ name: "l", type: "lines" }], { l: ["a \n\n b  c", "\n d", "e"] });
  expect(said).toEqual({ l: "a b  c\n d\ne" });
});

// Work that grew with the square of the length took many seconds here.
it("reads a very long gap in no time", () => {
  expect(problemsOf(`name "${GAP}(x" is wrong`)).toHaveLength(1);
  expect(valuesFor([{ name: "l", type: "lines" }], { l: [`a${GAP}b`] })).toEqual({ l: `a${GAP}b` });
}, 2000);
