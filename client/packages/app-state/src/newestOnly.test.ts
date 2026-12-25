import { expect, it } from "vitest";
import { newestOnly } from "./newestOnly.ts";

it("only the last read of each list counts", () => {
  const ask = newestOnly();
  const first = ask("devices");
  const other = ask("machines");
  expect(first()).toBe(true);
  const second = ask("devices");
  expect([first(), second(), other()]).toEqual([false, true, true]);
});
