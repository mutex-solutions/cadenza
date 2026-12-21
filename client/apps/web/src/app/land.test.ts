import { act, fireEvent, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { land } from "./land.ts";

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
