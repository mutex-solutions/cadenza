// The keyboard keeps its place when the control that had focus goes away or is switched off while it saves.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { keepFocus } from "./keepFocus.ts";

let stop: () => void;
const el = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const key = () => document.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter" }));
const wait = (ms = 200) => vi.advanceTimersByTimeAsync(ms);
/** A browser takes focus off a control that is switched off; happy-dom leaves it there. */
const switchOff = (b: HTMLButtonElement) => {
  b.blur();
  b.disabled = true;
};

beforeEach(() => {
  vi.useFakeTimers();
  history.replaceState(null, "", "/");
  document.body.innerHTML = `<a id="skip" href="#main">Skip</a><div id="root">
    <p id="away"><button id="reload">Reload</button></p>
    <main id="main"><h1 id="title">Library</h1>
      <div id="line"><input id="q"><button id="a">A</button><a id="b" href="#b">B</a></div>
    </main></div>`;
  stop = keepFocus();
});
afterEach(() => {
  stop();
  vi.useRealTimers();
  document.body.innerHTML = "";
});

describe("keepFocus", () => {
  it("knows what had focus before it started", async () => {
    stop();
    el("a").focus();
    vi.spyOn(el("a"), "matches").mockImplementation((s) => s === ":focus-visible");
    stop = keepFocus();
    el("a").remove();
    await wait();
    expect(document.activeElement).toBe(el("b"));
  });
  it("gives focus back to a control that was switched off while it saved", async () => {
    el("a").focus();
    key();
    switchOff(el("a"));
    await wait();
    el<HTMLButtonElement>("a").disabled = false;
    await wait();
    expect(document.activeElement).toBe(el("a"));
  });

  it("moves to a control beside one that is gone, never into a field", async () => {
    el("a").focus();
    key();
    el("a").remove();
    await wait();
    expect(document.activeElement).toBe(el("b"));
  });

  it("moves to a control beside one that stays switched off", async () => {
    el("a").focus();
    key();
    switchOff(el("a"));
    await wait(4000);
    expect(document.activeElement).toBe(el("b"));
  });

  it.each([
    ["the next request, not the button that declines it", "#one", "#two"],
    ["the one before when it was the last", "#two", "#one"],
  ])("moves to %s", async (_, answered, next) => {
    const row = (id: string) => `<li id="${id}">Mai shares a note<button>Decline</button><button>Accept</button></li>`;
    el("line").innerHTML = `<ul>${row("one")}${row("two")}</ul>`;
    document.querySelector<HTMLElement>(`${answered} button:last-child`)!.focus();
    key();
    document.querySelector(answered)!.remove();
    await wait();
    expect(document.activeElement).toBe(document.querySelector(next));
  });

  it("moves to the title rather than to a button that would act at once", async () => {
    el("line").innerHTML = `<button id="send">Send</button><button id="delete">Delete</button>`;
    el("send").focus();
    key();
    el("send").remove();
    await wait();
    expect(document.activeElement).toBe(el("title"));
  });

  it("moves to the screen's title when nothing is left there, not to the skip link", async () => {
    el("reload").focus();
    key();
    el("reload").remove();
    await wait();
    expect(document.activeElement).toBe(el("title"));
  });

  it("stays in the dialog in front", async () => {
    document.body.insertAdjacentHTML(
      "beforeend",
      `<div role="dialog" aria-modal="true"><button id="close">Close</button></div><button id="gone">Gone</button>`,
    );
    el("gone").focus();
    key();
    el("gone").remove();
    await wait();
    expect(document.activeElement).toBe(el("close"));
  });

  it("leaves focus where a screen put it", async () => {
    el("a").focus();
    key();
    el("a").remove();
    el("q").focus();
    await wait();
    expect(document.activeElement).toBe(el("q"));
  });

  it("does nothing after a click, on another screen, or when the person left the control", async () => {
    el("a").focus();
    document.dispatchEvent(new Event("pointerdown"));
    el("a").remove();
    await wait();
    expect(document.activeElement).toBe(document.body);

    el("b").focus();
    key();
    history.replaceState(null, "", "/settings");
    el("b").remove();
    await wait();
    expect(document.activeElement).toBe(document.body);

    el("reload").focus();
    key();
    el("reload").blur();
    await wait();
    el("reload").remove();
    await wait();
    expect(document.activeElement).toBe(document.body);
  });
});
