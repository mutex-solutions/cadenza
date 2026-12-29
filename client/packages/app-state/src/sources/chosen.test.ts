import { describe, expect, it } from "vitest";
import { keepChosen, type Chosen } from "./chosen.ts";

const at = (...ids: string[]) => ids.map((id) => ({ id }));
const fresh: Chosen = { opening: "a", id: undefined, asks: false };

describe("what is chosen among places that come and go", () => {
  it("stays while it is there, whatever comes to the first place", () => {
    const was = keepChosen(fresh, at("home", "work"), "a", "home");
    expect(was).toEqual({ opening: "a", id: "home", asks: false });
    expect(keepChosen(was, at("new", "home"), "a", "new")).toBe(was);
  });

  it("is nothing once it is gone, also with one left and when it comes back", () => {
    const was: Chosen = { opening: "a", id: "work", asks: false };
    const gone = keepChosen(was, at("home"), "a", "home");
    expect(gone).toEqual({ opening: "a", id: "", asks: true });
    expect(keepChosen(gone, at("home", "work"), "a", "home")).toBe(gone);
    expect(keepChosen(gone, [], "a", undefined)).toBe(gone);
  });

  it("is the person's to make when there was something to choose, also with one left", () => {
    const asked = keepChosen(fresh, at("home", "work"), "a", undefined);
    expect(asked).toEqual({ opening: "a", id: "", asks: false });
    expect(keepChosen(asked, at("home"), "a", "home")).toEqual({ opening: "a", id: "", asks: true });
  });

  it("begins at the start once there is a place, and anew with each opening", () => {
    const empty = keepChosen(fresh, [], "a", undefined);
    expect(empty).toBe(fresh);
    expect(keepChosen(empty, at("home"), "a", "home").id).toBe("home");
    expect(keepChosen({ opening: "a", id: "", asks: true }, at("home"), "b", "home")).toEqual({ opening: "b", id: "home", asks: false });
  });
});
