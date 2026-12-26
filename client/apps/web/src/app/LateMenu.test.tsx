import { act, fireEvent, render, screen } from "@testing-library/react";
import { lazy, type ComponentType } from "react";
import { MenuItem, MenuPopup, type MenuParts } from "@cadenza/ui-web";
import { describe, expect, it } from "vitest";
import { LateMenu } from "./LateMenu.tsx";
import { press } from "./test/helpers.tsx";

function Items(menu: MenuParts) {
  return <MenuPopup {...menu}>{() => <MenuItem onSelect={() => {}}>First</MenuItem>}</MenuPopup>;
}

/** The menu beside a field; it has loaded when `arrive` was called. */
function page() {
  let loaded!: (m: { default: ComponentType<MenuParts> }) => void;
  const Menu = lazy(() => new Promise<{ default: ComponentType<MenuParts> }>((r) => (loaded = r)));
  render(
    <>
      <LateMenu label="More" menu={Menu} wrapClass="menu-wrap">
        ⋯
      </LateMenu>
      <input aria-label="Search" />
    </>,
  );
  const button = screen.getByRole("button", { name: "More" });
  return { button, field: screen.getByRole("textbox"), arrive: () => act(async () => loaded({ default: Items })) };
}

const expanded = (button: HTMLElement) => button.getAttribute("aria-expanded");

describe("a menu pressed before it has loaded", () => {
  it("opens when it has, under the same button", async () => {
    const { button, arrive } = page();
    press(button);
    expect(expanded(button)).toBe("true");
    await arrive();
    expect(document.activeElement).toBe(screen.getByRole("menuitem", { name: "First" }));
    expect(screen.getByRole("button", { name: "More" })).toBe(button);
    press(button);
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("opens after a double click too", async () => {
    const { button, arrive } = page();
    press(button);
    press(button, 2);
    await arrive();
    expect(screen.getByRole("menu")).toBeTruthy();
  });

  it("stays closed after a second press", async () => {
    const { button, arrive } = page();
    press(button);
    press(button);
    await arrive();
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it.each([
    ["pressed elsewhere", (field: HTMLElement) => fireEvent.pointerDown(field)],
    ["went to a field with a key", (field: HTMLElement) => act(() => field.focus())],
  ])("doesn't open over somebody who %s meanwhile", async (_, goOn) => {
    const { button, field, arrive } = page();
    act(() => button.focus());
    press(button);
    goOn(field);
    expect(expanded(button)).toBe("false");
    await arrive();
    expect(screen.queryByRole("menu")).toBeNull();
  });
});
