import { describe, expect, it, vi } from "vitest";
import { MAX_MESSAGE, fromHost, jsCall, parseBridgeMessage, parseSpot, safeJson } from "./bridge";

const SHA = "a".repeat(64);

describe("fromHost", () => {
  it("takes only messages carrying the host page's key, not an agent frame's", () => {
    const open = { type: "open", url: "https://go.dev" };
    expect(fromHost(JSON.stringify({ ...open, k: "s3cret" }), "s3cret")).toEqual(open);
    expect(fromHost(JSON.stringify(open), "s3cret")).toBeNull();
    expect(fromHost(JSON.stringify({ ...open, k: "guess" }), "s3cret")).toBeNull();
    expect(fromHost(JSON.stringify({ ...open, k: "" }), "")).toBeNull();
    expect(fromHost(JSON.stringify({ ...open, title: "s3cret" }), "s3cret")).toBeNull();
    expect(fromHost("not json", "s3cret")).toBeNull();
  });
  it("takes a message as long as the longest, and not one letter more", () => {
    const long = (letters: number) => {
      const bare = JSON.stringify({ type: "error", message: "m", pad: "", k: "s3cret" });
      return bare.replace('"pad":""', `"pad":"${"x".repeat(letters - bare.length)}"`);
    };
    expect(fromHost(long(64 * 1024), "s3cret")).toEqual({ type: "error", message: "m" });
    expect(fromHost(long(64 * 1024 + 1), "s3cret")).toBeNull();
  });
});

describe("parseBridgeMessage", () => {
  it("accepts the page's height as a whole number of points, and nothing else", () => {
    expect(parseBridgeMessage('{"type":"height","px":1200}')).toEqual({ type: "height", px: 1200 });
    expect(parseBridgeMessage('{"type":"height","px":-1}')).toBeNull();
    expect(parseBridgeMessage('{"type":"height","px":1.5}')).toBeNull();
    expect(parseBridgeMessage('{"type":"height","px":"9"}')).toBeNull();
    expect(parseBridgeMessage('{"type":"height","px":5000000}')).toBeNull();
  });
  it("takes a page move and a scroll from a paged post, and nothing that is not a page or a number", () => {
    expect(parseBridgeMessage('{"type":"page","postId":"p_1","page":"plan","part":"checks","depth":2,"evil":1}')).toEqual({
      type: "page",
      postId: "p_1",
      page: "plan",
      part: "checks",
      depth: 2,
      contents: false,
    });
    expect(parseBridgeMessage('{"type":"page","postId":"p_1","page":"plan","part":"","depth":0}')).toEqual({
      type: "page",
      postId: "p_1",
      page: "plan",
      depth: 0,
      contents: false,
    });
    expect(parseBridgeMessage('{"type":"page","postId":"p_1","page":"plan","depth":1,"contents":true}')).toMatchObject({ contents: true });
    for (const bad of ['"page":"../x","depth":0', '"page":"plan","depth":-1', '"page":"plan"', '"page":"plan","part":"a/b","depth":0'])
      expect(parseBridgeMessage(`{"type":"page","postId":"p_1",${bad}}`), bad).toBeNull();
    expect(parseBridgeMessage('{"type":"scrollBy","px":-120.4}')).toEqual({ type: "scrollBy", px: -120 });
    for (const bad of ['"x"', "null", "1e99"]) expect(parseBridgeMessage(`{"type":"scrollBy","px":${bad}}`), bad).toBeNull();
    expect(jsCall("pageBack", "p_1")).toBe('window.__cz&&window.__cz.pageBack("p_1");true;');
  });

  it("accepts full screen as on or off from the host page only", () => {
    const on = { type: "fullscreen", on: true };
    expect(parseBridgeMessage('{"type":"fullscreen","on":false,"evil":1}')).toEqual({ type: "fullscreen", on: false });
    for (const bad of ['"true"', "1", "null", "{}"]) expect(parseBridgeMessage(`{"type":"fullscreen","on":${bad}}`)).toBeNull();
    expect(parseBridgeMessage('{"type":"fullscreen"}')).toBeNull();
    expect(fromHost(JSON.stringify({ ...on, k: "s3cret" }), "s3cret")).toEqual(on);
    expect(fromHost(JSON.stringify(on), "s3cret")).toBeNull();
  });
  it("accepts each known message", () => {
    expect(parseBridgeMessage('{"type":"ready"}')).toEqual({ type: "ready" });
    expect(parseBridgeMessage(JSON.stringify({ type: "resolve", id: 3, sha256: SHA }))).toEqual({ type: "resolve", id: 3, sha256: SHA });
    expect(parseBridgeMessage(JSON.stringify({ type: "open", url: "https://go.dev" }))).toEqual({ type: "open", url: "https://go.dev" });
    expect(parseBridgeMessage(JSON.stringify({ type: "marker", id: "r_1" }))).toEqual({ type: "marker", id: "r_1" });
    const comment = { type: "comment", postId: "p_1", label: "Checks" };
    expect(parseBridgeMessage(JSON.stringify(comment))).toEqual(comment);
    const onPart = { ...comment, spot: { attachment: 0, block: "checks" } };
    expect(parseBridgeMessage(JSON.stringify({ ...onPart, more: 1 }))).toEqual(onPart);
    expect(parseBridgeMessage(JSON.stringify({ type: "spot", postId: "p_1", spot: null }))).toEqual({
      type: "spot",
      postId: "p_1",
      spot: null,
    });
    expect(
      parseBridgeMessage(
        JSON.stringify({ type: "spot", postId: "p_1", spot: { attachment: 0, block: "fix", line: 12, side: "new", quote: "x" } }),
      ),
    ).toEqual({
      type: "spot",
      postId: "p_1",
      spot: { attachment: 0, block: "fix", line: 12, side: "new", quote: "x" },
    });
    expect(parseBridgeMessage(JSON.stringify({ type: "error", message: "m" }))).toEqual({ type: "error", message: "m" });
  });
  it("takes a kept file's link as a file to open from the phone, and a plain part name", () => {
    expect(parseBridgeMessage(JSON.stringify({ type: "open", url: `cadenza-kept:${SHA}` }))).toEqual({ type: "openKept", sha256: SHA });
    expect(parseBridgeMessage(JSON.stringify({ type: "open", url: `cadenza-kept:${SHA}/../x` }))).toBeNull();
    expect(parseBridgeMessage(JSON.stringify({ type: "part", name: "chart" }))).toEqual({ type: "part", name: "chart" });
    expect(parseBridgeMessage(JSON.stringify({ type: "read", id: 3, sha256: SHA }))).toEqual({ type: "read", id: 3, sha256: SHA });
    expect(parseBridgeMessage(JSON.stringify({ type: "read", id: 3, sha256: "../library.json" }))).toBeNull();
    for (const type of ["saveFile", "sendFile"]) {
      expect(parseBridgeMessage(JSON.stringify({ type, id: 3, sha256: SHA, to: "/x" }))).toEqual({ type, id: 3, sha256: SHA });
      expect(parseBridgeMessage(JSON.stringify({ type, id: 3, sha256: "../library.json" }))).toBeNull();
      expect(parseBridgeMessage(JSON.stringify({ type, sha256: SHA }))).toBeNull();
    }
    for (const name of ["../x", "Chart", "", 3, "a".repeat(40)])
      expect(parseBridgeMessage(JSON.stringify({ type: "part", name }))).toBeNull();
  });

  it("drops extra fields", () => {
    expect(parseBridgeMessage(JSON.stringify({ type: "marker", id: "r_1", evil: "x" }))).toEqual({ type: "marker", id: "r_1" });
  });

  it("rejects unknown types, bad shapes, bad JSON and oversize messages", () => {
    for (const raw of [
      "not json",
      "[]",
      "null",
      '{"type":"eval","code":"x"}',
      JSON.stringify({ type: "resolve", id: -1, sha256: SHA }),
      JSON.stringify({ type: "resolve", id: 1, sha256: "../etc" }),
      JSON.stringify({ type: "resolve", id: 1.5, sha256: SHA }),
      JSON.stringify({ type: "open", url: "javascript:alert(1)" }),
      JSON.stringify({ type: "open", url: "intent://x" }),
      JSON.stringify({ type: "open", url: "cadenza://open" }),
      JSON.stringify({ type: "marker", id: "<script>" }),
      JSON.stringify({ type: "comment", postId: "p 1", label: "x" }),
      JSON.stringify({ type: "comment", postId: "p_1" }),
      JSON.stringify({ type: "comment", postId: "p_1", label: "x", spot: { attachment: -1 } }),
      JSON.stringify({ type: "spot", postId: "p 1", spot: null }),
      JSON.stringify({ type: "spot", postId: "p_1", spot: { attachment: "0" } }),
      JSON.stringify({ type: "error", message: 5 }),
      JSON.stringify({ type: "ready", pad: "x".repeat(MAX_MESSAGE) }),
    ]) {
      expect(parseBridgeMessage(raw), raw.slice(0, 60)).toBeNull();
    }
  });
});

describe("parseSpot", () => {
  it("accepts fractions, time and clips quotes", () => {
    expect(parseSpot({ attachment: 1, x: 0.5, y: 0.25, w: 0.1, h: 0.2 })).toEqual({ attachment: 1, x: 0.5, y: 0.25, w: 0.1, h: 0.2 });
    expect(parseSpot({ attachment: 0, time_ms: 1500 })).toEqual({ attachment: 0, time_ms: 1500 });
    expect(parseSpot({ attachment: 0, quote: "q".repeat(5000) })!.quote).toHaveLength(1000);
  });
  it("keeps the file of a line in a diff, and refuses one that is no name", () => {
    const spot = { attachment: 0, block: "diff", line: 1, side: "new", file: "web/index.ts", quote: "a" };
    expect(parseSpot(spot)).toEqual(spot);
    expect(parseSpot({ ...spot, file: 1 })).toBeNull();
  });
  it("rejects out-of-range values", () => {
    expect(parseSpot({ attachment: 0, x: 1.5 })).toBeNull();
    expect(parseSpot({ attachment: 0, line: 0 })).toBeNull();
    expect(parseSpot({ attachment: 0, side: "left" })).toBeNull();
    expect(parseSpot({ attachment: 0, time_ms: -1 })).toBeNull();
    expect(parseSpot({ attachment: 0, x: Number.NaN })).toBeNull();
    expect(parseSpot({})).toBeNull();
  });
});

describe("safeJson and jsCall", () => {
  it("escapes characters that could end a script or a line", () => {
    const s = safeJson({ t: "</script><b>&", l: "a\u2028b\u2029c" });
    expect(s).not.toMatch(/[<>&\u2028\u2029]/);
    expect(JSON.parse(s)).toEqual({ t: "</script><b>&", l: "a\u2028b\u2029c" });
  });
  it("builds guarded calls that evaluate to true", () => {
    expect(jsCall("resolved", 3, null)).toBe("window.__cz&&window.__cz.resolved(3,null);true;");
    expect(jsCall("cancelPick")).toBe("window.__cz&&window.__cz.cancelPick();true;");
    // Any heading can be a key, also one that means something in a literal.
    const comments = vi.fn<(c: { counts: Record<string, number> }) => void>();
    vi.stubGlobal("__cz", { comments });
    new Function("window", jsCall("comments", { counts: Object.fromEntries([["__proto__", 1]]) }))(globalThis);
    vi.unstubAllGlobals();
    expect(Object.entries(comments.mock.calls[0]![0].counts)).toEqual([["__proto__", 1]]);
    // Also words with quotes around such a name, or text that looks like one.
    const quoted = { '"__proto__': 1, '{"__proto__': 2, a: '{"__proto__":1}', b: ',"__proto__":' };
    const got: unknown[] = [];
    new Function("window", jsCall("comments", quoted))({ __cz: { comments: (x: unknown) => got.push(x) } });
    expect(got).toEqual([quoted]);
    const code = jsCall("render", [{ id: "p", title: "'); alert(1); ('" }]);
    // The argument is a JSON literal, so quotes in data can't break out.
    const calls: unknown[] = [];
    new Function("window", code)({ __cz: { render: (x: unknown) => calls.push(x) } });
    expect(calls).toEqual([[{ id: "p", title: "'); alert(1); ('" }]]);
  });
});

describe("questions in the page", () => {
  const parse = (m: object) => parseBridgeMessage(JSON.stringify(m));
  it("passes a tap, where a question is, and which have no part there", () => {
    const choose = { type: "question", id: "q_1", act: "choose", choice: 2 };
    expect(parse(choose)).toEqual(choose);
    expect(parse({ type: "question", id: "q_1", act: "send", choice: 2 })).toEqual({ type: "question", id: "q_1", act: "send" });
    expect(parse({ type: "where", id: "q_1", px: 40 })).toEqual({ type: "where", id: "q_1", px: 40 });
    expect(parse({ type: "unplaced", postId: "p_1", ids: ["q_1", 4] })).toEqual({ type: "unplaced", postId: "p_1", ids: ["q_1"] });
  });
  it("refuses an act it doesn't know, a choice that isn't a number and a bad id", () => {
    expect(parse({ type: "question", id: "q_1", act: "approve" })).toBeNull();
    expect(parse({ type: "question", id: "q_1", act: "choose", choice: "2" })).toBeNull();
    expect(parse({ type: "question", id: "q 1", act: "send" })).toBeNull();
    expect(parse({ type: "where", id: "q_1", px: -1 })).toBeNull();
    const list = [{ id: "q_1", top: 40, bottom: 90 }];
    expect(parse({ type: "places", list: [...list, { id: "q 2", top: 1, bottom: 2 }, { id: "q_3", top: -1, bottom: 2 }, null] })).toEqual({
      type: "places",
      list,
    });
    expect(parse({ type: "places", list: "q_1" })).toBeNull();
    expect(parse({ type: "unplaced", postId: "p_1", ids: "q_1" })).toBeNull();
  });
});

it("hears that a file's link has to be a new one, and only of a link", () => {
  const sha256 = "a".repeat(64);
  const read = (m: object) => parseBridgeMessage(JSON.stringify({ id: 1, sha256, ...m }));
  expect(read({ type: "resolve" })).toEqual({ type: "resolve", id: 1, sha256 });
  expect(read({ type: "resolve", again: true })).toEqual({ type: "resolve", id: 1, sha256, again: true });
  expect(read({ type: "resolve", again: "yes" })).toEqual({ type: "resolve", id: 1, sha256 });
  expect(read({ type: "read", again: true })).toEqual({ type: "read", id: 1, sha256 });
});
