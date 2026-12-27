import { describe, expect, it } from "vitest";
import type { Admin } from "@cadenza/app-transport/keysApi";
import { strongest } from "./strongest.ts";

// The same cases as TestStrongest of internal/pkg/keywire: the CLI and the card must not warn differently.
describe("the strongest warning, as the CLI and the server know it", () => {
  it.each<[string[], Admin]>([
    [[], "no"],
    [["no", "no"], "no"],
    [["no", "unknown"], "unknown"],
    [["unknown", "yes", "no"], "yes"],
    [[""], "unknown"],
    [["YES", "no"], "unknown"],
  ])("of %j is %s", (warnings, want) => {
    expect(strongest(...(warnings as Admin[]))).toBe(want);
  });
});
