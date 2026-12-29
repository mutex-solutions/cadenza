import { afterEach, describe, expect, it, vi } from "vitest";
import { sizeAt } from "./size";

const FILE = "https://files.test/a";
const own = (url: string) => url.startsWith("https://files.test/");

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

/** The web: the answer at each address, and what was asked. */
function web(answers: Record<string, Response | Error>) {
  const asked: string[] = [];
  const seen: { init?: RequestInit } = {};
  vi.stubGlobal("fetch", async (at: string, init?: RequestInit) => {
    asked.push(at);
    seen.init = init;
    const answer = answers[at];
    if (answer instanceof Response) return answer;
    throw answer ?? new Error("offline");
  });
  return { asked, seen };
}
const answer = (status: number, headers: Record<string, string> = {}) => new Response(null, { status, headers });

describe("asking a file's size", () => {
  it("asks for the first byte and reads the whole size from the answer, then stops", async () => {
    const { asked, seen } = web({ [FILE]: answer(206, { "Content-Range": "bytes 0-0/524288000", "Content-Length": "1" }) });
    expect(await sizeAt(FILE, own)).toBe(524288000);
    expect(asked).toEqual([FILE]);
    expect(seen.init).toMatchObject({ headers: { Range: "bytes=0-0" }, redirect: "manual" });
    expect(seen.init?.signal?.aborted).toBe(true);
  });

  it("reads the size of a server that ignores the range, and takes no more of the file than its start", async () => {
    const { seen } = web({ [FILE]: answer(200, { "Content-Length": "42" }) });
    expect(await sizeAt(FILE, own)).toBe(42);
    expect(seen.init?.signal?.aborted).toBe(true);
  });

  it("asks where the file is sent on to, and nowhere that isn't the source's", async () => {
    const near = web({ [FILE]: answer(302, { location: "/b" }), "https://files.test/b": answer(200, { "Content-Length": "7" }) });
    expect(await sizeAt(FILE, own)).toBe(7);
    expect(near.asked).toEqual([FILE, "https://files.test/b"]);
    const away = "http://127.0.0.1:9000/x";
    const far = web({ [FILE]: answer(302, { location: away }), [away]: answer(200, { "Content-Length": "7" }) });
    expect(await sizeAt(FILE, own)).toBeUndefined();
    expect(far.asked).toEqual([FILE]);
  });

  it.each([
    ["a range with no total", answer(206, { "Content-Range": "bytes 0-0/*" })],
    ["no length", answer(200)],
    ["a length that is not a number", answer(200, { "Content-Length": "many" })],
    ["a refusal", answer(403, { "Content-Length": "120" })],
    ["no answer", new Error("offline")],
  ])("knows nothing from %s", async (_name, given) => {
    web({ [FILE]: given });
    expect(await sizeAt(FILE, own)).toBeUndefined();
  });

  it("knows nothing from an answer that takes too long", async () => {
    vi.useFakeTimers();
    vi.stubGlobal("fetch", () => new Promise(() => undefined));
    const size = sizeAt(FILE, own);
    await vi.advanceTimersByTimeAsync(15_000);
    expect(await size).toBeUndefined();
  });
});
