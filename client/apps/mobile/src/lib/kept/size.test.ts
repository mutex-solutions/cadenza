import { describe, expect, it } from "vitest";
import { sizeAt } from "./size";

/** A request that answers with a status and headers, then would go on to send the body. */
function asking(answer: { status: number; headers?: Record<string, string> } | "error" | "timeout") {
  const x = {
    readyState: 0,
    status: 0,
    timeout: 0,
    onreadystatechange: null as (() => void) | null,
    onerror: null as (() => void) | null,
    ontimeout: null as (() => void) | null,
    opened: [] as string[],
    sent: {} as Record<string, string>,
    aborted: false,
    /** The states the request went through: 2 is the headers, 3 and 4 the body. */
    states: [] as number[],
    open: (method: string, url: string) => void x.opened.push(method, url),
    setRequestHeader: (name: string, value: string) => void (x.sent[name] = value),
    getResponseHeader: (name: string) => (typeof answer === "object" ? (answer.headers?.[name] ?? null) : null),
    abort: () => void (x.aborted = true),
    send() {
      if (answer === "error") return x.onerror?.();
      if (answer === "timeout") return x.ontimeout?.();
      x.status = answer.status;
      for (const state of [1, 2, 3, 4]) {
        if (x.aborted) return;
        x.states.push((x.readyState = state));
        x.onreadystatechange?.();
      }
    },
  };
  return x;
}

describe("asking a file's size", () => {
  it("asks for the first byte and reads the whole size from the answer, then stops", async () => {
    const x = asking({ status: 206, headers: { "Content-Range": "bytes 0-0/524288000", "Content-Length": "1" } });
    expect(await sizeAt("https://files.test/a", () => x)).toBe(524288000);
    expect(x.opened).toEqual(["GET", "https://files.test/a"]);
    expect(x.sent).toEqual({ Range: "bytes=0-0" });
    expect(x.aborted).toBe(true);
    expect(x.timeout).toBeGreaterThan(0);
  });

  it("reads the size of a server that ignores the range, and takes no more of the file than its start", async () => {
    const x = asking({ status: 200, headers: { "Content-Length": "42" } });
    expect(await sizeAt("https://files.test/a", () => x)).toBe(42);
    expect(x.aborted).toBe(true);
    expect(x.states).toEqual([1, 2]);
  });

  it.each([
    ["a range with no total", asking({ status: 206, headers: { "Content-Range": "bytes 0-0/*" } })],
    ["no length", asking({ status: 200 })],
    ["a length that is not a number", asking({ status: 200, headers: { "Content-Length": "many" } })],
    ["a refusal", asking({ status: 403, headers: { "Content-Length": "120" } })],
    ["no answer", asking("error")],
    ["an answer that takes too long", asking("timeout")],
  ])("knows nothing from %s", async (_name, x) => {
    expect(await sizeAt("https://files.test/a", () => x)).toBeUndefined();
  });
});
