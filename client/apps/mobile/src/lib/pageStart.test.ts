import { describe, expect, it, vi } from "vitest";
import { arriving } from "../test/arriving";
import { pageStart } from "./pageStart";

const PAGE = "https://a.example/p/x";
const own = (url: string) => url.startsWith("https://a.example/");

describe("the start of a page", () => {
  it("is the whole of a short one, asked for once and without cookies", async () => {
    const fetch = vi.fn(async () => new Response("<title>A</title>"));
    expect(await pageStart(PAGE, own, fetch, 100)).toBe("<title>A</title>");
    expect(fetch.mock.calls).toEqual([[PAGE, { credentials: "omit", redirect: "manual", signal: expect.anything() as unknown }]]);
  });

  it("ends one that goes on and on", async () => {
    const { res, piece } = arriving();
    let signal: AbortSignal | null | undefined;
    const start = pageStart(PAGE, own, async (_, init) => ((signal = init?.signal), res), 25);
    await vi.waitFor(() => {
      piece("x".repeat(10));
      expect(signal?.aborted).toBe(true);
    });
    expect(await start).toBe("x".repeat(25));
  });

  it("is read from where the page is sent on to, and from nowhere ok doesn't take", async () => {
    const asked: string[] = [];
    let to = "https://a.example/p/y";
    const fetch: typeof globalThis.fetch = async (at) => {
      asked.push(String(at));
      return at === PAGE ? new Response(null, { status: 302, headers: { location: to } }) : new Response("page");
    };
    expect(await pageStart(PAGE, own, fetch)).toBe("page");
    to = "http://127.0.0.1:8081/x";
    expect(await pageStart(PAGE, own, fetch)).toBe("");
    expect(asked).toEqual([PAGE, "https://a.example/p/y", PAGE]);
  });

  it("is empty for an error page and for no answer", async () => {
    expect(await pageStart(PAGE, own, async () => new Response("<title>No</title>", { status: 404 }))).toBe("");
    expect(await pageStart(PAGE, own, async () => Promise.reject(new Error("offline")))).toBe("");
  });

  it("is empty for an answer that takes too long", async () => {
    vi.useFakeTimers();
    try {
      const start = pageStart(PAGE, own, () => new Promise(() => undefined));
      await vi.advanceTimersByTimeAsync(30_000);
      expect(await start).toBe("");
    } finally {
      vi.useRealTimers();
    }
  });
});
