// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { buildHostHtml } from "./hostHtml";
import type { HostComments } from "./hostComments";

interface Place {
  label: string;
  spot?: object;
}
interface Given {
  readOnly: () => boolean;
  hint?: () => boolean;
  taken?: string[];
  open: (place: Place) => void;
}
interface Bridge {
  render: (posts: { id: string; summary_html?: string; attachments: unknown[] }[]) => void;
  comments: (c: HostComments) => void;
  commented: () => void;
}

const TEXT = { id: "p1", summary_html: "<h2>Checks</h2>", attachments: [] };
const some = (over: Partial<HostComments> = {}): HostComments => ({ postId: "p1", write: true, hint: false, counts: {}, ...over });

let sent: { type: string }[] = [];
const show = vi.fn();
/** The headings of a post that is only a text, which the viewer draws. */
const countHeadings = vi.fn();
const commentHeadings = vi.fn((_text: HTMLElement, _host: Given, _whole: boolean) => ({
  labels: ["Checks"],
  show,
  remove: () => undefined,
}));
/** What the viewer was given for the parts of the post drawn last. */
let parts: Given | undefined;

function boot(viewer: object = { commentHeadings }): Bridge {
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k" });
  const script = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)].at(-1)?.[1] ?? "";
  document.body.innerHTML = '<main id="posts"></main>';
  sent = [];
  const w = window as unknown as Record<string, unknown>;
  w.ReactNativeWebView = { postMessage: (m: string) => sent.push(JSON.parse(m) as { type: string }) };
  w.CadenzaViewer = {
    renderPost: (_box: HTMLElement, _attachments: unknown[], o: { comments?: Given }) => {
      parts = o.comments;
      return { destroy: () => undefined, countHeadings };
    },
    ...viewer,
  };
  new Function(script)();
  return w.__cz as Bridge;
}

beforeEach(() => {
  vi.clearAllMocks();
  parts = undefined;
});

describe("the comment buttons in the phone's page", () => {
  it("tell the app which part or heading was tapped", () => {
    const cz = boot();
    cz.comments(some());
    cz.render([TEXT]);
    parts?.open({ label: "Numbers", spot: { attachment: 0, block: "numbers" } });
    commentHeadings.mock.calls[0]?.[1].open({ label: "Checks" });
    expect(sent.filter((m) => m.type === "comment")).toEqual([
      { k: "k", type: "comment", postId: "p1", label: "Numbers", spot: { attachment: 0, block: "numbers" } },
      { k: "k", type: "comment", postId: "p1", label: "Checks" },
    ]);
  });

  it("count the comments on a heading, also those that come later without drawing again", () => {
    const cz = boot();
    cz.comments(some({ counts: { Checks: 1 } }));
    cz.render([TEXT]);
    expect(show).toHaveBeenLastCalledWith({ Checks: 1 });
    cz.comments(some({ counts: { Checks: 2 } }));
    expect(show).toHaveBeenLastCalledWith({ Checks: 2 });
    expect(countHeadings.mock.calls).toEqual([[{ Checks: 1 }], [{ Checks: 2 }]]);
    expect(parts?.taken).toEqual(["Checks"]);
    expect(commentHeadings).toHaveBeenCalledTimes(1);
  });

  it("say Comment once, on the first of the post: a heading, else a part", () => {
    const cz = boot();
    cz.comments(some({ hint: true }));
    cz.render([{ ...TEXT, summary_html: undefined }]);
    expect(parts?.hint?.()).toBe(true);
    cz.render([TEXT]);
    expect(parts?.hint).toBeUndefined();
  });

  it("go on after a comment on an opened picture was written or left", () => {
    const cz = boot();
    cz.comments(some());
    cz.render([TEXT]);
    cz.commented();
    cz.comments(some({ counts: { Checks: 1 } }));
    expect(show).toHaveBeenLastCalledWith({ Checks: 1 });
  });

  it.each([true, false])("lets headings and attachments ask whether comments are read-only (write: %s)", (write) => {
    const cz = boot();
    cz.comments(some({ write }));
    cz.render([{ ...TEXT, attachments: [{ name: "notes.pdf" }] }]);
    expect(parts?.readOnly()).toBe(!write);
    expect(commentHeadings.mock.calls[0]?.[1].readOnly()).toBe(!write);
  });

  it("are not there where the app gives none, and an older viewer draws the post without them", () => {
    boot().render([TEXT]);
    expect(parts).toBeUndefined();
    expect(commentHeadings).not.toHaveBeenCalled();
    const old = boot({});
    old.comments(some());
    expect(() => old.render([TEXT])).not.toThrow();
    expect(document.querySelector(".cz-host-summary h2")?.textContent).toBe("Checks");
  });
});
