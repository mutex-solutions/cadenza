import { describe, expect, it } from "vitest";
import { nameVersion, placeQuery, postInAddress } from "./pagesHost.ts";

const here = () => location.pathname + location.search;

describe("the address of a version with pages", () => {
  it("gives Copy link the version and page, and names the version that comes on screen", () => {
    history.replaceState({ depth: 2 }, "", "/a/t_1?do=share&post=p_2&page=plan&part=checks");
    expect(postInAddress(location.search)).toBe("p_2");
    expect(placeQuery()).toBe("?post=p_2&page=plan&part=checks");
    nameVersion({ id: "p_2", paged: true }, "p_3");
    expect(placeQuery()).toBe("?post=p_2&page=plan&part=checks");
    nameVersion({ id: "p_1", paged: true }, "p_3");
    expect(here()).toBe("/a/t_1?do=share&post=p_1");
    nameVersion({ id: "p_3", paged: true }, "p_3");
    expect(here()).toBe("/a/t_1?do=share");
    expect(history.state).toEqual({ depth: 2 });
    nameVersion({ id: "p_1", paged: false }, "p_3");
    expect(here()).toBe("/a/t_1?do=share");
    expect(placeQuery()).toBe("");
    history.replaceState(null, "", "/");
  });
});
