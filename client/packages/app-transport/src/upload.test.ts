import { describe, expect, it, vi } from "vitest";
import { createClient } from "./everyCall.ts";
import { base64Bytes, blobBytes, fileRef, sha256Hex, uploadFiles } from "./upload.ts";
import { fakeFetch } from "./test/fakes.ts";

const ABC_SHA = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad";

describe("blob bytes on React Native", () => {
  it("decodes base64 without atob", () => {
    expect(new TextDecoder().decode(base64Bytes("aGVsbG8gd29ybGQ="))).toBe("hello world");
    expect(new TextDecoder().decode(base64Bytes("YWJj"))).toBe("abc");
  });
  it("reads a Blob with no arrayBuffer() through a data URL", async () => {
    const blob = new Blob(["abc"]);
    const read = blob.arrayBuffer.bind(blob);
    Object.defineProperty(blob, "arrayBuffer", { value: undefined });
    // React Native's FileReader reads a Blob as a data URL; Node has none, so a small stand-in.
    class Reader {
      result: string | null = null;
      onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      readAsDataURL() {
        void read().then((b) => {
          this.result = `data:application/octet-stream;base64,${btoa(String.fromCharCode(...new Uint8Array(b)))}`;
          this.onload?.();
        });
      }
    }
    (globalThis as { FileReader?: unknown }).FileReader = Reader;
    expect(new TextDecoder().decode(await blobBytes(blob))).toBe("abc");
    expect(await sha256Hex(blob)).toBe(ABC_SHA);
  });
});

describe("sha256Hex", () => {
  it("hashes blobs, buffers and byte arrays", async () => {
    expect(await sha256Hex(new Blob(["abc"]))).toBe(ABC_SHA);
    expect(await sha256Hex(new TextEncoder().encode("abc"))).toBe(ABC_SHA);
    expect(await sha256Hex(new TextEncoder().encode("abc").buffer as ArrayBuffer)).toBe(ABC_SHA);
  });

  it("hashes in JavaScript when the page has no SubtleCrypto (plain-HTTP LAN address)", async () => {
    expect(await sha256Hex(new Blob(["abc"]), null)).toBe(ABC_SHA);
  });
});

describe("uploadFiles", () => {
  it("asks which files are new, PUTs only those with the given headers, and links previews", async () => {
    const full = new Blob(["full-bytes"], { type: "image/webp" });
    const preview = new Blob(["small"], { type: "image/webp" });
    const fullRef = await fileRef(full, "x", "image/webp");
    const previewRef = await fileRef(preview, "x", "image/webp");
    const puts: { url: string; headers: Record<string, string>; method: string }[] = [];
    const api = fakeFetch({
      "POST /api/v1/uploads": (call) => {
        const files = (call.body as { files: { sha256: string; name: string }[] }).files;
        expect(files.map((f) => f.sha256)).toEqual([previewRef.sha256, fullRef.sha256]);
        expect(files[0]!.name).toBe("photo.preview.webp");
        return {
          body: {
            uploads: [
              {
                sha256: fullRef.sha256,
                url: "https://s3/put-full",
                method: "PUT",
                headers: { "Content-Type": "image/webp", "x-amz-checksum-sha256": "zzz" },
                expires: 1,
              },
            ],
            existing: [previewRef.sha256],
          },
        };
      },
    });
    const storeFetch = (async (url: string, init: RequestInit) => {
      puts.push({ url, headers: init.headers as Record<string, string>, method: init.method! });
      expect(init.body).toBe(full);
      return new Response("", { status: 200 });
    }) as unknown as typeof fetch;
    const progress: [number, number][] = [];
    const refs = await uploadFiles(createClient({ fetch: api.fetch }), [{ data: full, name: "photo.webp", type: "image/webp", preview }], {
      fetch: storeFetch,
      onProgress: (d, t) => progress.push([d, t]),
    });
    expect(refs).toEqual([
      { sha256: fullRef.sha256, size: full.size, type: "image/webp", name: "photo.webp", preview_sha256: previewRef.sha256 },
    ]);
    expect(puts).toEqual([
      { url: "https://s3/put-full", method: "PUT", headers: { "Content-Type": "image/webp", "x-amz-checksum-sha256": "zzz" } },
    ]);
    expect(progress).toEqual([
      [0, 1],
      [1, 1],
    ]);
  });

  it("cuts a file name to the 255 bytes the server takes, keeping its ending and whole letters", async () => {
    const sent: string[] = [];
    const api = fakeFetch({
      "POST /api/v1/uploads": (call) => {
        sent.push(...(call.body as { files: { name: string }[] }).files.map((f) => f.name));
        return { body: { uploads: [], existing: [] } };
      },
    });
    const upload = async (name: string, preview?: Blob) => {
      const [ref] = await uploadFiles(createClient({ fetch: api.fetch }), [
        { data: new Blob(["x"]), name, type: "image/webp", ...(preview ? { preview } : {}) },
      ]);
      return ref!.name;
    };
    expect(await upload(`${"a".repeat(251)}.txt`)).toBe(`${"a".repeat(251)}.txt`);
    expect(await upload(`${"é".repeat(200)}.txt`)).toBe(`${"é".repeat(125)}.txt`);
    expect(await upload(`${"e\u0302\u0301".repeat(200)}.txt`)).toBe(`${"e\u0302\u0301".repeat(50)}.txt`);
    expect(await upload("ê".repeat(200))).toBe("ê".repeat(127));
    // What follows the last dot is a sentence, not an ending.
    expect(await upload(`v1.${" word".repeat(60)}`)).toBe(`v1.${" word".repeat(60)}`.slice(0, 255));
    sent.length = 0;
    await upload(`${"é".repeat(125)}.webp`, new Blob(["small"]));
    expect(sent).toEqual([`${"é".repeat(121)}.preview.webp`, `${"é".repeat(125)}.webp`]);
  });

  it("sends nothing when one of the links isn't the server's", async () => {
    const [a, b] = [new Blob(["a"]), new Blob(["b"])];
    const shas = await Promise.all([sha256Hex(a), sha256Hex(b)]);
    const links = ["https://s3/a", "http://192.168.1.1/b"];
    const uploads = shas.map((sha256, i) => ({ sha256, url: links[i], method: "PUT", headers: {}, expires: 1 }));
    const api = fakeFetch({ "POST /api/v1/uploads": () => ({ body: { uploads, existing: [] } }) });
    const store = vi.fn(async () => new Response(""));
    const items = [a, b].map((data) => ({ data, name: "f", type: "application/octet-stream" }));
    const ok = async (url: string) => url.startsWith("https://s3/");
    await expect(uploadFiles(createClient({ fetch: api.fetch }), items, { ok, fetch: store })).rejects.toThrow("isn't its own");
    expect(store).not.toHaveBeenCalled();
  });

  it("names and types a JPEG photo's preview as JPEG", async () => {
    const full = new Blob(["jpeg-full"], { type: "image/jpeg" });
    const preview = new Blob(["jpeg-small"], { type: "image/jpeg" });
    let sent: { name: string; type: string }[] = [];
    const api = fakeFetch({
      "POST /api/v1/uploads": (call) => {
        sent = (call.body as { files: { name: string; type: string }[] }).files;
        return { body: { uploads: [], existing: [] } };
      },
    });
    await uploadFiles(createClient({ fetch: api.fetch }), [{ data: full, name: "IMG_2.jpg", type: "image/jpeg", preview }]);
    expect(sent.map((f) => [f.name, f.type])).toEqual([
      ["IMG_2.preview.jpg", "image/jpeg"],
      ["IMG_2.jpg", "image/jpeg"],
    ]);
  });

  it("types a sharp PNG's preview by what the browser made", async () => {
    const sent: string[][] = [];
    const api = fakeFetch({
      "POST /api/v1/uploads": (call) => {
        sent.push((call.body as { files: { name: string; type: string }[] }).files.map((f) => `${f.name} ${f.type}`));
        return { body: { uploads: [], existing: [] } };
      },
    });
    for (const type of ["image/webp", "image/jpeg"])
      await uploadFiles(createClient({ fetch: api.fetch }), [
        { data: new Blob(["png"]), name: "a.png", type: "image/png", preview: new Blob(["small"], { type }) },
      ]);
    expect(sent).toEqual([
      ["a.preview.webp image/webp", "a.png image/png"],
      ["a.preview.jpg image/jpeg", "a.png image/png"],
    ]);
  });

  it("says how big a picture is when that is known", async () => {
    const api = fakeFetch({ "POST /api/v1/uploads": () => ({ body: { uploads: [], existing: [] } }) });
    const item = { data: new Blob(["a"]), name: "a.webp", type: "image/webp" };
    const refs = await uploadFiles(createClient({ fetch: api.fetch }), [{ ...item, width: 40, height: 30 }, item]);
    expect(refs.map((r) => [r.width, r.height, "width" in r])).toEqual([
      [40, 30, true],
      [undefined, undefined, false],
    ]);
  });

  it("does nothing for an empty list", async () => {
    const api = fakeFetch({});
    expect(await uploadFiles(createClient({ fetch: api.fetch }), [])).toEqual([]);
    expect(api.calls).toHaveLength(0);
  });

  it("fails clearly when the store refuses a PUT", async () => {
    const data = new Blob(["a"]);
    const ref = await fileRef(data, "a", "application/octet-stream");
    const api = fakeFetch({
      "POST /api/v1/uploads": () => ({
        body: { uploads: [{ sha256: ref.sha256, url: "u", method: "PUT", headers: {}, expires: 1 }], existing: [] },
      }),
    });
    const refused = new Response("no", { status: 403 });
    const bad = async () => refused;
    await expect(
      uploadFiles(createClient({ fetch: api.fetch }), [{ data, name: "a", type: "application/octet-stream" }], { fetch: bad }),
    ).rejects.toThrow(/storage error 403/);
    expect(refused.bodyUsed).toBe(true);
  });

  it("fails clearly when the store can't be reached", async () => {
    const data = new Blob(["a"]);
    const ref = await fileRef(data, "a", "application/octet-stream");
    const api = fakeFetch({
      "POST /api/v1/uploads": () => ({
        body: { uploads: [{ sha256: ref.sha256, url: "u", method: "PUT", headers: {}, expires: 1 }], existing: [] },
      }),
    });
    const down = (async () => {
      throw new TypeError("network");
    }) as unknown as typeof fetch;
    await expect(
      uploadFiles(createClient({ fetch: api.fetch }), [{ data, name: "a", type: "application/octet-stream" }], { fetch: down }),
    ).rejects.toThrow(/can't reach/);
  });

  it("refuses an upload link for a file it didn't send", async () => {
    const api = fakeFetch({
      "POST /api/v1/uploads": () => ({
        body: { uploads: [{ sha256: "f".repeat(64), url: "u", method: "PUT", headers: {}, expires: 1 }], existing: [] },
      }),
    });
    await expect(
      uploadFiles(createClient({ fetch: api.fetch }), [{ data: new Blob(["a"]), name: "a", type: "application/pdf" }]),
    ).rejects.toThrow(/was not sent/);
  });

  /** text as a UTF-16 file with its byte order mark. */
  const utf16 = (text: string, littleEndian: boolean): Blob => {
    const view = new DataView(new ArrayBuffer(2 * text.length + 2));
    `\ufeff${text}`.split("").forEach((c, i) => view.setUint16(2 * i, c.charCodeAt(0), littleEndian));
    return new Blob([view]);
  };
  /** What uploadFiles stores for one file. */
  async function stored(data: Blob, name: string, type: string): Promise<Blob> {
    let sent: Blob | undefined;
    const api = fakeFetch({
      "POST /api/v1/uploads": (call) => {
        const [f] = (call.body as { files: { sha256: string }[] }).files;
        return { body: { uploads: [{ sha256: f!.sha256, url: "u", method: "PUT", headers: {}, expires: 1 }], existing: [] } };
      },
    });
    const store = (async (_url: string, init: RequestInit) => {
      sent = init.body as Blob;
      return new Response("", { status: 200 });
    }) as unknown as typeof fetch;
    const [ref] = await uploadFiles(createClient({ fetch: api.fetch }), [{ data, name, type }], { fetch: store });
    expect(ref).toEqual(await fileRef(sent!, name, type));
    return sent!;
  }

  it.each([
    ["page.html", "text/html"],
    ["notes.txt", "application/octet-stream"],
    ["Notes.MD", "application/octet-stream"],
  ])("sends %s saved as UTF-16 as UTF-8, which is how it is shown", async (name, type) => {
    const text = "<p>Kế hoạch 🎹</p>";
    for (const littleEndian of [true, false]) expect(await (await stored(utf16(text, littleEndian), name, type)).text()).toBe(text);
  });

  it("keeps every character of a long UTF-16 page", async () => {
    const text = "ế".repeat(100_000);
    expect(await (await stored(utf16(text, true), "page.html", "text/html")).text()).toBe(text);
  });

  it("leaves other files, and pages in UTF-8, as they are", async () => {
    for (const [data, name, type] of [
      [utf16("a,b", true), "data.csv", "application/octet-stream"],
      [utf16("log", true), "run.log", "application/octet-stream"],
      [new Blob(["<p>Kế hoạch</p>"]), "page.html", "text/html"],
      [new Blob([]), "empty.txt", "application/octet-stream"],
    ] as const)
      expect(await stored(data, name, type)).toBe(data);
  });
});
