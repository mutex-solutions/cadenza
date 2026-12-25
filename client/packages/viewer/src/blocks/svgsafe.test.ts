import { describe, expect, it } from "vitest";
import { stripExternal } from "./svgsafe.ts";

const SVG = "http://www.w3.org/2000/svg";

describe("stripExternal", () => {
  it("drops external images and links and keeps data: and fragment references", () => {
    const el = document.createElement("div");
    el.innerHTML = `<svg xmlns="${SVG}"><foreignObject><div><img src="https://evil.test/pixel.png"><img src="data:image/png;base64,AA=="><span style="background:url(https://evil.test/b)">x</span></div></foreignObject><image href="https://evil.test/i.png"></image><a href="https://evil.test/">t</a><use href="#g"></use></svg>`;
    stripExternal(el);
    const html = el.innerHTML;
    expect(html).not.toContain("evil.test");
    expect(html).toContain("data:image/png");
    expect(html).toContain('href="#g"');
    expect(el.querySelectorAll("img")).toHaveLength(1);
    expect(el.querySelector("a")?.textContent).toBe("t");
  });

  it("drops imports and external urls from style sheets", () => {
    const el = document.createElement("div");
    const style = document.createElementNS(SVG, "style");
    style.textContent = "@import url(https://x.test/a.css); .a{fill:url(#g)} .b{background:url(https://x.test/b.png)}";
    el.appendChild(style);
    stripExternal(el);
    expect(style.textContent).not.toContain("x.test");
    expect(style.textContent).toContain("url(#g)");
  });
});
