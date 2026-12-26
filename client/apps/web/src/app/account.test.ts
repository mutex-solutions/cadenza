import { afterEach, expect, it, vi } from "vitest";
import { enterAccount } from "./account.ts";
import { forgetAccount } from "./forgetAccount.ts";
import { makeServices } from "./test/helpers.tsx";

/** What happens while forgetAccount.ts loads. */
let meanwhile = () => {};
vi.mock("./forgetAccount.ts", () => {
  const forget = vi.fn(async () => undefined);
  return {
    get forgetAccount() {
      meanwhile();
      return forget;
    },
  };
});
afterEach(() => {
  meanwhile = () => {};
  vi.mocked(forgetAccount).mockClear();
});

it("forgets the last person, but not who came in through another tab while that loaded", async () => {
  const { services } = makeServices({});
  localStorage.setItem("cadenza.account", "ana");
  await enterAccount(services, "ben");
  expect(forgetAccount).toHaveBeenCalledTimes(1);

  vi.mocked(forgetAccount).mockClear();
  localStorage.setItem("cadenza.account", "ana");
  meanwhile = () => localStorage.setItem("cadenza.account", "ben");
  await enterAccount(services, "ben");
  meanwhile = () => {};
  expect(forgetAccount).not.toHaveBeenCalled();
});
