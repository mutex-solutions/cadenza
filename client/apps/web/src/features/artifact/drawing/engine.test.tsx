// What the board saves, and the picture it makes when the vector version is too large.
import { render } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { Canvas, pictures } from "./engine.tsx";

let changed: (elements: object[], view: object, files: object) => void;
vi.mock("@excalidraw/excalidraw", () => ({
  Excalidraw: ({ onChange }: { onChange: typeof changed }) => {
    changed = onChange;
    return null;
  },
  MainMenu: Object.assign(() => null, { DefaultItems: { ClearCanvas: () => null } }),
  FONT_FAMILY: { Nunito: 1 },
  getNonDeletedElements: (all: object[]) => all,
  hashElementsVersion: (all: object[]) => all.length,
  restoreElements: (all: object[]) => all,
  getCommonBounds: () => [0, 0, 100, 100],
  exportToSvg: async () => {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.textContent = "x".repeat(3 * 1024 * 1024);
    return svg;
  },
  exportToBlob: async () => new Blob(["picture"], { type: "image/webp" }),
}));

it("saves the first edit, not opening or panning the board", () => {
  const change = vi.fn();
  render(<Canvas theme="light" paper="white" scene={{ elements: [], files: {} }} change={change} link={vi.fn()} />);
  const view = { zoom: { value: 1 }, scrollX: 0 };
  changed([], view, {});
  changed([], { ...view, scrollX: 10 }, {});
  expect(change).not.toHaveBeenCalled();
  changed([{ type: "ellipse" }], view, {});
  expect(change).toHaveBeenCalledOnce();
});

it("keeps photo colors in a large drawing on a dark screen", async () => {
  const { dark } = await pictures({ elements: [{ type: "image" }] as never, files: {} });
  expect(dark).toContain("data:image/webp");
  expect(dark).not.toContain("invert");
});
