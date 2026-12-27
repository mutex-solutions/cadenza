import { describe, expect, it } from "vitest";
import {
  addressPlace,
  pageOfPart,
  pagesOf,
  parsePlace,
  placeFromQuery,
  placeOfSpot,
  placeSearch,
  placeTarget,
  postPages,
  queryWithPlace,
  sharedPagesLine,
} from "./pages.ts";

const view = {
  template: "@pages",
  slots: [{ name: "intro" }, { name: "steps" }, { name: "checks" }],
  pages: [
    { id: "start", title: "Review", slots: ["intro"] },
    { id: "plan", title: "Plan", group: "Details", slots: ["steps", "checks"] },
  ],
};

describe("pages", () => {
  it("reads the page map, and none from a view without one", () => {
    expect(pagesOf(view)).toEqual([
      { id: "start", title: "Review", parts: ["intro"] },
      { id: "plan", title: "Plan", group: "Details", parts: ["steps", "checks"] },
    ]);
    expect(pagesOf({ slots: [] })).toEqual([]);
    expect(pagesOf(undefined)).toEqual([]);
    expect(pagesOf({ pages: "x" })).toEqual([]);
  });
  it("drops a page whose id is not allowed or used before, and keeps the rest", () => {
    const pages = pagesOf({ pages: [{ id: "a", title: "A" }, { id: "Bad id" }, { id: "a", title: "Again" }, null, { id: "b" }] });
    expect(pages.map((p) => [p.id, p.title])).toEqual([
      ["a", "A"],
      ["b", "b"],
    ]);
  });
  it("finds the page a part is on", () => {
    const pages = pagesOf(view);
    expect(pageOfPart(pages, "checks")?.id).toBe("plan");
    expect(pageOfPart(pages, "nope")).toBeUndefined();
    expect(pageOfPart(pages, undefined)).toBeUndefined();
  });
  it("reads a link's target and refuses anything else", () => {
    expect(parsePlace("#plan")).toEqual({ page: "plan" });
    expect(parsePlace("plan/checks")).toEqual({ page: "plan", part: "checks" });
    for (const bad of ["", "#", "#Plan", "#plan/", "#plan/a/b", "#plan/Bad", "#../x", "https://x.test/#plan", null])
      expect(parsePlace(bad), String(bad)).toBeUndefined();
    expect(placeTarget({ page: "plan", part: "checks" })).toBe("plan/checks");
    expect(placeTarget({ page: "plan" })).toBe("plan");
  });
  it("reads a place from an address and writes it back, keeping the rest", () => {
    expect(placeFromQuery("?post=p_1&page=plan&part=checks")).toEqual({ page: "plan", part: "checks" });
    expect(placeFromQuery("?page=plan&part=Bad")).toEqual({ page: "plan" });
    expect(placeFromQuery("?post=p_1")).toBeUndefined();
    expect(placeFromQuery("?page=%2e%2e")).toBeUndefined();
    expect(queryWithPlace("?post=p_1&page=old&part=x", { page: "plan" })).toBe("?post=p_1&page=plan");
    expect(queryWithPlace("?page=old", undefined)).toBe("");
    expect(queryWithPlace("", { page: "plan", part: "checks" })).toBe("?page=plan&part=checks");
  });
  it("reads the version and place an artifact's address names, and leaves out what isn't allowed", () => {
    const named = { post: "p_1", place: { page: "plan", part: "checks" } };
    expect(addressPlace("?do=share&post=p_1&page=plan&part=checks")).toEqual(named);
    expect(placeSearch(named)).toBe("?post=p_1&page=plan&part=checks");
    expect(addressPlace("?post=no%20id&page=NO")).toEqual({});
    expect(placeSearch({})).toBe("");
  });

  it("finds the page and part a pin is at", () => {
    const post = { attachments: [{ index: 1, data: view }] };
    expect(placeOfSpot({ attachment: 1, block: "checks" }, post)).toEqual({ page: "plan", part: "checks" });
    expect(placeOfSpot({ attachment: 1 }, post)).toBeUndefined();
    expect(placeOfSpot({ attachment: 0, block: "checks" }, post)).toBeUndefined();
  });

  it("says that sharing shares every page, only for a paged version", () => {
    const post = {
      attachments: [
        { index: 0, file: { sha256: "a", size: 1, type: "x", name: "f" } },
        { index: 1, data: view },
      ],
    };
    expect(postPages(post).length).toBe(2);
    expect(sharedPagesLine(post)).toBe("All 2 pages are shared, including collapsed parts.");
    expect(sharedPagesLine({ attachments: [{ index: 0, data: { slots: [] } }] })).toBe("");
    expect(sharedPagesLine(undefined)).toBe("");
  });
});
