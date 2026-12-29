import { expect, it } from "vitest";
import { savedRows } from "./savedRows.ts";
import { EMPTY_FILTER } from "./sourceFilter.ts";
import { EMPTY_VIEW } from "./view.ts";

it("rows of a source that is away say when it last answered, and nothing when that isn't known", () => {
  const rows = { view: EMPTY_VIEW, machines: [] };
  const shown = (lastOk?: number) => savedRows({ ...rows, ...(lastOk && { lastOk }) }, EMPTY_FILTER, { query: "", plain: true, now: 9 });
  expect(shown(5).lastOk).toBe(5);
  expect(shown()).not.toHaveProperty("lastOk");
});
