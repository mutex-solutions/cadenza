import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderAttachment } from "./core.ts";
import { fetchText } from "./read-text.ts";
import { ref } from "./test/fixtures.ts";
import { installIO, options } from "./test/setup.ts";

beforeEach(() => installIO(true));
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

/** Draws a file whose link never answers; the read's signal, once it was asked for. */
async function hanging(name: string, type: string, size: number) {
  vi.useFakeTimers();
  const signals: (AbortSignal | undefined)[] = [];
  const never = (_: string, signal?: AbortSignal) => {
    signals.push(signal);
    return new Promise<string>(() => undefined);
  };
  const el = renderAttachment({ index: 0, file: { ...ref(name, type), size } }, options({ fetchText: never }));
  document.body.append(el);
  await vi.advanceTimersByTimeAsync(0);
  return { el, signal: () => signals[0] };
}

describe("a file whose link never answers", () => {
  it("stops loading: a webpage says it is unavailable", async () => {
    const { el, signal } = await hanging("./page.html", "text/html", 16);
    await vi.advanceTimersByTimeAsync(29_000);
    expect(el.textContent).toContain("Loading page");
    await vi.advanceTimersByTimeAsync(2_000);
    expect(el.textContent).toContain("Can't load this page");
    expect(el.textContent).not.toContain("Loading page");
    expect(signal()?.aborted).toBe(true);
  });

  it.each([
    ["./run.log", "text/plain"],
    ["./refunds.csv", "application/octet-stream"],
  ])("stops loading: %s, later the bigger it is, and keeps its card", async (name, type) => {
    const { el, signal } = await hanging(name, type, 960_000);
    await vi.advanceTimersByTimeAsync(89_000);
    expect(signal()?.aborted).toBe(false);
    await vi.advanceTimersByTimeAsync(2_000);
    expect(signal()?.aborted).toBe(true);
    expect(el.querySelector(".cz-file button")?.textContent).toBe("Download");
  });
});

describe("the text of a link", () => {
  const units = (text: string) => Array.from({ length: text.length }, (_, i) => text.charCodeAt(i));
  const answers = (bytes: Uint8Array<ArrayBuffer>, status = 200) => vi.stubGlobal("fetch", async () => new Response(bytes, { status }));

  it("is read as UTF-16 when the file says so, in either byte order, else as UTF-8", async () => {
    const text = "tên,số\n1,2";
    answers(Uint8Array.from([0xfeff, ...units(text)].flatMap((u) => [u & 255, u >> 8])));
    await expect(fetchText("https://files.test/a")).resolves.toBe(text);
    answers(Uint8Array.from([0xfeff, ...units(text)].flatMap((u) => [u >> 8, u & 255])));
    await expect(fetchText("https://files.test/a")).resolves.toBe(text);
    answers(Uint8Array.from(new TextEncoder().encode(text)));
    await expect(fetchText("https://files.test/a")).resolves.toBe(text);
  });

  it("fails on an answer that isn't the file", async () => {
    answers(new Uint8Array(), 404);
    await expect(fetchText("https://files.test/a")).rejects.toThrow("404");
  });
});
