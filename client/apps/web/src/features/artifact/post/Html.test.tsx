import { expect, it } from "vitest";
import { safeHtml } from "./Html.tsx";

it("adds no empty line under a picture of the post on a line of its own", () => {
  const html =
    '<p>a<br>\n<img src="cadenza-file:x" alt=""><br>\nb<br>\n<img src="cadenza-file:y" alt=""> c<br>\nd<img src="z.png" alt=""><br>\ne</p>';
  expect(safeHtml(html).replace(/<img[^>]*>/g, "IMG")).toBe("<p>a<br>\nIMG\nb<br>\nIMG c<br>\ndIMG<br>\ne</p>");
});
