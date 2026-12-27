import { ApiError, type Client } from "@cadenza/app-transport";
import type { PostView } from "@cadenza/app-transport/api";
import { describe, expect, it } from "vitest";
import { checkOriginal, copyLine, haveLine, isSavedCopy, watchOriginal, type Original } from "./origin.ts";

const post = (seq: number, extra: Partial<PostView> = {}): PostView => ({
  id: `p${seq}`,
  seq,
  title: "",
  attachments: [],
  created_at: 0,
  ...extra,
});
const answering = (f: () => unknown) => ({ call: async () => f() }) as unknown as Client;
const failing = (e: Error) =>
  answering(() => {
    throw e;
  });

describe("checkOriginal", () => {
  const original = (posts: PostView[], copied: number) =>
    checkOriginal(
      answering(() => ({ posts })),
      "t1",
      copied,
    );
  const question = (seq: number) => post(seq, { question_only: true });

  it("finds a newer version, and not a question asked after the version copied", async () => {
    expect(await original([post(1), post(2)], 1)).toEqual({ is: "newer", copied: 1, version: 2 });
    expect(await original([post(1)], 1)).toEqual({ is: "same", copied: 1 });
    expect(await original([post(1), question(2)], 1)).toEqual({ is: "same", copied: 1 });
  });

  it("numbers versions like the original's own page, which skips the questions between", async () => {
    const posts = [post(1), question(2), post(3), question(4), post(5)];
    expect(await original(posts, 1)).toEqual({ is: "newer", copied: 1, version: 3 });
    expect(await original(posts, 3)).toEqual({ is: "newer", copied: 2, version: 3 });
    expect(await original(posts, 5)).toEqual({ is: "same", copied: 3 });
    expect(await original(posts, 4)).toEqual({ is: "newer", copied: undefined, version: 3 });
  });

  it("says gone only when the source says so", async () => {
    expect(await checkOriginal(failing(new ApiError("not_found", "no", 404)), "t1", 3)).toEqual({ is: "gone" });
    for (const e of [new ApiError("offline", "x", 0), new ApiError("server_outdated", "x", 404), new ApiError("unauthorized", "x", 401)])
      expect(await checkOriginal(failing(e), "t1", 3)).toEqual({ is: "unknown" });
  });
});

describe("watchOriginal", () => {
  it("asks nobody without a client, and tells nothing after it is stopped", async () => {
    const told: Original[] = [];
    watchOriginal(undefined, "t1", 3, (o) => told.push(o));
    const stop = watchOriginal(
      answering(() => ({ posts: [post(5)] })),
      "t1",
      3,
      (o) => told.push(o),
    );
    stop();
    await Promise.resolve().then(() => new Promise((done) => setTimeout(done, 0)));
    expect(told).toEqual([{ is: "unknown" }, { is: "unknown" }]);
  });
});

describe("the lines", () => {
  const o = { sender: "Me", fingerprint: "f", title: "Plan", version: 3, opened_at: 1 };

  it("say what became of the original", () => {
    expect(copyLine(o, "Mutex", { is: "unknown" })).toBe("Copy from Mutex · v3");
    expect(copyLine(o, "Mutex", { is: "same", copied: 2 })).toBe("Copy from Mutex · v2");
    expect(copyLine(o, "Mutex", { is: "newer", copied: 2, version: 4 })).toBe("Copy from Mutex · v2, original now v4");
    expect(copyLine(o, "Mutex", { is: "newer", version: 4 })).toBe("Copy from Mutex, original now v4");
    expect(copyLine(o, "Mutex", { is: "gone" })).toBe("Copy from Mutex · v3 · original no longer available");
  });

  it("know a saved copy from a file opened by hand", () => {
    expect(isSavedCopy(o)).toBe(false);
    expect(isSavedCopy({ ...o, source: "https://a.example", artifact_id: "t1" })).toBe(true);
  });

  it("name what you have, and the file's version only when it is another", () => {
    const have = { artifact_id: "t1", title: "Plan", version: 3 };
    expect(haveLine(have, 3)).toBe("You already have this: Plan (v3).");
    expect(haveLine(have, 5)).toBe("You already have this: Plan (v3). This file contains v5.");
  });
});
