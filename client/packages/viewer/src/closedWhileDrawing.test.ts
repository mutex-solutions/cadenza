// A post can close while its chart or diagram is still loading or drawing: nothing of it stays behind.
import { afterEach, expect, it, vi } from "vitest";
import { renderPost, setLazyLoaders } from "./core.ts";
import { slotAttachment } from "./test/fixtures.ts";
import { flush, installIO, options } from "./test/setup.ts";

const blocks = [
  ["chart", { mark: "bar" }],
  ["diagram", { mermaid: "graph TD; A-->B" }],
] as const;

afterEach(() => vi.restoreAllMocks());

it.each(blocks)("a %s drawn after its post closed does not watch the page's look", async (block, value) => {
  installIO();
  const watch = vi.spyOn(MutationObserver.prototype, "observe");
  const unwatch = vi.spyOn(MutationObserver.prototype, "disconnect");
  let finish!: () => void;
  const draw = vi.fn(() => new Promise<void>((resolve) => (finish = resolve)));
  setLazyLoaders({ chart: async () => ({ renderChart: draw }), diagram: async () => ({ renderDiagram: draw }) });
  const box = document.createElement("div");
  document.body.append(box);
  // Closed after the drawing: the page was watched, and is let go.
  const first = renderPost(box, [slotAttachment(block, value)], options({ followsLook: true }));
  await flush();
  finish();
  await flush();
  expect(watch).toHaveBeenCalledTimes(1);
  first.destroy();
  expect(unwatch).toHaveBeenCalledTimes(1);
  // Closed while drawing.
  const second = renderPost(box, [slotAttachment(block, value)], options({ followsLook: true }));
  await flush();
  expect(draw).toHaveBeenCalledTimes(2);
  second.destroy();
  finish();
  await flush();
  expect(watch).toHaveBeenCalledTimes(1);
  box.remove();
});

it.each(blocks)("a %s whose code arrives after its post closed is not drawn", async (block, value) => {
  installIO();
  const draw = vi.fn(async () => undefined);
  let arrive!: () => void;
  const code = new Promise<void>((resolve) => (arrive = resolve)).then(() => ({ renderChart: draw, renderDiagram: draw }));
  setLazyLoaders({ chart: () => code, diagram: () => code });
  const post = renderPost(document.createElement("div"), [slotAttachment(block, value)], options({ followsLook: true }));
  await flush();
  post.destroy();
  arrive();
  await flush();
  expect(draw).not.toHaveBeenCalled();
});
