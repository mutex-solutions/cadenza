// A chart listens outside its post until Vega's view is finalized.
import { expect, it, vi } from "vitest";
import { renderPost, setLazyLoaders } from "./core.ts";
import { slotAttachment } from "./test/fixtures.ts";
import { flush, installIO, options } from "./test/setup.ts";

const embed = vi.fn();
vi.mock("vega-embed", () => ({ default: embed }));
vi.mock("vega", () => ({ loader: () => ({}), formats: vi.fn() }));
vi.mock("./lazy/chart-rows.ts", () => ({ madeTooMany: () => false }));

it.each([false, true])("releases each chart when the post closes (still drawing: %s)", async (pending) => {
  embed.mockClear();
  installIO();
  const chart = await import("./lazy/chart.ts");
  setLazyLoaders({ chart: async () => chart, diagram: vi.fn() });
  const finalize = vi.fn();
  for (let i = 1; i <= 3; i++) {
    let finish!: () => void;
    embed.mockReturnValueOnce(new Promise<void>((resolve) => (finish = resolve)).then(() => ({ finalize })));
    const box = document.createElement("div");
    const post = renderPost(box, [slotAttachment("chart", { mark: "bar" })], options({ followsLook: true }));
    await flush();
    expect(embed).toHaveBeenCalledTimes(i);
    if (pending) post.destroy();
    finish();
    await flush();
    if (!pending) post.destroy();
    expect(finalize).toHaveBeenCalledTimes(i);
  }
});
