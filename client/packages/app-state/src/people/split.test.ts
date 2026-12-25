import { expect, it } from "vitest";
import { endOfPeople, isPeople, splitPeople } from "./split.ts";

it.each([
  ["a@example.com, b@example.com;c@example.com", ["a@example.com", "b@example.com", "c@example.com"]],
  ["a@example.com\nb@example.com\r\n\r\n@bao\n", ["a@example.com", "b@example.com", "@bao"]],
  ["a@example.com @bao\tb@example.com", ["a@example.com", "@bao", "b@example.com"]],
  ["mailto:a@example.com, , ;", ["a@example.com"]],
  ["bao, chi", ["bao", "chi"]],
  ["", []],
  ["  ", []],
])("finds the people in %j", (text, people) => {
  expect(splitPeople(text)).toEqual(people);
});

it("keeps a name with a space as one entry, so nobody called @mai or @tran gets it", () => {
  expect(splitPeople("Mai Tran")).toEqual(["Mai Tran"]);
  expect(splitPeople("Mai mai@example.com, @bao")).toEqual(["Mai mai@example.com", "@bao"]);
});

it("takes the addresses out of a list copied from a mail, never the names", () => {
  expect(splitPeople("Mai Tran <mai@example.com>, Bao <bao@example.com>")).toEqual(["mai@example.com", "bao@example.com"]);
  expect(splitPeople('"Tran, Mai" <mai@example.com>; Le, Bao <bao@example.com>; chi@example.com')).toEqual([
    "mai@example.com",
    "bao@example.com",
    "chi@example.com",
  ]);
});

it("tells a list, or one person as mail programs copy it, from an address", () => {
  expect(["a@example.com, b@example.com", "Mai <mai@example.com>"].map(isPeople)).toEqual([true, true]);
  expect(["a@example.com", "a@example.com, ", "Mai Tran", ""].map(isPeople)).toEqual([false, false, false, false]);
});

it("knows where the last ended entry ends", () => {
  expect(["bao", "bao,", "bao, chi", "a;b\nc"].map(endOfPeople)).toEqual([0, 4, 4, 4]);
});
