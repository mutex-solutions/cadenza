// Count commits in a real component subtree and calls at its boundary, one interaction at a time.
import { expect } from "@jest/globals";
import { Profiler, type ReactElement } from "react";

export function renderTrace(id: string, calls: () => string[]) {
  let commits = 0;
  let ms = 0;
  let start = calls().length;
  return {
    wrap: (child: ReactElement) => (
      <Profiler
        id={id}
        onRender={(_, _phase, duration) => {
          commits++;
          ms += duration;
        }}
      >
        {child}
      </Profiler>
    ),
    step(action: string, expected: number, sent: string[] = []) {
      const all = calls();
      const got = { action, commits, calls: all.slice(start) };
      if (process.env.RENDER_TRACE) console.info("RENDER", JSON.stringify({ id, ...got, ms }));
      start = all.length;
      commits = ms = 0;
      expect(got).toEqual({ action, commits: expected, calls: sent });
    },
  };
}
