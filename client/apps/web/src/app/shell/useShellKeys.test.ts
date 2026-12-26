import { describe, expect, it } from "vitest";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { stepRow } from "./shellKeys.ts";

const row = (id: string, author = "agent") => ({ id, author }) as LibraryItem;
const rows = [row("t_1"), row("c_1", "shared"), row("c_2", "shared"), row("t_2"), row("c_3", "shared")];

describe("stepRow", () => {
  it("moves to the next and previous artifact", () => {
    const plain = [row("t_1"), row("t_2"), row("t_3")];
    expect(stepRow(plain, "t_2", 1)?.id).toBe("t_3");
    expect(stepRow(plain, "t_2", -1)?.id).toBe("t_1");
  });

  it("passes over rows shared with you, which open at their own source", () => {
    expect(stepRow(rows, "t_1", 1)?.id).toBe("t_2");
    expect(stepRow(rows, "t_2", -1)?.id).toBe("t_1");
  });

  it("stops at somebody else's artifact itself, which opens here", () => {
    const theirs = { ...row("t_5", "shared"), role: "view", from: { id: "o", handle: "mai", name: "Mai", server: "" } } as LibraryItem;
    expect(stepRow([row("t_1"), row("c_1", "shared"), theirs], "t_1", 1)?.id).toBe("t_5");
  });

  it("stays put at either end, and when the open artifact is not in the list", () => {
    expect(stepRow(rows, "t_2", 1)).toBeUndefined();
    expect(stepRow(rows, "t_1", -1)).toBeUndefined();
    expect(stepRow(rows, "t_9", 1)).toBeUndefined();
    expect(stepRow(rows, undefined, 1)).toBeUndefined();
  });
});
