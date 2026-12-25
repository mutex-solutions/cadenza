import { expect, it } from "vitest";
import { navReducer, type Screen } from "./nav";
import { placeOn } from "./readingPlace";

it("is there again after Back, and not when the artifact is opened anew", () => {
  const library: Screen[] = [{ name: "library" }];
  const open = navReducer(library, { type: "open", source: "s", id: "t1" });
  placeOn(open.at(-1)!).question = "q3";
  const settings = navReducer(open, { type: "push", screen: { name: "settings" } });
  const back = navReducer(settings, { type: "pop" });
  expect(placeOn(back.at(-1)!).question).toBe("q3");
  const again = navReducer(navReducer(back, { type: "pop" }), { type: "open", source: "s", id: "t1" });
  expect(placeOn(again.at(-1)!)).toEqual({});
});
