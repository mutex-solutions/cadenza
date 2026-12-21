import { describe, expect, it, vi } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import { needsFreshSignIn, signInAgain } from "./freshSignIn.ts";

describe("fresh sign-in", () => {
  it("spots the server asking for a recent sign-in, and nothing else", () => {
    const err = (status: number, message: string) => new ApiError("forbidden", message, status);
    expect(needsFreshSignIn(err(403, "this needs a sign-in from the last 10 minutes"))).toBe(true);
    expect(needsFreshSignIn(err(403, "only the owner can do that"))).toBe(false);
    expect(needsFreshSignIn(new Error("sign-in from the last"))).toBe(false);
  });
  it("signs out, then sends the person to sign in and come back", async () => {
    const call = vi.fn(async () => {
      throw new Error("offline");
    });
    const go = vi.fn();
    await signInAgain({ call }, go, "/settings/account");
    expect(call).toHaveBeenCalledWith("logout");
    expect(go).toHaveBeenCalledWith("/signin?return=%2Fsettings%2Faccount");
  });
});
