import { afterEach, describe, expect, it, vi } from "vitest";
import { createClient } from "./everyCall.ts";
import { fakeFetch } from "./test/fakes.ts";
import { uploadFiles, type UploadItem } from "./upload.ts";
import { xhrPut } from "./xhrPut.ts";

/** Requests as the browser makes them; the test says how far they are and how they end. */
class FakeRequest {
  static made: FakeRequest[] = [];
  upload: { onprogress?: (e: { loaded: number }) => void } = {};
  onload?: () => void;
  onerror?: () => void;
  onabort?: () => void;
  status = 0;
  responseText = "";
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
  end(status: number, said = "") {
    this.status = status;
    this.responseText = said;
    this.onload?.();
  }
}

/** The SHA-256 of "a". */
const SHA_A = "ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb";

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
    expect(await done).toMatchObject({ ok: true, status: 204 });
    expect(parts).toEqual([2]);
  });

  it("tells a refusal from a lost connection", async () => {
    fake();
    const refused = put();
    FakeRequest.made[0]!.end(403);
    expect(await refused).toMatchObject({ ok: false, status: 403 });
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

describe("an upload on a slow connection", () => {
  afterEach(() => void vi.useRealTimers());

  /** Starts uploading files of these sizes, all at once as a browser is asked to. */
  async function start(...sizes: number[]) {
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
    const items: UploadItem[] = sizes.map((n, i) => {
      const data = new Blob([new Uint8Array(n).fill(i)]);
      return { data, name: `${i}.bin`, type: "application/octet-stream" };
    });
    const seen: { value?: unknown; error?: { message: string; fix?: string; offline: boolean } } = {};
    uploadFiles(createClient({ baseUrl: "http://x", fetch: api.fetch }), items).then(
      (v) => (seen.value = v),
      (e: unknown) => (seen.error = e as typeof seen.error),
    );
    vi.useRealTimers();
    await vi.waitFor(() => expect(FakeRequest.made).toHaveLength(sizes.length));
    vi.useFakeTimers();
    // The limit began on the real clock: the first byte starts it again on this one.
    const of = (n: number) => FakeRequest.made.find((r) => r.sent?.size === n)!;
    return { seen, of };
  }
  const slow = "The connection was too slow or was lost. Try again.";
  const sent = (r: FakeRequest, loaded: number) => r.upload.onprogress!({ loaded });

  it("goes on as long as bytes move", async () => {
    const size = 25 * 1024 * 1024;
    const { seen, of } = await start(size);
    for (let up = 60_000; up < size; up += 60_000) {
      sent(of(size), up);
      await vi.advanceTimersByTimeAsync(1000);
    }
    sent(of(size), size);
    // The network still holds the end of it.
    await vi.advanceTimersByTimeAsync(3 * 60_000);
    expect(seen).toEqual({});
    of(size).end(200);
    await vi.advanceTimersByTimeAsync(0);
    expect(seen.value).toHaveLength(1);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("ends after two minutes in which nothing moved, and says so", async () => {
    const { seen, of } = await start(1000);
    sent(of(1000), 10);
    await vi.advanceTimersByTimeAsync(119_000);
    expect(seen).toEqual({});
    await vi.advanceTimersByTimeAsync(1000);
    expect(seen.error).toMatchObject({ message: slow, offline: true });
  });

  it("lets a file wait for its turn while another one moves", async () => {
    const { seen, of } = await start(1000, 2000);
    for (let up = 100; up < 1000; up += 100) {
      sent(of(1000), up);
      await vi.advanceTimersByTimeAsync(60_000);
    }
    expect(seen).toEqual({});
    of(1000).end(200);
    of(2000).end(200);
    await vi.advanceTimersByTimeAsync(0);
    expect(seen.value).toHaveLength(2);
  });

  it.each([
    ["this server", 400, "The connection was too slow or was lost. Try again.\n"],
    ["an older server", 400, "reading upload failed\n"],
    ["S3", 400, "<Error><Code>RequestTimeout</Code></Error>"],
    ["a store with 408", 408, ""],
  ])("says it when %s cut the upload", async (_, status, said) => {
    const { seen, of } = await start(1000);
    of(1000).end(status, said);
    await vi.advanceTimersByTimeAsync(0);
    expect(seen.error?.message).toBe(slow);
  });

  it("says it when the connection was lost halfway, and not when storage was never reached", async () => {
    const half = await start(1000);
    sent(half.of(1000), 10);
    half.of(1000).onerror!();
    await vi.advanceTimersByTimeAsync(0);
    expect(half.seen.error?.message).toBe(slow);
    FakeRequest.made = [];
    const never = await start(1000);
    never.of(1000).onerror!();
    await vi.advanceTimersByTimeAsync(0);
    expect(never.seen.error?.message).toContain("can't reach");
  });

  it("goes up with fetch where that is all there is, as in Node", async () => {
    const api = fakeFetch({
      "POST /api/v1/uploads": () => ({ body: { uploads: [{ sha256: SHA_A, url: "https://store/f", headers: {} }] } }),
    });
    const put = vi.fn(async () => new Response(""));
    vi.stubGlobal("fetch", put);
    const item = { data: new Blob(["a"]), name: "a", type: "application/octet-stream" };
    expect(await uploadFiles(createClient({ baseUrl: "http://x", fetch: api.fetch }), [item])).toHaveLength(1);
    expect(put).toHaveBeenCalledWith("https://store/f", expect.objectContaining({ method: "PUT" }));
  });

  it("sends nothing once the caller says no", async () => {
    fake();
    const api = fakeFetch({
      "POST /api/v1/uploads": () => ({ body: { uploads: [{ sha256: SHA_A, url: "https://store/f", headers: {} }] } }),
    });
    const before = () => {
      throw new Error("signed out");
    };
    const item = { data: new Blob(["a"]), name: "a", type: "application/octet-stream" };
    await expect(uploadFiles(createClient({ baseUrl: "http://x", fetch: api.fetch }), [item], { before })).rejects.toThrow("signed out");
    expect(FakeRequest.made).toHaveLength(0);
  });

  it("says when the server's disk is full", async () => {
    const { seen, of } = await start(1000);
    of(1000).end(507, "The server's disk is full.");
    await vi.advanceTimersByTimeAsync(0);
    expect(seen.error).toMatchObject({ kind: "unavailable", status: 507, message: "Upload failed: the server's disk is full." });
    expect(seen.error?.fix).not.toContain("settings");
  });

  it("names no setting of the storage that an answer rules out", async () => {
    const { seen, of } = await start(1000);
    of(1000).end(400, "upload SHA-256 does not match");
    await vi.advanceTimersByTimeAsync(0);
    expect(seen.error?.message).toContain("storage error 400");
    expect(seen.error?.fix).not.toContain("CORS");
  });
});
