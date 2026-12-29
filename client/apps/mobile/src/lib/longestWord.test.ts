import { expect, it } from "vitest";
import { longestWord } from "./longestWord";

it.each([
  ["", 1],
  ["Release notes", 7],
  ["Pre-authentication", 14],
  ["my_\u200blong_\u200bname", 5],
  ["my_long_name", 12],
  ["发布说明 v2", 2],
  ["릴리스 노트", 1],
  ["Größe ändern", 6],
  ["Quarterly\nreport", 9],
])("counts what a line can't end in: %j has %i letters", (title, letters) => {
  expect(longestWord(title)).toBe(letters);
});
