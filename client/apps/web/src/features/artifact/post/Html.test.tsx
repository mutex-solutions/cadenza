import { expect, it } from "vitest";
import { safeHtml } from "./Html.tsx";

it("adds no empty line under a picture of the post on a line of its own", () => {
  const html =
    '<p>a<br>\n<img src="cadenza-file:x" alt=""><br>\nb<br>\n<img src="cadenza-file:y" alt=""> c<br>\nd<img src="z.png" alt=""><br>\ne</p>';
  expect(safeHtml(html).replace(/<img[^>]*>/g, "IMG")).toBe("<p>a<br>\nIMG\nb<br>\nIMG c<br>\ndIMG<br>\ne</p>");
});

it("reads an address as the browser does, which passes over control characters", () => {
  for (const href of ["java&#9;script:x()", "java&#10;script:x()", "&#1;javascript:x()", "/&#9;/other.test/x", "/\\other.test/x"])
    expect(safeHtml(`<a href="${href}">a</a>`), href).not.toContain("href");
  expect(safeHtml('<img src="da&#9;ta:text/html,x" alt="">')).not.toContain("src");
  for (const href of ["https://ok.test/a b", "mailto:a@ok.test", "notes/plan.md", "#top", " https://ok.test/ "])
    expect(safeHtml(`<a href="${href}">a</a>`), href).toContain(`href="${href}"`);
});
