import { expect, it } from "vitest";
import { linkCases } from "@cadenza/app-state/test/links";
import { markdownTemplate } from "./markdown.ts";

// The phone's page has the same test.
it.each(linkCases)("keeps $address as a link: $link, as a picture: $picture", ({ address, link, picture }) => {
  const [a, img] = [document.createElement("a"), document.createElement("img")];
  a.setAttribute("href", address);
  a.textContent = "here";
  img.setAttribute("src", address);
  const kept = markdownTemplate(document, a.outerHTML + img.outerHTML).content;
  expect(kept.querySelector("a")?.textContent).toBe("here");
  expect(kept.querySelector("a")?.getAttribute("href")).toBe(link ? address : null);
  expect(kept.querySelector("img")?.getAttribute("src")).toBe(picture ? address : null);
});
