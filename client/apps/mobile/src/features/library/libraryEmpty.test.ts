import { describe, expect, it } from "vitest";
import { EMPTY_FILTER, type SourceLibrary } from "@cadenza/app-state";
import { emptyMessage } from "./libraryEmpty";

const names = { source: (id: string) => id, machine: (_s: string, m: string) => m };
const lib = (over: Partial<SourceLibrary> = {}): SourceLibrary => ({
  source: { id: "home", name: "Home", host: "home.lan", mode: "Local" },
  signedIn: true,
  reachable: true,
  items: [],
  machines: [],
  ...over,
});

describe("emptyMessage", () => {
  it("says only that the source can't be reached when it is offline (never 'nothing here' too)", () => {
    const m = emptyMessage([lib({ reachable: false })], EMPTY_FILTER, names);
    expect(m).toMatchObject({ title: "Can't reach Home.", tone: "offline" });
    expect(m.title + (m.body ?? "")).not.toMatch(/Nothing/);
  });
  it("names no single source when several are offline", () => {
    expect(emptyMessage([lib({ reachable: false }), lib({ reachable: false })], EMPTY_FILTER, names).title).toBe(
      "Can't reach your sources.",
    );
  });
  it("is the mock's empty library otherwise", () => {
    expect(emptyMessage([lib()], EMPTY_FILTER, names)).toEqual({
      title: "Nothing here yet.",
      body: "Agents add artifacts with cadenza post.",
    });
  });
  it("says what the search missed", () => {
    expect(emptyMessage([lib()], { ...EMPTY_FILTER, q: "checkout" }, names).title).toBe("Nothing matches “checkout”.");
  });
  it("says what the filter left out", () => {
    expect(emptyMessage([lib()], { ...EMPTY_FILTER, star: true }, names).title).toMatch(/^Nothing starred/);
  });
});
