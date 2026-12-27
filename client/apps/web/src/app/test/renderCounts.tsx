// Measure one interaction at a time, including updates from effects and calls through the real client.
import { act } from "@testing-library/react";
import { Profiler, type ReactNode } from "react";
import { renderWith, type makeServices } from "./helpers.tsx";

export function renderCounts(screen: ReactNode, { services, f }: ReturnType<typeof makeServices>) {
  let commits = 0;
  renderWith(
    <Profiler id="screen" onRender={() => commits++}>
      {screen}
    </Profiler>,
    services,
  );
  return async (interact: () => void | Promise<void>) => {
    const before = commits;
    const start = f.calls.length;
    await act(interact);
    return { commits: commits - before, calls: f.calls.slice(start).map((c) => `${c.method} ${c.url.split("?")[0]}`) };
  };
}
