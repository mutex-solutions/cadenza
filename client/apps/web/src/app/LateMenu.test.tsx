import { act, fireEvent, render, screen } from "@testing-library/react";
import type { ComponentType } from "react";
import { MenuItem, MenuPopup, type MenuParts } from "@cadenza/ui-web";
import { afterEach, describe, expect, it, vi } from "vitest";
import { firstScreenShows, forgetFirstScreen } from "./firstScreen.ts";
import { LateMenu, menuFile } from "./LateMenu.tsx";
import { ServerAway } from "./ServerAway.tsx";
import { press } from "./test/helpers.tsx";

function Items(menu: MenuParts) {
  return <MenuPopup {...menu}>{() => <MenuItem onSelect={() => {}}>First</MenuItem>}</MenuPopup>;
}

/** The menu beside a field; it has loaded when `arrive` was called. */
function page() {
  let loaded!: (m: { default: ComponentType<MenuParts> }) => void;
  const file = menuFile(() => new Promise<{ default: ComponentType<MenuParts> }>((r) => (loaded = r)));
  render(
    <>
      <LateMenu label="More" menu={file} wrapClass="menu-wrap">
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

const PAGE = '<script type="module" src="/assets/index-one.js"></script><script src="/config.js"></script>';

describe("a menu while the server is away", () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    forgetFirstScreen();
  });

  it("is asked for as the rows are drawn, says nothing until it is pressed, then says so there and opens", async () => {
    vi.useFakeTimers();
    forgetFirstScreen();
    const built = new DOMParser().parseFromString(PAGE, "text/html");
    vi.spyOn(document, "querySelector").mockImplementation((q: string) => built.querySelector(q));
    let away = true;
    vi.stubGlobal("fetch", async () => {
      if (away) throw new TypeError("Failed to fetch");
      return new Response(PAGE);
    });
    const load = vi.fn(async () => {
      if (away) throw new TypeError("Importing a module script failed.");
      return { default: Items };
    });
    render(
      <>
        <LateMenu label="More" menu={menuFile(load)} wrapClass="menu-wrap">
          ⋯
        </LateMenu>
        <ServerAway />
      </>,
    );
    expect(load).not.toHaveBeenCalled();
    act(() => firstScreenShows());
    expect(load).toHaveBeenCalledTimes(1);
    await act(() => vi.advanceTimersByTimeAsync(500));
    expect(screen.queryByText(/Can't reach the server/)).toBeNull();

    const button = screen.getByRole("button", { name: "More" });
    press(button);
    expect(button.parentElement!.textContent).toContain("Can't reach the server. Cadenza keeps trying.");
    expect(screen.getAllByText(/Can't reach the server/)).toHaveLength(1);
    away = false;
    await act(() => vi.advanceTimersByTimeAsync(5_000));
    expect(screen.getByRole("menuitem", { name: "First" })).toBeTruthy();
    expect(screen.queryByText(/Can't reach the server/)).toBeNull();
  });
});
