// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { buildHostHtml } from "./hostHtml";

/** Runs the host page's bridge in this DOM and returns window.__cz with what the page sent. */
function boot() {
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k" });
  const script = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)].at(-1)?.[1] ?? "";
  document.body.innerHTML = '<div id="posts"></div>';
  const sent: unknown[] = [];
  const w = window as unknown as Record<string, unknown>;
  w.ReactNativeWebView = { postMessage: (m: string) => sent.push(JSON.parse(m)) };
  w.CadenzaViewer = { renderPost: () => ({ destroy: () => undefined }) };
  new Function(script)();
  return { cz: w.__cz as { render: (posts: unknown[]) => void }, sent };
}

describe("the host page's HTML", () => {
  it("keeps Markdown and drops scripts, handlers, forms and javascript: links", () => {
    const { cz } = boot();
    cz.render([
      {
        id: "p1",
        title: "t",
        attachments: [],
        summary_html:
          '<p onclick="x()">Hi <a href="javascript:alert(1)">bad</a> <a href="https://ok.test">ok</a></p><script>alert(1)</script>' +
          '<img src="x" onerror="alert(1)"><form action="https://evil.test"><input name="p"></form><iframe src="https://evil.test"></iframe>',
      },
    ]);
    const out = document.querySelector(".cz-host-summary")?.innerHTML ?? "";
    expect(out).not.toMatch(/script|onclick|onerror|javascript:|<form|<iframe/i);
    expect(out).toContain('<a href="https://ok.test">ok</a>');
    expect(out).toContain("Hi ");
  });

  it("keeps the side a table's author put a column on", () => {
    const { cz } = boot();
    const summary_html =
      '<table><tr><th style="text-align:right">ms</th><td style="text-align:right">9</td><td style="color:red">x</td></tr></table>';
    cz.render([{ id: "p1", title: "t", attachments: [], summary_html }]);
    const cells = [...document.querySelectorAll(".cz-host-summary :is(th, td)")];
    expect(cells.map((c) => [c.getAttribute("align"), c.getAttribute("style")])).toEqual([
      ["right", null],
      ["right", null],
      [null, null],
    ]);
  });

  it("names a task list's boxes for a screen reader", () => {
    const { cz } = boot();
    const summary_html = '<ul><li><input checked="" disabled="" type="checkbox"> a</li><li><input disabled="" type="checkbox"> b</li></ul>';
    cz.render([{ id: "p1", title: "t", attachments: [], summary_html }]);
    const boxes = [...document.querySelectorAll(".cz-host-summary input")];
    expect(boxes.map((b) => b.getAttribute("aria-label"))).toEqual(["Done", "To do"]);
  });
});
