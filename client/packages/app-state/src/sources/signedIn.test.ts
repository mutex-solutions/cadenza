import { expect, it } from "vitest";
import { ofSignedIn } from "./signedIn.ts";

it("drops what is held for a source that is signed out or gone, and is the same object when nothing goes", () => {
  const held = { work: [1], club: [2], old: [3] };
  const [on, off] = [{ signedIn: true }, { signedIn: false }];
  expect(ofSignedIn(held, { work: on, club: off })).toEqual({ work: [1] });
  expect(ofSignedIn(held, { work: on, club: on, old: on })).toBe(held);
});
