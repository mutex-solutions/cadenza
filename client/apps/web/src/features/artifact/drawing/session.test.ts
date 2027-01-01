import { expect, it, vi } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import { Session } from "./session.ts";

const inline = vi.hoisted(() => vi.fn(async () => ({ artifact_id: "t1", version: 2 })));
vi.mock("./inline.ts", () => ({ saveInline: inline }));

it("keeps the latest drawing through continuous edits", () => {
  vi.useFakeTimers();
  try {
    const s = new Session({} as never, { title: "", resolve: async () => "" }, () => {});
    for (let i = 1; i <= 20; i++) {
      s.change(s.draft.scene, `Drawing ${i}`);
      vi.advanceTimersByTime(100);
      if (i % 10 === 0) expect(s.store.read()?.title).toBe(`Drawing ${i}`);
    }
    s.stop();
  } finally {
    vi.useRealTimers();
  }
});

it("saves a drawing again by itself when the server asked to wait", async () => {
  vi.useFakeTimers();
  try {
    const s = new Session({} as never, { title: "", inline: "map.excalidraw", id: "t1", resolve: async () => "" }, () => {});
    inline.mockRejectedValueOnce(new ApiError("rate_limited", "too many attempts", 429, undefined, undefined, { retryAfter: 42 }));
    s.app.client = { baseUrl: "" } as never;
    s.app.library = { changed: () => {} } as never;
    s.change(s.draft.scene, "Map");
    expect(await s.save()).toBe(false);
    expect(s.error).not.toBe("");
    await vi.advanceTimersByTimeAsync(41_000);
    expect(inline).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(2_000);
    expect(inline).toHaveBeenCalledTimes(2);
    expect([s.dirty, s.error]).toEqual([false, ""]);
    s.stop();
  } finally {
    vi.useRealTimers();
  }
});

it("gives nothing up for another version when the note was closed to the person while it was looked for", async () => {
  const s = new Session({} as never, { title: "", id: "t1", resolve: async () => "" }, () => {});
  s.app.client = { call: async () => ({ posts: [1, 2, 3].map((seq) => ({ id: `p_${seq}`, seq })) }) } as never;
  s.conflict = { version: 3 };
  const use = s.mayUse();
  s.lost = true;
  expect(await use).toBe(false);
  s.lost = false;
  expect(await s.mayUse()).toBe(true);
  s.stop();
});
