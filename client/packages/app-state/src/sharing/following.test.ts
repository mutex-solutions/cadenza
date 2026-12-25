import { expect, it } from "vitest";
import { followingLines } from "./following.ts";

const copy = (audience: string, sync = "auto", state = "public") => ({ audience, sync, state });

it("names the copies that show an agent's version without you", () => {
  expect(followingLines([copy("public")])).toEqual(["This has a public link that updates by itself."]);
  expect(followingLines([copy("person")])).toEqual(["A copy you sent updates by itself."]);
  expect(followingLines([copy("person"), copy("public"), copy("person"), copy("public")])).toEqual([
    "This has 2 public links that update by themselves.",
    "2 copies you sent update by themselves.",
  ]);
});

it("leaves out copies you update yourself, and those nobody can open", () => {
  expect(followingLines([copy("public", "manual"), copy("person", "auto", "removed"), copy("public", "auto", "taken_down")])).toEqual([]);
});
