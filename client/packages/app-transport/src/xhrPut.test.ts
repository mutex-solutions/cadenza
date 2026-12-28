import { afterEach, describe, expect, it, vi } from "vitest";
import { createClient } from "./everyCall.ts";
import { fakeFetch } from "./test/fakes.ts";
import { uploadFiles } from "./upload.ts";
import { xhrPut } from "./xhrPut.ts";

/** Requests as the browser makes them; the test says how far they are and how they end. */
class FakeRequest {
  static made: FakeRequest[] = [];
  upload: { onprogress?: (e: { loaded: number }) => void } = {};
  onload?: () => void;
  onerror?: () => void;
  onabort?: () => void;
  status = 0;
  line = "";
  headers: Record<string, string> = {};
  sent?: Blob;
  constructor() {
    FakeRequest.made.push(this);
  }
  open(method: string, url: string) {
    this.line = `${method} ${url}`;
  }
  setRequestHeader(name: string, value: string) {
    this.headers[name] = value;
  }
  send(data: Blob) {
    this.sent = data;
  }
  abort() {
    this.onabort?.();
  }
  end(status: number) {
    this.status = status;
    this.onload?.();
  }
}

afterEach(() => {
  FakeRequest.made = [];
  vi.unstubAllGlobals();
});
const fake = () => vi.stubGlobal("XMLHttpRequest", FakeRequest);
const put = (signal = new AbortController().signal, onBytes: (n: number) => void = () => undefined) =>
  xhrPut({ url: "https://store/x", headers: { "Content-Type": "image/png" } }, new Blob(["abcd"]), { signal, onBytes });

describe("storing a file while following it", () => {
  it("sends the signed headers and tells of each part", async () => {
    fake();
    const parts: number[] = [];
    const done = put(undefined, (n) => parts.push(n));
    const [r] = FakeRequest.made;
    expect(r).toMatchObject({ line: "PUT https://store/x", headers: { "Content-Type": "image/png" } });
    r!.upload.onprogress!({ loaded: 2 });
    r!.end(204);
    expect(await done).toEqual({ ok: true, status: 204 });
    expect(parts).toEqual([2]);
  });

  it("tells a refusal from a lost connection", async () => {
    fake();
    const refused = put();
    FakeRequest.made[0]!.end(403);
    expect(await refused).toEqual({ ok: false, status: 403 });
    const lost = put();
    FakeRequest.made[1]!.onerror!();
    await expect(lost).rejects.toThrow("didn't upload");
  });

  it("stops when asked, and starts nothing that was stopped before", async () => {
    fake();
    const stop = new AbortController();
    const going = put(stop.signal);
    stop.abort();
    await expect(going).rejects.toThrow();
    await expect(put(stop.signal)).rejects.toThrow("Stopped");
    expect(FakeRequest.made[1]!.sent).toBeUndefined();
  });

  it("is used by an upload somebody follows, over the file and its preview together", async () => {
    fake();
    const api = fakeFetch({
      "POST /api/v1/uploads": (call) => ({
        body: {
          uploads: (call.body as { files: { sha256: string }[] }).files.map((f) => ({
            sha256: f.sha256,
            url: "https://store/f",
            headers: {},
          })),
        },
      }),
    });
    const client = createClient({ baseUrl: "http://x", fetch: api.fetch });
    const parts: number[] = [];
    const item = { data: new Blob(["12345678"]), preview: new Blob(["12"]), name: "p.webp", type: "image/webp" };
    const done = uploadFiles(client, [item], { onPart: (n) => parts.push(n) });
    await vi.waitFor(() => expect(FakeRequest.made).toHaveLength(2));
    const full = FakeRequest.made.find((r) => r.sent?.size === 8)!;
    full.upload.onprogress!({ loaded: 4 });
    expect(parts).toEqual([0.4]);
    for (const r of FakeRequest.made) r.end(200);
    expect((await done)[0]!.name).toBe("p.webp");
    expect(parts.at(-1)).toBe(1);
  });
});
