import { describe, expect, it } from "vitest";
import { shortPath } from "../pages/Machines.tsx";

describe("shortPath", () => {
  it("keeps short paths and repo names as they are", () => {
    expect(shortPath("/srv/api")).toBe("/srv/api");
    expect(shortPath("github.com/acme/shop")).toBe("github.com/acme/shop");
  });

  it("cuts a long path to its last two folders", () => {
    expect(shortPath("/tmp/claude-1000/-home-user-main-coding/9527274b/scratchpad/demo/run/files")).toBe("…/run/files");
    expect(shortPath("/home/someone/projects/cadenza/web/", 20)).toBe("…/cadenza/web");
  });

  it("keeps a long path that has only one or two parts", () => {
    const long = "/a-very-long-folder-name-that-goes-on-and-on/and-on";
    expect(shortPath(long)).toBe(long);
  });
});
