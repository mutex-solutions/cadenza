import { expect, test as base, type TogetherOptions } from "./fixtures.ts";
import { inTown, type Town } from "./town.ts";

/** Cases with several people: each has a server of its own that Long runs and Mai has an account on. */
export const test = base.extend<{ town: Town } & TogetherOptions>({
  town: async ({ database }, use, info) => {
    await inTown(database, use, async (log) => {
      if (info.status !== info.expectedStatus) await info.attach("server.log", { body: log });
    });
  },
});

export { expect };
