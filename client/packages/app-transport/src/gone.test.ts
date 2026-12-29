import { describe, expect, it } from "vitest";
import { ApiError } from "./client.ts";
import { goneIsDone } from "./gone.ts";

describe("goneIsDone", () => {
  it("is done when the thing was removed now or before", async () => {
    await expect(goneIsDone(Promise.resolve({}))).resolves.toBeUndefined();
    await expect(goneIsDone(Promise.reject(new ApiError("not_found", "no device d1", 404)))).resolves.toBeUndefined();
  });
  it("passes on every other failure", async () => {
    const refused = new ApiError("forbidden", "only the owner", 403);
    await expect(goneIsDone(Promise.reject(refused))).rejects.toBe(refused);
    const outdated = new ApiError("server_outdated", "this server runs an older Cadenza", 404);
    await expect(goneIsDone(Promise.reject(outdated))).rejects.toBe(outdated);
    const offline = new TypeError("Failed to fetch");
    await expect(goneIsDone(Promise.reject(offline))).rejects.toBe(offline);
  });
});
