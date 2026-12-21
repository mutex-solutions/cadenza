import { describe, expect, it } from "vitest";
import type { PostView } from "@cadenza/app-transport/api";
import { safeHtml } from "./Html.tsx";
import { markersFor } from "./PostCard.tsx";
import { describeSpot } from "./spot.ts";

describe("spots and markers", () => {
  const post = {
    id: "p",
    seq: 1,
    title: "x",
    created_at: 0,
    attachments: [
      {
        index: 0,
        template: "bug-fix",
        data: {
          slots: [
            { name: "fix", label: "Fix" },
            { name: "demo", label: "Demo" },
          ],
        },
      },
      { index: 1, file: { sha256: "a", size: 1, type: "image/webp", name: "shot.webp" } },
    ],
  } as PostView;
  it("describes spots in plain words", () => {
    expect(describeSpot({ attachment: 0, block: "fix", line: 12, side: "old" }, post)).toBe("line 12 (old) of Fix");
    expect(describeSpot({ attachment: 0, block: "demo", time_ms: 12_000 }, post)).toBe("0:12 in Demo");
    expect(describeSpot({ attachment: 1, x: 0.25, y: 0.5 }, post)).toBe("spot at 25% across, 50% down in shot.webp");
    expect(describeSpot({ attachment: 1, x: 0.25, y: 0.5, w: 0.1, h: 0.1 }, post)).toBe("area at 25% across, 50% down in shot.webp");
    expect(describeSpot({ attachment: 0, block: "other", quote: "a".repeat(50) })).toBe(`“${"a".repeat(40)}…” in other`);
    expect(describeSpot({ attachment: 3 })).toBe("attachment 4");
  });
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
  it("opens markdown links in a new tab without the opener", () => {
    expect(safeHtml('<p><a href="https://x">x</a></p>')).toBe('<p><a href="https://x" target="_blank" rel="noopener noreferrer">x</a></p>');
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
    expect(out).toContain('<input type="checkbox" checked="" disabled="">');
    expect(out).toContain('<td align="right">1</td>');
    expect(out).toContain('<code class="language-go">x</code><code>y</code>');
  });
});
