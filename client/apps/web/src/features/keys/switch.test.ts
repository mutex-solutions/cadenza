import { expect, it, vi } from "vitest";
import { keyScreens } from "./switch.ts";

// The rest of the rule is tested where it stands, in app-state.
it("loads the web app's screens about keys only where the source offers them", async () => {
  const load = vi.fn(async () => ({}) as never);
  const keys = keyScreens(() => undefined, load);
  await keys.show(null);
  expect(load).toHaveBeenCalledTimes(0);
  await keys.show("https://cadenza.example.com");
  expect(load).toHaveBeenCalledTimes(1);
});
