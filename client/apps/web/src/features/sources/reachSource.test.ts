import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { reachSource } from "./reachSource.ts";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

it.each([
  ["never answers", () => new Promise<Response>(() => undefined)],
  ["stops in the middle of its answer", async () => new Response(new ReadableStream())],
])("says it can't reach an address that %s, so Add a source doesn't stay on Checking", async (_, fetch) => {
  const got = vi.fn();
  void reachSource(fetch as typeof globalThis.fetch, "https://never.example.com").then(got);
  await vi.advanceTimersByTimeAsync(30_000);
  expect(got).toHaveBeenCalledWith({ error: expect.stringContaining("Can't reach never.example.com") });
});

it("tells another web page from a Cadenza server", async () => {
  const page = (async () => new Response("<p>hello</p>")) as typeof fetch;
  expect(await reachSource(page, "https://web.example.com")).toEqual({ error: "web.example.com isn't a Cadenza server." });
});
