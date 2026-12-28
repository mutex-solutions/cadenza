// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { buildHostHtml } from "./hostHtml";
import type { HostQuestion } from "./hostQuestions";

type Sent = { type: string; ids?: string[]; id?: string; act?: string; choice?: number; px?: number };
interface Bridge {
  render: (posts: { id: string; attachments: unknown[] }[]) => void;
  questions: (postId: string, list: HostQuestion[]) => void;
  where: (id: string) => void;
  pressPage: (postId: string, what: string) => void;
}

const POST = { id: "p1", attachments: [] };
const ask = (over: Partial<HostQuestion> = {}): HostQuestion => ({
  id: "q1",
  at: { attachment: 0, block: "goal" },
  head: "1 of 2 · Claude Code asks",
  html: "<p>Which <b>colour</b>?</p>",
  open: true,
  choices: [
    { text: "Red", on: false, tag: "Recommended" },
    { text: "Blue", on: false },
  ],
  buttons: [
    { act: "queue", label: "Add to queue" },
    { act: "send", label: "Send", main: true, off: true },
  ],
  ...over,
});

let sent: Sent[] = [];
/** On the phone each page has a window of its own: here the one before stops listening and measuring. */
let endPage = () => {};
/** The host page with a viewer whose posts have the parts "goal" and "risks"; an older viewer has no places. */
function boot(older = false, viewer: object = {}): Bridge {
  endPage();
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k", nonce: "n1" });
  const script = [...html.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/g)].at(-1)?.[1] ?? "";
  document.body.innerHTML = '<main id="posts"></main>';
  sent = [];
  const w = window as unknown as Record<string, unknown>;
  w.ReactNativeWebView = { postMessage: (m: string) => sent.push(JSON.parse(m) as Sent) };
  w.CadenzaViewer = {
    renderPost: (box: HTMLElement) => {
      box.innerHTML = '<div data-part="goal"></div><div data-part="risks"></div>';
      const placeAfter = (_a: number, block?: string) => box.querySelector(`[data-part="${block}"]`);
      return { destroy: () => undefined, ...(older ? {} : { placeAfter }), ...viewer };
    },
  };
  const listen = vi.spyOn(window, "addEventListener");
  const every = vi.spyOn(globalThis, "setInterval");
  new Function(script)();
  const heard = listen.mock.calls.slice();
  const timers = every.mock.results.map((r) => r.value as ReturnType<typeof setInterval>);
  listen.mockRestore();
  every.mockRestore();
  endPage = () => {
    for (const [kind, f] of heard) window.removeEventListener(kind, f);
    for (const t of timers) clearInterval(t);
  };
  return w.__cz as Bridge;
}
const card = (id = "q1") => document.querySelector<HTMLElement>(`[data-q="${id}"]`);
const messages = (type: string) => sent.filter((m) => m.type === type);
/** A tap by the reader; a click a script makes isn't trusted. */
const tap = (el: Element | null | undefined, trusted = true) => {
  const e = new MouseEvent("click", { bubbles: true });
  Object.defineProperty(e, "isTrusted", { value: trusted });
  el?.dispatchEvent(e);
};
const button = (label: string) => [...document.querySelectorAll("button")].find((b) => b.textContent === label);

describe("a question at its part", () => {
  let cz: Bridge;
  beforeEach(() => {
    cz = boot();
    cz.render([POST]);
  });

  it("is drawn there, and the app hears which ones have no part there", () => {
    cz.questions("p1", [ask(), ask({ id: "q2", at: { attachment: 0, block: "gone" } })]);
    expect(card()?.parentElement?.dataset.part).toBe("goal");
    expect(card("q2")).toBeNull();
    expect(messages("unplaced").map((m) => m.ids)).toEqual([["q2"]]);
    expect(card()?.textContent).toContain("Which colour?");
    expect(card()?.textContent).toContain("Recommended");
  });

  it("tells the app where each one is, once, and not the finished line or one that doesn't show", () => {
    const real = Element.prototype.getBoundingClientRect;
    const tops: Record<string, [number, number]> = { q1: [100, 200], q2: [400, 0], "done:0:risks": [700, 50] };
    vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
      const box = tops[this.getAttribute("data-q") ?? ""];
      return box ? new DOMRect(16, box[0], 300, box[1]) : real.call(this);
    });
    const list = [ask(), ask({ id: "q2" }), ask({ id: "done:0:risks", at: { attachment: 0, block: "risks" } })];
    cz.questions("p1", list);
    cz.questions("p1", list);
    vi.restoreAllMocks();
    expect(messages("places")).toEqual([{ type: "places", list: [{ id: "q1", top: 100, bottom: 300 }], k: "k" }]);
  });

  it("says what the buttons do right above them", () => {
    cz.questions("p1", [ask({ hint: "Skip tells the agent." })]);
    expect(card()?.lastElementChild?.previousElementSibling?.textContent).toBe("Skip tells the agent.");
    expect(card()?.lastElementChild?.textContent).toBe("Add to queueSend");
  });

  it("tells the app each tap, and nothing a script clicks", () => {
    cz.questions("p1", [ask({ words: { text: "Your own words", empty: true, label: "Your own words" } })]);
    tap(card()?.querySelectorAll('[role="radio"]')[1]);
    tap(button("Your own words"));
    tap(button("Add to queue"));
    tap(button("Add to queue"), false);
    expect(messages("question").map((m) => [m.id, m.act, m.choice])).toEqual([
      ["q1", "choose", 1],
      ["q1", "write", undefined],
      ["q1", "queue", undefined],
    ]);
  });

  it("doesn't take the second tap of a double tap for one on the button that came where the first was", () => {
    const clock = vi.spyOn(Date, "now").mockReturnValue(10_000);
    cz.questions("p1", [ask({ buttons: [{ act: "skip", label: "Skip" }] })]);
    tap(button("Skip"));
    cz.questions("p1", [ask({ open: false, buttons: [{ act: "take-back", label: "Answer after all" }] })]);
    clock.mockReturnValue(10_250);
    tap(button("Answer after all"));
    expect(messages("question").map((m) => m.act)).toEqual(["skip"]);
    clock.mockReturnValue(11_000);
    tap(button("Answer after all"));
    expect(messages("question").map((m) => m.act)).toEqual(["skip", "take-back"]);
    clock.mockRestore();
  });

  it("changes in place, keeps the focus, and draws the others no second time", () => {
    cz.questions("p1", [ask(), ask({ id: "q2", at: { attachment: 0, block: "risks" } })]);
    const other = card("q2")?.firstChild;
    card()?.querySelectorAll<HTMLElement>('[role="radio"]')[0]?.focus();
    const picked = ask({
      choices: [
        { text: "Red", on: true },
        { text: "Blue", on: false },
      ],
    });
    cz.questions("p1", [picked, ask({ id: "q2", at: { attachment: 0, block: "risks" } })]);
    expect(card()?.querySelector('[aria-checked="true"]')?.textContent).toBe("Red");
    expect(document.activeElement?.textContent).toBe("Red");
    expect(card("q2")?.firstChild).toBe(other);
  });

  it("says before the buttons who else can answer, and who can read what is attached", () => {
    cz.questions("p1", [ask({ before: "You or Mai can answer. The first answer counts." })]);
    const note = [...(card()?.querySelectorAll(".cz-q-note") ?? [])].find((n) => n.textContent?.startsWith("You or Mai"));
    expect(note).toBeTruthy();
    expect(note!.compareDocumentPosition(button("Send")!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("is there again when the post is drawn again, and goes when the app no longer shows it", () => {
    cz.questions("p1", [ask()]);
    cz.render([POST]);
    expect(card()).not.toBeNull();
    cz.questions("p1", []);
    expect(card()).toBeNull();
  });

  it("shows words as words: no HTML of a choice or a state runs, and the question keeps only Markdown's", () => {
    const bad = "<img src=x onerror=alert(1)>";
    cz.questions("p1", [
      ask({
        html: `<p>Hi</p><script>1</script>${bad}`,
        choices: [{ text: bad, on: false }],
        state: bad,
        error: bad,
        said: bad,
        proposal: bad,
      }),
    ]);
    expect(card()?.querySelector("script")).toBeNull();
    expect(card()?.innerHTML).not.toMatch(/<img[^>]*onerror/);
    expect(card()?.querySelector('[role="radio"]')?.textContent).toBe(bad);
  });

  it("takes no more taps on its choices once it is done", () => {
    cz.questions("p1", [ask({ open: false, buttons: [] })]);
    expect(card()?.querySelector<HTMLButtonElement>('[role="radio"]')?.disabled).toBe(true);
  });

  it("says again where it is each time the page's height changes, until you tap or another page opens", () => {
    cz.questions("p1", [ask()]);
    let [height, top] = [100, 40];
    document.getElementById("posts")!.getBoundingClientRect = () => ({ height }) as DOMRect;
    card()!.getBoundingClientRect = () => ({ top }) as DOMRect;
    const grows = (by: number) => {
      height += by;
      top += by;
      window.dispatchEvent(new Event("load"));
    };
    const places = () => messages("where").map((m) => m.px);
    grows(10);
    expect(places()).toEqual([]);
    cz.where("q1");
    grows(300);
    window.dispatchEvent(new Event("load"));
    expect(places()).toEqual([50, 350]);
    tap(card());
    grows(20);
    expect(places()).toEqual([50, 350]);
    cz.where("q1");
    cz.pressPage("p1", "next");
    grows(20);
    expect(places()).toEqual([50, 350, 370]);
  });

  it("says how far down it is", () => {
    cz.questions("p1", [ask()]);
    cz.where("q1");
    cz.where("gone");
    expect(messages("where")).toHaveLength(1);
    expect(messages("where")[0]).toMatchObject({ id: "q1", px: 0 });
  });
});

it("has its page opened first, without a step for Back, and says where it is after the page scrolled to its part", () => {
  const showSpot = vi.fn();
  const cz = boot(false, { showSpot });
  cz.render([POST]);
  cz.questions("p1", [ask()]);
  cz.where("q1");
  expect(showSpot.mock.calls).toEqual([[{ attachment: 0, block: "goal" }, "replace"]]);
  expect(messages("where")).toHaveLength(1);
});

it("on a viewer from before questions had places, none is placed and the app shows them", () => {
  const cz = boot(true);
  cz.render([POST]);
  cz.questions("p1", [ask()]);
  expect(messages("unplaced").at(-1)?.ids).toEqual(["q1"]);
});

it("without a viewer, none is placed and the app shows them", () => {
  const cz = boot();
  cz.questions("p1", [ask()]);
  expect(messages("unplaced").at(-1)?.ids).toEqual(["q1"]);
});
