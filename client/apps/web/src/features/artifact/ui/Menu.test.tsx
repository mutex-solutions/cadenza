import { fireEvent, render, screen } from "@testing-library/react";
import { Profiler } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { Menu } from "./Menu.tsx";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("uses the height under its button, also after the window changed", () => {
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue({ top: 46 } as DOMRect);
  vi.stubGlobal("innerHeight", 844);
  render(<Menu label="More" items={[{ label: "Delete", onSelect: () => {} }]} />);
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  const menu = screen.getByRole("menu");
  expect(menu.style.maxHeight).toBe("786px");
  vi.stubGlobal("innerHeight", 390);
  fireEvent(window, new Event("resize"));
  expect(menu.style.maxHeight).toBe("332px");
});

it("closes with an Escape pressed the moment it is on the page", () => {
  const shown = () => {
    if (screen.queryByRole("menu")) fireEvent.keyDown(document.activeElement!, { key: "Escape" });
  };
  render(
    <Profiler id="shown" onRender={shown}>
      <Menu label="More" items={[{ label: "Delete", onSelect: () => {} }]} />
    </Profiler>,
  );
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  expect(screen.queryByRole("menu")).toBeNull();
  expect(document.activeElement).toBe(screen.getByRole("button", { name: "More" }));
});
