import { expect, it } from "vitest";
import { fill, partsOf } from "./sketch.ts";

it("draws nothing for a place or a part named constructor that was given no value", () => {
  const html = "<p>{{constructor}}</p>{{#constructor}}<i>{{name}}</i>{{/constructor}}{{^constructor}}none{{/constructor}}";
  expect(fill(html, {})).toBe("<p></p>none");
  expect(fill(html, { constructor: "Ana" })).toBe("<p>Ana</p>");
  expect(fill(html, { constructor: [{ name: "Bao" }] })).toBe("<p></p><i>Bao</i>");
  const slots = [
    { name: "constructor", type: "list", block: "list" },
    { name: "summary", type: "text", block: "text" },
  ];
  expect(partsOf({ slots, example: { summary: "Done" } })).toEqual([{ block: "text", label: "", value: "Done" }]);
  expect(partsOf({ slots, example: { constructor: ["a"], summary: "Done" } })).toHaveLength(2);
});
