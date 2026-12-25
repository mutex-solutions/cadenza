import { afterEach, describe, expect, it, vi } from "vitest";
import { focusAnswers, focusRequest, inReadingPane, pickAnswer, pressRequest } from "./keys.ts";

const REVIEW = `<section class="cz-ask" id="review">
  <button aria-keyshortcuts="c">Ask for changes</button><button aria-keyshortcuts="a">Approve</button>
</section>`;
const ASK = `<section class="cz-ask" id="ask">
  <div role="radiogroup">
    <button role="radio" aria-checked="false">Retry</button><button role="radio" aria-checked="false">Give up</button>
  </div>
  <button type="submit" disabled>Send</button>
</section>`;
const OPEN_ASK = `<section class="cz-ask" id="open"><textarea></textarea><button>Send</button></section>`;
const ACCESS = `<section class="cz-ask req" id="access">
  <button aria-keyshortcuts="n">Don't allow</button><button aria-keyshortcuts="a">Allow</button>
</section>`;
const ANSWERED = `<section class="cz-ask answered" id="done"><button>Change</button></section>`;

function page(html: string): void {
  document.body.innerHTML = html;
}
const el = (sel: string) => document.querySelector<HTMLElement>(sel)!;
const clicked = (sel: string) => {
  const on = vi.fn();
  el(sel).addEventListener("click", on);
  return on;
};

afterEach(() => page(""));

describe("the reading pane", () => {
  it("keeps the artifact's keys away while focus is in the sidebar or a library list", () => {
    page(
      `<div class="sidebar"><a href="/a/1" id="row">Row</a></div><div class="lib-list"><a href="/a/2" id="lib">Row</a></div><h1 tabindex="-1">Title</h1>`,
    );
    expect(inReadingPane(document.body)).toBe(true);
    el("h1").focus();
    expect(inReadingPane()).toBe(true);
    expect(inReadingPane(el("#row"))).toBe(false);
    el("#lib").focus();
    expect(inReadingPane(document.body)).toBe(false);
  });
});

describe("r: go to the request", () => {
  it("says no when nothing asks, and never goes to an answered card", () => {
    page(ANSWERED);
    expect(focusRequest()).toBe(false);
    expect(document.activeElement).toBe(document.body);
  });

  it("lands on the first answer of a question, the chosen one when there is one", () => {
    page(ASK);
    expect(focusRequest()).toBe(true);
    expect(document.activeElement?.textContent).toBe("Retry");
    el("[role=radio]:last-child").setAttribute("aria-checked", "true");
    (document.activeElement as HTMLElement).blur();
    expect(focusRequest()).toBe(true);
    expect(document.activeElement?.textContent).toBe("Give up");
  });

  it("lands in the answer box of a question without choices, and on the first button of a review", () => {
    page(OPEN_ASK);
    focusRequest();
    expect(document.activeElement?.tagName).toBe("TEXTAREA");
    page(REVIEW);
    focusRequest();
    expect(document.activeElement?.textContent).toBe("Ask for changes");
  });

  it("goes round the open cards, one more with every press", () => {
    page(REVIEW + ANSWERED + ASK + ACCESS);
    const where = () => document.activeElement?.closest("section")?.id;
    focusRequest();
    expect(where()).toBe("review");
    focusRequest();
    expect(where()).toBe("ask");
    focusRequest();
    expect(where()).toBe("access");
    focusRequest();
    expect(where()).toBe("review");
  });

  it("stays in the only card there is", () => {
    page(ASK);
    focusRequest();
    focusRequest();
    expect(document.activeElement?.textContent).toBe("Retry");
  });
});

describe("a, n and c: the button that shows the key", () => {
  it("presses it in the first card that has one, and leaves focus where it was", () => {
    page(`<h1 tabindex="-1">Title</h1>` + ASK + REVIEW + ACCESS);
    el("h1").focus();
    const approve = clicked("#review [aria-keyshortcuts=a]");
    const allow = clicked("#access [aria-keyshortcuts=a]");
    const deny = clicked("#access [aria-keyshortcuts=n]");
    expect(pressRequest("a")).toBe(true);
    expect(approve).toHaveBeenCalledTimes(1);
    expect(allow).not.toHaveBeenCalled();
    expect(pressRequest("n")).toBe(true);
    expect(deny).toHaveBeenCalledTimes(1);
    expect(document.activeElement).toBe(el("h1"));
  });

  it("starts with the card focus is in", () => {
    page(REVIEW + ACCESS);
    const approve = clicked("#review [aria-keyshortcuts=a]");
    const allow = clicked("#access [aria-keyshortcuts=a]");
    el("#access button").focus();
    expect(pressRequest("a")).toBe(true);
    expect(allow).toHaveBeenCalledTimes(1);
    expect(approve).not.toHaveBeenCalled();
  });

  it("says no when no card takes the key or its button is off", () => {
    page(ASK + ANSWERED);
    expect(pressRequest("a")).toBe(false);
    page(REVIEW);
    el("[aria-keyshortcuts=a]").setAttribute("disabled", "");
    const approve = clicked("[aria-keyshortcuts=a]");
    expect(pressRequest("a")).toBe(false);
    expect(approve).not.toHaveBeenCalled();
    expect(pressRequest("c")).toBe(true);
  });
});

describe("a with nothing to approve, and 1 to 9", () => {
  it("goes to the answers of the first question", () => {
    page(ACCESS + ASK);
    expect(focusAnswers()).toBe(true);
    expect(document.activeElement?.textContent).toBe("Retry");
    page(ACCESS);
    expect(focusAnswers()).toBe(false);
  });

  it("picks the answer with that number and puts focus on it", () => {
    page(REVIEW + ASK);
    const second = clicked("[role=radio]:last-child");
    expect(pickAnswer(2)).toBe(true);
    expect(second).toHaveBeenCalledTimes(1);
    expect(document.activeElement?.textContent).toBe("Give up");
    expect(pickAnswer(3)).toBe(false);
    page(REVIEW);
    expect(pickAnswer(1)).toBe(false);
  });
});

it("a key pressed in a card that is done never presses a button of another card", () => {
  page(ANSWERED + REVIEW);
  const approve = clicked('#review [aria-keyshortcuts="a"]');
  el("#done button").focus();
  expect(pressRequest("a")).toBe(false);
  expect(approve).not.toHaveBeenCalled();
});

describe("the keys of a paged post", () => {
  it("press the bar's buttons, and leave the key alone when no post has pages", async () => {
    const { pressPageButton } = await import("./keys.ts");
    expect(pressPageButton("Next page")).toBe(false);
    document.body.innerHTML = `<nav class="cz-pagebar"><button>Contents</button>
      <button aria-label="Previous page" disabled>‹</button><button aria-label="Next page">›</button></nav>`;
    const pressed = vi.fn();
    for (const b of document.querySelectorAll("button"))
      b.addEventListener("click", () => pressed(b.getAttribute("aria-label") ?? b.textContent));
    expect(pressPageButton("Next page")).toBe(true);
    expect(pressPageButton("Contents")).toBe(true);
    expect(pressPageButton("Previous page")).toBe(true);
    expect(pressed.mock.calls.flat()).toEqual(["Next page", "Contents"]);
    document.body.innerHTML = "";
  });
});
