import { expect, it } from "vitest";
import { markdownTemplate } from "./markdown.ts";

it.each(["java\tscript:run()", "\u0001javascript:run()", "\u0001 \u001fjavascript:run()"])(
  "reads the kind of a link's address as a browser does: %j",
  (href) => {
    const a = document.createElement("a");
    a.setAttribute("href", href);
    a.textContent = "here";
    const kept = markdownTemplate(document, a.outerHTML).content.querySelector("a");
    expect(kept?.textContent).toBe("here");
    expect(kept?.hasAttribute("href")).toBe(false);
  },
);

it("keeps a web address with a space before it", () => {
  const kept = markdownTemplate(document, '<a href=" https://example.test/a">here</a>').content.querySelector("a");
  expect(kept?.getAttribute("href")).toBe(" https://example.test/a");
});
