import { describe, expect, it } from "vitest";
import { EMPTY_PAGE, isEmptyPage } from "./hostFrames";

const comma = EMPTY_PAGE.indexOf(",") + 1;
const HEAD = EMPTY_PAGE.slice(0, comma);
const BODY = EMPTY_PAGE.slice(comma);
const escapes = (change: (e: string) => string) => HEAD + BODY.replace(/%[0-9a-f]{2}/gi, change);
const plain = decodeURIComponent(BODY);
const everyLetter = [...new TextEncoder().encode(plain)].map((b) => `%${b.toString(16).padStart(2, "0")}`).join("");

const SPELLINGS: Record<string, string> = {
  "as the app writes it": EMPTY_PAGE,
  "escapes in capitals": escapes((e) => e.toUpperCase()),
  "escapes in small letters": escapes((e) => e.toLowerCase()),
  "nothing escaped": HEAD + plain,
  "only spaces and quotes escaped": HEAD + plain.replace(/[ "]/g, encodeURIComponent),
  "as encodeURI writes it": HEAD + encodeURI(plain),
  "as encodeURIComponent writes it": HEAD + encodeURIComponent(plain),
  "every letter escaped": HEAD + everyLetter,
  "a head in capitals": HEAD.replace("data", "DATA").replace("utf-8", "UTF-8") + BODY,
};

describe("isEmptyPage", () => {
  it.each(Object.entries(SPELLINGS))("knows its address with %s, and a place in it", (_, url) => {
    for (const place of ["", "#", "#tab", "#a%zz", "#a#b", "#two\nlines"]) expect([place, isEmptyPage(url + place)]).toEqual([place, true]);
  });

  it.each(Object.entries(SPELLINGS))("refuses what is nearly it, with %s", (_, url) => {
    const near = {
      "a letter more": `${url}x`,
      "a space more": `${url}%20`,
      "a query": `${url}?x`,
      "a script more": `${url}%3Cscript%3Ealert(1)%3C/script%3E`,
      "a letter less": url.slice(0, -1),
      "something before": url.replace(",", ",x"),
      "another head": url.replace(/;/, ";base64;"),
      "no letters named": url.replace(/;charset=utf-8/i, ""),
      "another kind": url.replace("text/html", "text/xml"),
      "another scheme": url.replace(/^data/i, "blob"),
      "a space before": ` ${url}`,
      "an escaped comma": url.replace(",", "%2C"),
      "a place that is part of the page": url.replace(/(title)/, "%23$1"),
      "a broken escape": `${url}%zz`,
      "half a letter": `${url}%c3`,
      "another word in it": url.replace(/Page/, "page"),
    };
    // Where every letter is escaped, a few of these change nothing.
    for (const [name, other] of Object.entries(near)) if (other !== url) expect([name, isEmptyPage(other)]).toEqual([name, false]);
  });

  it("refuses one escaped twice, and addresses that are no page", () => {
    expect(isEmptyPage(HEAD + encodeURIComponent(BODY))).toBe(false);
    for (const url of [
      "",
      "data:",
      "data:text/html,x",
      HEAD,
      "about:blank",
      "https://cadenza.test/",
      `https://cadenza.test/?${EMPTY_PAGE}`,
    ])
      expect([url, isEmptyPage(url)]).toEqual([url, false]);
  });
});
