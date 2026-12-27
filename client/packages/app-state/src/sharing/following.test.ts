import { expect, it } from "vitest";
import { followingLines } from "./following.ts";

const copy = (audience: string, sync = "auto", state = "public") => ({ audience, sync, state });

it("names the copies that show an agent's version without you", () => {
  expect(followingLines([copy("public")])).toEqual(["This has a public page that updates automatically."]);
  expect(followingLines([copy("person")])).toEqual(["A copy you sent updates automatically."]);
  expect(followingLines([copy("person"), copy("public"), copy("person"), copy("public")])).toEqual([
    "This has 2 public pages that update automatically.",
    "2 copies you sent update automatically.",
  ]);
});

it("leaves out copies you update yourself, and those nobody can open", () => {
  expect(followingLines([copy("public", "manual"), copy("person", "auto", "removed"), copy("public", "auto", "taken_down")])).toEqual([]);
});
