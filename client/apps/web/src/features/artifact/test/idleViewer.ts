/** Stands in for the viewer in tests that don't look at what it draws: `vi.mock("@cadenza/viewer", () => import("./idleViewer.ts"))`. */
export const loadThrough = () => undefined;
export const loadMissed = () => undefined;
export const commentHeadings = () => ({ labels: [], show() {}, remove() {} });
export const renderPost = (el: HTMLElement) => ({
  element: el,
  pickSpot: async () => null,
  cancelPick() {},
  setMarkers() {},
  countHeadings() {},
  show() {},
  destroy() {},
});
