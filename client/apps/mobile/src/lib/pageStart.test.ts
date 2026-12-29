import { describe, expect, it } from "vitest";
import { pageStart, type Reading } from "./pageStart";

/** A request whose answer comes in these parts; it stops when it is aborted. */
function arriving(parts: string[] | "error" | "timeout", status = 200) {
  const x = {
    status: 0,
    responseText: "",
    timeout: 0,
    withCredentials: true,
    onprogress: null,
    onload: null,
    onerror: null,
    ontimeout: null,
    aborted: false,
    opened: [] as string[],
    came: 0,
    open: (method: string, url: string) => void x.opened.push(method, url),
    abort: () => void (x.aborted = true),
    send() {
      if (parts === "error") return x.onerror?.();
      if (parts === "timeout") return x.ontimeout?.();
      x.status = status;
      for (const part of parts) {
        if (x.aborted) return;
        x.came++;
        x.responseText += part;
        x.onprogress?.();
      }
      if (!x.aborted) x.onload?.();
    },
  } as Reading & { aborted: boolean; opened: string[]; came: number };
  return x;
}

describe("the start of a page", () => {
  it("is the whole of a short one, asked for without cookies", async () => {
    const x = arriving(["<title>", "A</title>"]);
    expect(await pageStart("https://a.example/p/x", 100, () => x)).toBe("<title>A</title>");
    expect(x.opened).toEqual(["GET", "https://a.example/p/x"]);
    expect(x.withCredentials).toBe(false);
    expect(x.timeout).toBeGreaterThan(0);
  });

  it("ends one that goes on and on", async () => {
    const x = arriving(Array.from({ length: 1000 }, () => "x".repeat(10)));
    expect(await pageStart("https://a.example/p/x", 25, () => x)).toBe("x".repeat(25));
    expect(x.aborted).toBe(true);
    expect(x.came).toBe(3);
  });

  it.each([
    ["an error page", arriving(["<title>No</title>"], 404)],
    ["an error page that goes on and on", arriving(["x".repeat(30), "x"], 500)],
    ["no answer", arriving("error")],
    ["an answer that takes too long", arriving("timeout")],
  ])("is empty for %s", async (_, x) => {
    expect(await pageStart("https://a.example/p/x", 25, () => x)).toBe("");
  });
});
