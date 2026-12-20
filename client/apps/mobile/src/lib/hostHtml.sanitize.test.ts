// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { buildHostHtml } from "./hostHtml";

/** Runs the host page's bridge in this DOM and returns window.__cz with what the page sent. */
function boot() {
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k" });
  const script = /<script>([\s\S]*?)<\/script>/.exec(html.slice(html.indexOf("window.__cz") - 4000))?.[1] ?? "";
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
});
