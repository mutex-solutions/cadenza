import { act, fireEvent, render, screen } from "@testing-library/react";
import { useRef } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { inKeyList } from "./keyList.ts";
import { KeyProvider } from "./keys.tsx";
import { singleKeysPref } from "./prefs.ts";
import { useEnterList } from "./enterList.ts";
import { useRowKeys } from "./rowKeys.ts";

afterEach(() => singleKeysPref.set(true));

const NAMES = ["One", "Two", "Three", "Four", "Five"];

function Cells({ main = false, pages, current }: { main?: boolean; pages?: number; current?: string }) {
  const nav = useRef<HTMLElement>(null);
  useRowKeys(nav, "a.cell", { main, pages });
  return (
    <>
      <button type="button">Outside</button>
      <input type="radio" aria-label="Choice" />
      <nav ref={nav} data-keylist>
        {NAMES.map((n) => (
          <a key={n} className="cell" href={`/${n}`} aria-current={n === current ? "page" : undefined}>
            {n}
          </a>
        ))}
      </nav>
    </>
  );
}

function Page({ rows = NAMES }: { rows?: string[] }) {
  useEnterList("[data-keylist] a[tabindex='0']", "[data-keylist] a");
  return (
    <>
      <button type="button">Outside</button>
      <div data-keylist>
        {rows.map((n, i) => (
          <a key={n} href={`/${n}`} tabIndex={i === 1 ? 0 : -1}>
            {n}
          </a>
        ))}
      </div>
    </>
  );
}

const show = (ui: React.ReactNode) => render(<KeyProvider>{ui}</KeyProvider>);
const link = (name: string) => screen.getByRole("link", { name });
/** Presses a key where focus is; true when the app took it. */
const press = (key: string, extra: KeyboardEventInit = {}) =>
  !fireEvent.keyDown(document.activeElement ?? document.body, { key, shiftKey: key.length === 1 && key !== key.toLowerCase(), ...extra });
const focused = () => document.activeElement?.textContent;

describe("a list the keys move in", () => {
  it("moves with j k and the arrows, and stops at the ends", () => {
    show(<Cells />);
    act(() => link("One").focus());
    expect(inKeyList()).toBe(true);
    expect(press("j")).toBe(true);
    expect(focused()).toBe("Two");
    press("ArrowDown");
    expect(focused()).toBe("Three");
    press("k");
    press("ArrowUp");
    expect(focused()).toBe("One");
    press("k");
    expect(focused()).toBe("One");
    press("G");
    expect(focused()).toBe("Five");
    press("j");
    expect(focused()).toBe("Five");
    press("g");
    press("g");
    expect(focused()).toBe("One");
    press("End");
    expect(focused()).toBe("Five");
    press("Home");
    expect(focused()).toBe("One");
  });

  it("leaves the keys alone while focus is outside it", () => {
    show(<Cells />);
    act(() => screen.getByRole("button", { name: "Outside" }).focus());
    expect(inKeyList()).toBe(false);
    expect(press("j")).toBe(false);
    expect(focused()).toBe("Outside");
  });

  it("a main list takes the keys from anywhere, starting at the section that is open", () => {
    show(<Cells main current="Three" />);
    expect(press("j")).toBe(true);
    expect(focused()).toBe("Four");
    act(() => (document.activeElement as HTMLElement).blur());
    press("k");
    expect(focused()).toBe("Two");
    act(() => screen.getByRole("button", { name: "Outside" }).focus());
    press("G");
    expect(focused()).toBe("Five");
  });

  it("leaves the arrows to a choice that has focus", () => {
    show(<Cells main current="Three" />);
    act(() => screen.getByRole("radio").focus());
    expect(press("ArrowDown")).toBe(false);
    expect(document.activeElement).toBe(screen.getByRole("radio"));
  });

  it("moves several at a time with ctrl D and ctrl U when the list has pages", () => {
    show(<Cells pages={3} />);
    act(() => link("One").focus());
    press("d", { ctrlKey: true });
    expect(focused()).toBe("Four");
    press("PageDown");
    expect(focused()).toBe("Five");
    press("u", { ctrlKey: true });
    expect(focused()).toBe("Two");
    press("PageUp");
    expect(focused()).toBe("One");
  });

  it("keeps the arrows and drops j k when single-key shortcuts are off", () => {
    show(<Cells />);
    act(() => link("One").focus());
    singleKeysPref.set(false);
    expect(press("j")).toBe(false);
    expect(focused()).toBe("One");
    expect(press("ArrowDown")).toBe(true);
    expect(focused()).toBe("Two");
  });
});

describe("stepping into the screen's list", () => {
  it("j and k start at the row Tab would reach; gg and G at the first and last", () => {
    show(<Page />);
    expect(press("j")).toBe(true);
    expect(focused()).toBe("Two");
    act(() => (document.activeElement as HTMLElement).blur());
    press("k");
    expect(focused()).toBe("Two");
    act(() => (document.activeElement as HTMLElement).blur());
    press("G");
    expect(focused()).toBe("Five");
    act(() => screen.getByRole("button", { name: "Outside" }).focus());
    press("g");
    press("g");
    expect(focused()).toBe("One");
  });

  it("does nothing inside a list, and nothing when there are no rows", () => {
    const { unmount } = show(<Page />);
    act(() => link("Four").focus());
    expect(press("j")).toBe(false);
    expect(focused()).toBe("Four");
    unmount();
    show(<Page rows={[]} />);
    expect(press("j")).toBe(false);
  });
});
