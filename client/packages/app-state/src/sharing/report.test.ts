import { describe, expect, it, vi } from "vitest";
import { ApiError, type Client } from "@cadenza/app-transport";
import { reasonProblem, reportCopy, versionIn } from "./report.ts";

const clientOf = (call: () => Promise<unknown>) => {
  const fn = vi.fn(call);
  return { client: { call: fn } as unknown as Client, fn };
};

describe("versionIn", () => {
  it("takes only a whole number that can be a version", () => {
    const of = (v: string) => versionIn(new URLSearchParams({ version: v }));
    expect(of("12")).toBe(12);
    for (const v of ["", "0", "-3", "1.5", "1e3", "abc", "99999999999"]) expect(of(v), v).toBeUndefined();
    expect(versionIn(new URLSearchParams())).toBeUndefined();
  });
});

describe("reasonProblem", () => {
  it("counts characters as the server does, without the spaces around them", () => {
    for (const letter of ["a", "ế", "𠀀"]) {
      expect(reasonProblem(`  ${letter.repeat(1000)}\n`), letter).toBe("");
      expect(reasonProblem(letter.repeat(1001)), letter).toContain("1,001 of 1,000");
    }
  });
});

describe("reportCopy", () => {
  it("sends the reason, and the version on screen when it is known", async () => {
    const { client, fn } = clientOf(() => Promise.resolve());
    await reportCopy(client, { id: "c1", version: 2 }, " rude ");
    expect(fn).toHaveBeenLastCalledWith("shared-report", { params: { id: "c1" }, body: { reason: "rude", version: 2 } });
    await reportCopy(client, { id: "c1" }, "");
    expect(fn).toHaveBeenLastCalledWith("shared-report", { params: { id: "c1" }, body: { reason: "" } });
  });

  it("says when the server is too old, and keeps every other error", async () => {
    const old = clientOf(() => Promise.reject(new ApiError("not_found", "no such API call: POST /api/v1/shared/c1/report", 404)));
    await expect(reportCopy(old.client, { id: "c1" }, "")).rejects.toThrow("Reporting requires a server update");
    const gone = new ApiError("not_found", "nothing shared with you has this id", 404);
    await expect(reportCopy(clientOf(() => Promise.reject(gone)).client, { id: "c1" }, "")).rejects.toBe(gone);
  });
});
