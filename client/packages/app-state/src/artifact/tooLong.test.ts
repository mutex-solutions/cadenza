import { ApiError } from "@cadenza/app-transport";
import { expect, it } from "vitest";
import { unsavedWords } from "./saveUnsaved.ts";
import { tooLong } from "./tooLong.ts";

const said = (message: string) => new ApiError("invalid", message, 400);

it("says what is too long and by how much", () => {
  const body = said("body is too long (101158 characters; the limit is 100000)");
  expect(tooLong(body)).toBe("The note has 101,158 of 100,000 characters. Shorten it by 1,158.");
  expect(tooLong(said("the text is too long (100001 characters; the limit is 100000)"))).toBe(
    "The note has 100,001 of 100,000 characters. Shorten it by 1.",
  );
  expect(tooLong(said("title is too long (203 characters; the limit is 200)"))).toBe(
    "The title has 203 of 200 characters. Shorten it by 3.",
  );
  expect(tooLong(said("title is too long (4132 bytes; the limit is 3200)"))).toBe("The title takes up too much space. Shorten it.");
  expect(unsavedWords.refused("Plan", false, body)).toBe(
    "“Plan” is not saved. The note has 101,158 of 100,000 characters. Shorten it by 1,158. Open it to change it.",
  );
});

it("leaves every other refusal to its own words", () => {
  for (const e of [said("file is too long"), new Error("body is too long (2 characters; the limit is 1)"), undefined])
    expect(tooLong(e)).toBe("");
});
