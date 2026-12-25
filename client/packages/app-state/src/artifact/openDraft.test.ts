import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, createClient } from "@cadenza/app-transport";
import { DraftHold } from "./drafts.ts";
import { openDraft } from "./openDraft.ts";

const TEXT = { text: { title: "Plan", body: "one", files: [] } };
const offline = () => new ApiError("offline", "Can't reach the Cadenza server.", 0);

function setup(answers: (() => Promise<typeof TEXT>)[]) {
  const open = vi.fn(() => (answers.shift() ?? (() => Promise.resolve(TEXT)))());
  const onOpen = vi.fn();
  const onError = vi.fn();
  return { open, onOpen, onError, stop: openDraft({ open }, "d1", onOpen, onError) };
}

describe("openDraft", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  it("tries again until the connection is back, then stops", async () => {
    const s = setup([() => Promise.reject(offline()), () => Promise.reject(new ApiError("http", "The server answered 502", 502))]);
    await vi.advanceTimersByTimeAsync(0);
    expect(s.onError).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(2000);
    expect(s.onError).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(4000);
    expect(s.onOpen).toHaveBeenCalledWith(TEXT);
    await vi.advanceTimersByTimeAsync(120_000);
    expect(s.open).toHaveBeenCalledTimes(3);
  });

  it("tries again when the connection drops in the middle of the answer", async () => {
    const cut = new ReadableStream({ start: (c) => c.error(new TypeError("terminated")) });
    const draft = { id: "d1", title: "Plan", body: "one", files: [], revision: 1 };
    const fetch = vi
      .fn()
      .mockResolvedValueOnce(new Response(cut))
      .mockResolvedValueOnce(new Response(JSON.stringify(draft)));
    const onOpen = vi.fn();
    const onError = vi.fn();
    openDraft(new DraftHold(createClient({ fetch })), "d1", onOpen, onError);
    await vi.advanceTimersByTimeAsync(0);
    expect(onError).toHaveBeenCalledWith(expect.objectContaining({ offline: true }));
    await vi.advanceTimersByTimeAsync(2000);
    expect(onOpen).toHaveBeenCalledWith(TEXT);
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it("does not repeat what the server refused", async () => {
    const s = setup([() => Promise.reject(new ApiError("not_found", "gone", 404))]);
    await vi.advanceTimersByTimeAsync(120_000);
    expect(s.onError).toHaveBeenCalledTimes(1);
    expect(s.open).toHaveBeenCalledTimes(1);
  });

  it("asks and says nothing more once stopped", async () => {
    const waiting = setup([() => Promise.reject(offline())]);
    await vi.advanceTimersByTimeAsync(0);
    waiting.stop();
    await vi.advanceTimersByTimeAsync(120_000);
    expect(waiting.open).toHaveBeenCalledTimes(1);
    const early = setup([]);
    early.stop();
    await vi.advanceTimersByTimeAsync(0);
    expect(early.onOpen).not.toHaveBeenCalled();
  });
});
