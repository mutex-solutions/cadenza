import { describe, expect, it } from "vitest";
import { looksLikeLink, parseAppLink, webUrl, type LinkTarget } from "./appLink.ts";
import { openInAppUrl, parseLink } from "./pastedLink.ts";

const O = "https://cadenza.mutex.solutions";

describe("parseAppLink", () => {
  it.each<[string, LinkTarget | null]>([
    [`${O}/a/abc123XYZ`, { kind: "artifact", origin: O, id: "abc123XYZ" }],
    [` ${O}/a/abc123XYZ/ `, { kind: "artifact", origin: O, id: "abc123XYZ" }],
    ["http://192.168.1.5:8080/t/t_1234", { kind: "artifact", origin: "http://192.168.1.5:8080", id: "t_1234" }],
    [`${O}/p/pub-0001`, { kind: "public", origin: O, id: "pub-0001" }],
    [`${O}/s/shr_0001?x=1`, { kind: "shared", origin: O, id: "shr_0001" }],
    [`${O}/app/signin?code=c1&state=s1`, { kind: "signin", code: "c1", state: "s1" }],
    ["cadenza://signin?code=c1&state=s1", { kind: "signin", code: "c1", state: "s1" }],
    [openInAppUrl(`${O}/a/abcd`), { kind: "artifact", origin: O, id: "abcd" }],
    [
      `cadenza://a/abcd?origin=${encodeURIComponent("https://home.lan:8443")}`,
      { kind: "artifact", origin: "https://home.lan:8443", id: "abcd" },
    ],
    [`cadenza://p/abcd?origin=${encodeURIComponent(O)}`, { kind: "public", origin: O, id: "abcd" }],
    // a version and a page of it, and the page of a copy
    [
      `${O}/a/abcd?post=p_1&page=plan&part=risks`,
      { kind: "artifact", origin: O, id: "abcd", post: "p_1", place: { page: "plan", part: "risks" } },
    ],
    [openInAppUrl(`${O}/a/abcd?post=p_1&page=plan`), { kind: "artifact", origin: O, id: "abcd", post: "p_1", place: { page: "plan" } }],
    [`${O}/a/abcd?post=no%20id&page=NO`, { kind: "artifact", origin: O, id: "abcd" }],
    [`${O}/p/abcd#plan/risks`, { kind: "public", origin: O, id: "abcd", place: { page: "plan", part: "risks" } }],
    [`${O}/s/abcd#plan`, { kind: "shared", origin: O, id: "abcd", place: { page: "plan" } }],
    // a link to somebody's artifact itself
    [`${O}/l/tok_12345`, { kind: "door", origin: O, token: "tok_12345" }],
    [openInAppUrl(`${O}/l/tok_12345`), { kind: "door", origin: O, token: "tok_12345" }],
    [`${O}/l/tok_12345/x`, null],
    [`${O}/l/accept!`, null],
    // not links Cadenza opens
    ["cadenza://signin?code=c1", null],
    [`${O}/a/abc`, null],
    [`${O}/a/abc!def`, null],
    [`${O}/a/abcd/extra`, null],
    [`${O}/settings`, null],
    [`${O}/`, null],
    ["ftp://x/a/abcd", null],
    ["cadenza://a/abcd", null],
    [`cadenza://a/abcd?origin=${encodeURIComponent("javascript:alert(1)")}`, null],
    ["cadenza://open?url=nonsense", null],
    ["check the build", null],
    ["", null],
  ])("%s", (text, want) => {
    expect(parseAppLink(text)).toEqual(want);
  });
});

describe("webUrl and openInAppUrl", () => {
  it.each([
    [{ kind: "artifact", origin: O, id: "abcd" } as const, `${O}/a/abcd`],
    [{ kind: "public", origin: O, id: "abcd" } as const, `${O}/p/abcd`],
    [{ kind: "shared", origin: O, id: "abcd" } as const, `${O}/s/abcd`],
    [
      { kind: "artifact", origin: O, id: "abcd", post: "p_1", place: { page: "plan", part: "risks" } } as const,
      `${O}/a/abcd?post=p_1&page=plan&part=risks`,
    ],
    [{ kind: "public", origin: O, id: "abcd", place: { page: "plan", part: "risks" } } as const, `${O}/p/abcd#plan/risks`],
  ])("%o → %s", (t, url) => {
    expect(webUrl(t)).toBe(url);
    expect(parseAppLink(openInAppUrl(url))).toEqual(t);
  });
});

describe("looksLikeLink", () => {
  it.each([
    ["https://x.y/a/abcd", true],
    [" HTTP://x", true],
    ["cadenza://open", true],
    ["checkout", false],
    ["www.example.com", false],
  ])("%s → %s", (text, want) => {
    expect(looksLikeLink(text)).toBe(want);
  });
});

it("takes no word every object knows for an id or a kind of link", () => {
  for (const word of ["constructor", "__proto__", "toString", "hasOwnProperty"]) {
    expect(parseAppLink(`https://cz.test/a/${word}`), word).toBeNull();
    expect(parseAppLink(`cadenza://a/${word}?origin=https://cz.test`), word).toBeNull();
    expect(parseAppLink(`https://cz.test/${word}/a_12345`), word).toBeNull();
    expect(parseLink(`https://cz.test/a/${word}`), word).toBeNull();
    expect(parseLink(`https://cz.test/${word}/a_12345`), word).toBeNull();
  }
});
