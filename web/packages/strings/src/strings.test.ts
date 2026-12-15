import { describe, expect, it } from "vitest";
import { S } from "./index.ts";

type Tree = { [k: string]: string | ((...a: never[]) => string) | Tree };

function leaves(t: Tree, path = ""): [string, string][] {
  return Object.entries(t).flatMap(([k, v]) => {
    const p = path ? `${path}.${k}` : k;
    if (typeof v === "string") return [[p, v] as [string, string]];
    if (typeof v === "function") return [];
    return leaves(v, p);
  });
}

describe("strings", () => {
  it("are sentence case and never empty", () => {
    for (const [key, text] of leaves(S as unknown as Tree)) {
      expect(text.trim(), key).not.toBe("");
      expect(text[0], key).toBe(text[0]!.toUpperCase());
    }
  });

  it("fill in their parts", () => {
    expect(S.app.notFound("/x")).toBe("There's no page at /x.");
    expect(S.announce.count(0)).toBe("Nothing matches");
    expect(S.announce.count(1)).toBe("1 artifact");
    expect(S.announce.count(3)).toBe("3 artifacts");
  });
});
