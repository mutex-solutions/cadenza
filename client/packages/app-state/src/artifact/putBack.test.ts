import { describe, expect, it, vi } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import type { ThreadView } from "@cadenza/app-transport/api";
import { olderVersion, putBackWords, putVersionBack } from "./putBack.ts";

const post = (seq: number, template?: string) => ({
  id: `p${seq}`,
  seq,
  title: "Plan",
  attachments: template ? [{ index: 0, template }] : [],
});
const view = (posts: object[], status = "active") => ({ thread: { id: "t1", status }, posts }) as unknown as ThreadView;

describe("olderVersion", () => {
  // The question is number 2 on the server and has no number in the list.
  const posts = [post(1), post(2, "decision"), post(3), post(4), post(5, "decision")];

  it("numbers versions as the list does, and names the newest post the person can see", () => {
    expect(olderVersion(view(posts), "p3")).toEqual({ artifactId: "t1", n: 2, next: 4, seq: 3, base: 5 });
  });

  it("is nothing for the latest version, a question, an archived artifact or one that is gone", () => {
    expect(olderVersion(view(posts), "p4")).toBeUndefined();
    expect(olderVersion(view(posts), "p2")).toBeUndefined();
    expect(olderVersion(view(posts, "archived"), "p1")).toBeUndefined();
    expect(olderVersion(view(posts), "p9")).toBeUndefined();
  });
});

describe("putVersionBack", () => {
  const v = { artifactId: "t1", n: 2, next: 4, seq: 3, base: 5 };
  const refusing = (e: unknown) => ({ call: vi.fn(async () => Promise.reject(e)) }) as never;

  it("names the version and the newest one seen", async () => {
    const call = vi.fn(async () => ({ artifact_id: "t1", post_id: "p6", version: 6 }));
    expect((await putVersionBack({ call } as never, v)).post_id).toBe("p6");
    expect(call).toHaveBeenCalledWith("artifact-put-back", { params: { id: "t1" }, body: { version: 3, base_version: 5 } });
    expect(putBackWords.done(v)).toBe("Version 2 is back as version 4");
  });

  it("says in plain words when something newer is there, and passes other errors on", async () => {
    const newer = Object.assign(new ApiError("conflict", "a newer version was added", 409), { artifactId: "t1" });
    await expect(putVersionBack(refusing(newer), v)).rejects.toThrow(putBackWords.newer);
    const writing = new ApiError("conflict", "Long is writing in this canvas now", 409, undefined, "t1", { reason: "writing" });
    await expect(putVersionBack(refusing(writing), v)).rejects.toThrow("Long is writing in this canvas now");
    const other = new ApiError("conflict", "artifact t1 is archived", 409);
    await expect(putVersionBack(refusing(other), v)).rejects.toBe(other);
  });
});
