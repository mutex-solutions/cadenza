import { act, fireEvent, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { land } from "./land.ts";

describe("where focus lands after a jump", () => {
  const add = (html: string) => act(() => void document.body.insertAdjacentHTML("beforeend", html));
  afterEach(() => {
    document.body.innerHTML = "";
    vi.useRealTimers();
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

  it("skips a hidden link that takes the focus all the same, as in Safari", async () => {
    add(`<a id="old" class="section" href="/old">Old</a>`);
    (document.getElementById("old") as HTMLElement).checkVisibility = () => false;
    vi.useFakeTimers();
    land(".section", "#title");
    vi.advanceTimersByTime(0);
    vi.useRealTimers();
    expect(document.activeElement).toBe(document.body);
    act(() => document.getElementById("old")?.remove());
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

  it.each([
    ["still waits while the library says Loading…", `<p class="lib-msg">Loading…</p>`, "row"],
    ["gives up on a screen that has loaded", "", ""],
  ])("%s", async (_, main, focused) => {
    vi.useFakeTimers();
    add(`<main class="lib-main">${main}</main>`);
    land("#row");
    await act(() => vi.advanceTimersByTimeAsync(4_000));
    act(() => {
      (document.querySelector(".lib-main") as HTMLElement).innerHTML = `<a id="row" href="/x">Row</a>`;
    });
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(document.activeElement?.id).toBe(focused);
  });
});
