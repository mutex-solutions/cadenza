import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "./client.ts";
import { createClient } from "./everyCall.ts";
import { fakeFetch } from "./test/fakes.ts";
import { withTimeLimit } from "./timeLimit.ts";
import { uploadFiles } from "./upload.ts";

/** A request that never answers; it notes whether it was told to stop. */
function hanging() {
  const signals: AbortSignal[] = [];
  const fetch = ((_: unknown, init?: RequestInit) => {
    if (init?.signal) signals.push(init.signal);
    return new Promise<Response>(() => undefined);
  }) as typeof globalThis.fetch;
  return { fetch, signals };
}

/** What a promise came to so far. */
function watch(p: Promise<unknown>) {
  const seen: { value?: unknown; error?: unknown } = {};
  p.then(
    (v) => (seen.value = v),
    (e: unknown) => (seen.error = e),
  );
  return seen;
}

describe("a time limit", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  it("fails a read that hangs as offline after 30 s, and stops it", async () => {
    const h = hanging();
    const seen = watch(createClient({ fetch: h.fetch }).call("threads"));
    await vi.advanceTimersByTimeAsync(29_000);
    expect(seen.error).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1000);
    expect(seen.error).toBeInstanceOf(ApiError);
    expect((seen.error as ApiError).offline).toBe(true);
    expect(h.signals[0]!.aborted).toBe(true);
  });

  it("covers an answer that stops half way", async () => {
    const half = () => new ReadableStream({ start: (c) => c.enqueue(new Uint8Array([123])) });
    const fetch = (async () => new Response(half())) as typeof globalThis.fetch;
    const seen = watch(createClient({ fetch }).call("threads"));
    await vi.advanceTimersByTimeAsync(30_000);
    expect((seen.error as ApiError).offline).toBe(true);
  });

  it("gives a change a minute, and one that waits for another server ten", async () => {
    const h = hanging();
    const c = createClient({ fetch: h.fetch, token: () => "t" });
    const change = watch(c.call("star", { params: { id: "t1" } }));
    const publish = watch(c.call("copy-update", { params: { id: "c1" } }));
    await vi.advanceTimersByTimeAsync(59_000);
    expect(change.error).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1000);
    expect((change.error as ApiError).offline).toBe(true);
    await vi.advanceTimersByTimeAsync(8 * 60_000);
    expect(publish.error).toBeUndefined();
    await vi.advanceTimersByTimeAsync(60_000);
    expect((publish.error as ApiError).offline).toBe(true);
  });

  it("says that a change without an answer may have gone through, not a read or a sign-in", async () => {
    const c = createClient({ fetch: hanging().fetch, token: () => "t" });
    const change = watch(c.call("star", { params: { id: "t1" } }));
    const read = watch(c.call("threads"));
    const signIn = watch(c.call("login", { body: { password: "p" } } as never));
    await vi.advanceTimersByTimeAsync(60_000);
    expect(change.error).toMatchObject({ offline: true, message: expect.stringContaining("may have gone through") });
    expect(read.error).toMatchObject({ offline: true, message: expect.stringContaining("Can't reach") });
    expect(signIn.error).toMatchObject({ offline: true, message: expect.stringContaining("Can't reach") });
  });

  it("lets an account file take as long as it takes", async () => {
    const h = hanging();
    const seen = watch(createClient({ fetch: h.fetch, token: () => "t" }).send("account-import", new Blob(["zip"]), "application/zip"));
    await vi.advanceTimersByTimeAsync(60 * 60_000);
    expect(seen).toEqual({});
  });

  it("gives an upload nobody can follow as long as the server would at most", async () => {
    const sha = (n: string) => ({ sha256: n, method: "PUT", url: `https://files.test/${n}`, headers: {} });
    const stored = (async (...a: Parameters<typeof globalThis.fetch>) => {
      const { files } = JSON.parse(String(a[1]?.body)) as { files: { sha256: string }[] };
      return new Response(JSON.stringify({ uploads: files.map((f) => sha(f.sha256)) }));
    }) as typeof globalThis.fetch;
    const h = hanging();
    let asked = () => {};
    const put = new Promise<void>((done) => (asked = done));
    const fetch = ((i: RequestInfo | URL, init?: RequestInit) => {
      asked();
      return h.fetch(i, init);
    }) as typeof globalThis.fetch;
    const item = { data: new Blob([new Uint8Array(960_000)]), name: "a.bin", type: "application/octet-stream" };
    const seen = watch(uploadFiles(createClient({ fetch: stored }), [item], { fetch }));
    await put;
    await vi.advanceTimersByTimeAsync(599_000);
    expect(seen.error).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1000);
    expect((seen.error as ApiError).offline).toBe(true);
  });

  it("leaves no timer behind once the answer is here", async () => {
    const f = fakeFetch({ "GET /api/v1/threads": () => ({ body: { threads: [] } }) });
    await createClient({ fetch: f.fetch }).call("threads");
    expect(vi.getTimerCount()).toBe(0);
  });

  it("still stops when the caller says so, before or during the call", async () => {
    const stops = (signal: AbortSignal) =>
      new Promise((_, reject) => {
        const stop = () => reject(new DOMException("Aborted", "AbortError"));
        if (signal.aborted) stop();
        signal.addEventListener("abort", stop);
      });
    const during = new AbortController();
    const seenDuring = watch(withTimeLimit(1000, stops, during.signal));
    during.abort();
    const seenBefore = watch(withTimeLimit(1000, stops, AbortSignal.abort()));
    await vi.advanceTimersByTimeAsync(0);
    expect((seenDuring.error as Error).name).toBe("AbortError");
    expect((seenBefore.error as Error).name).toBe("AbortError");
  });
});
