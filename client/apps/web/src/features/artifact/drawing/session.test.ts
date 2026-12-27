import { expect, it, vi } from "vitest";
import { Session } from "./session.ts";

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
