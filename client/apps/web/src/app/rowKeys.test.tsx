import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useRef } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { KeyProvider } from "./keys.tsx";
import { singleKeysPref } from "./prefs.ts";
import { inKeyList, land, useEnterList, useRowKeys } from "./rowKeys.ts";

afterEach(() => singleKeysPref.set(true));

const NAMES = ["One", "Two", "Three", "Four", "Five"];

function Cells({ main = false, pages, current }: { main?: boolean; pages?: number; current?: string }) {
  const nav = useRef<HTMLElement>(null);
  useRowKeys(nav, "a.cell", { main, pages });
  return (
    <>
      <button type="button">Outside</button>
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

describe("where focus lands after a jump", () => {
  const add = (html: string) => act(() => void document.body.insertAdjacentHTML("beforeend", html));
  afterEach(() => {
    document.body.innerHTML = "";
  });

  it("takes the first of the selectors that is on the page", async () => {
    add(`<h1 id="title" tabindex="-1">Title</h1><a id="row" href="/x">Row</a>`);
    land("#row", "#title");
    await waitFor(() => expect(document.activeElement?.id).toBe("row"));
  });

  it("waits for the screen, and a better match that shows up later takes over", async () => {
    land("#row", "#title");
    add(`<h1 id="title" tabindex="-1">Title</h1>`);
    await waitFor(() => expect(document.activeElement?.id).toBe("title"));
    add(`<a id="row" href="/x">Row</a>`);
    await waitFor(() => expect(document.activeElement?.id).toBe("row"));
  });

  it("skips what cannot take focus, like the screen being left while the next one loads", async () => {
    add(`<a id="old" class="section" href="/old">Old</a>`);
    const old = document.getElementById("old") as HTMLElement;
    old.focus = () => undefined;
    land(".section", "#title");
    await act(async () => undefined);
    expect(document.activeElement).toBe(document.body);
    add(`<a id="new" class="section" href="/new">New</a>`);
    await waitFor(() => expect(document.activeElement?.id).toBe("new"));
  });

  it("stops as soon as the reader presses a key", async () => {
    add(`<h1 id="title" tabindex="-1">Title</h1>`);
    land("#row", "#title");
    await waitFor(() => expect(document.activeElement?.id).toBe("title"));
    fireEvent.keyDown(document.body, { key: "j" });
    add(`<a id="row" href="/x">Row</a>`);
    await act(async () => undefined);
    expect(document.activeElement?.id).toBe("title");
  });

  it("stops when the reader moved focus somewhere else", async () => {
    add(`<h1 id="title" tabindex="-1">Title</h1><button id="other">Other</button>`);
    land("#row", "#title");
    await waitFor(() => expect(document.activeElement?.id).toBe("title"));
    act(() => document.getElementById("other")?.focus());
    add(`<a id="row" href="/x">Row</a>`);
    await act(async () => undefined);
    expect(document.activeElement?.id).toBe("other");
  });
});
