import { describe, expect, it } from "vitest";
import { safeHtml } from "./Html.tsx";
import { markersFor } from "./PostCard.tsx";

describe("markers and Markdown", () => {
  it("numbers pinned comments in order", () => {
    const base = { thread: "t", created_at: 0, delivered: false };
    const m = markersFor([
      { ...base, id: "a", kind: "note" },
      { ...base, id: "b", kind: "comment", spot: { attachment: 0 } },
      { ...base, id: "c", kind: "comment", spot: { attachment: 1 } },
    ]);
    expect(m.map((x) => [x.id, x.label])).toEqual([
      ["b", "1"],
      ["c", "2"],
    ]);
  });
  it("numbers a request for changes that names a part", () => {
    const base = { thread: "t", created_at: 0, delivered: false, spot: { attachment: 0 } };
    const m = markersFor([
      { ...base, id: "a", kind: "comment" },
      { ...base, id: "b", kind: "answer", question: "q", verdict: "request_changes" },
    ]);
    expect(m.map((x) => [x.id, x.label])).toEqual([
      ["a", "1"],
      ["b", "2"],
    ]);
  });
  it("opens markdown links in a new tab without the opener", () => {
    expect(safeHtml('<p><a href="https://x">x</a></p>')).toBe('<p><a href="https://x" target="_blank" rel="noopener noreferrer">x</a></p>');
  });

  it("keeps the side a table's author put a column on", () => {
    expect(safeHtml('<table><tbody><tr><td style="text-align:right">1</td><td style="color:red">2</td></tr></tbody></table>')).toBe(
      '<table><tbody><tr><td align="right">1</td><td>2</td></tr></tbody></table>',
    );
  });

  it("names a task list's boxes, which can't be named in Markdown", () => {
    const root = document.createElement("div");
    root.innerHTML = safeHtml(
      '<ul><li><input checked="" disabled="" type="checkbox"> a</li><li><input disabled="" type="checkbox"> b</li></ul>',
    );
    root.lang = "vi";
    expect([...root.querySelectorAll("input")].map((box) => box.closest("[lang]")?.getAttribute("lang"))).toEqual(["en", "en"]);
    expect([...root.querySelectorAll("input")].map((i) => i.getAttribute("aria-label"))).toEqual(["Done", "To do"]);
  });

  it("keeps only what Markdown makes, whatever another server sends", () => {
    const out = safeHtml(
      '<p onclick="x()" style="position:fixed">hi <b>bold</b></p><script>alert(1)</script><style>*{}</style>' +
        '<form action="https://evil"><input type="password" name="p"><button>Sign in</button></form>' +
        '<a href="javascript:alert(1)">j</a><a href="//evil.example/x">p</a><img src="https://x/i.png" onerror="x()">' +
        '<img src="cadenza-file:abc"><img src="data:text/html,x"><iframe src="https://evil"></iframe>' +
        '<code class="language-go">x</code><code class="cz-btn">y</code><ul><li><input type="checkbox" checked disabled> done</li></ul><table><tr><td align="right">1</td></tr></table>',
    );
    for (const bad of [
      "onclick",
      "style",
      "<script",
      "alert(1)</",
      "<form",
      "password",
      "<button",
      "javascript:",
      "//evil",
      "onerror",
      "data:text",
      "<iframe",
    ])
      expect(out).not.toContain(bad);
    expect(out).toContain("<p>hi bold</p>");
    expect(out).toContain('<img src="https://x/i.png">');
    expect(out).not.toContain('src="cadenza-file:');
    expect(out).toContain('<img data-file="cadenza-file:abc">');
    expect(out).toContain('<input type="checkbox" checked="" disabled="" lang="en" aria-label="Done">');
    expect(out).toContain('<td align="right">1</td>');
    expect(out).toContain('<code class="language-go">x</code><code>y</code>');
  });
});
