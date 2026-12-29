import { expect, it } from "vitest";
import { asLines, complete, dataFor, fitting, shownWhileTyping, valuesFor, wrong, type Field } from "./fields.ts";

it.each(["list", "record", "text", "lines", "json", "table"])("takes a %s named constructor for empty until it is filled in", (type) => {
  const inside: Field[] = [{ name: "constructor", type: "text", core: true }];
  const f: Field = { name: "constructor", type, fields: type === "list" || type === "record" ? inside : undefined };
  expect(complete([f], {})).toBe(true);
  expect(complete([{ ...f, required: true }], {})).toBe(false);
  expect(wrong(f, {})).toBe(false);
  for (const of of [dataFor, valuesFor, fitting, shownWhileTyping]) expect(Object.keys(of([f], {}))).toEqual([]);
  expect(asLines([f], {})).toBe("");
});

it("reads and gives back what was filled in under that name", () => {
  const fields: Field[] = [{ name: "constructor", type: "list", fields: [{ name: "constructor", type: "text" }] }];
  const data = { constructor: [{ constructor: "Mai" }] };
  expect(dataFor(fields, valuesFor(fields, data))).toEqual(data);
});
