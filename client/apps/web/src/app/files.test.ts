import { describe, expect, it, vi } from "vitest";
import { createClient } from "@cadenza/app-transport";
import { fileResolver } from "./files.ts";
import { storedType, toUploadItems } from "./sendFiles.ts";
import { fakeConverter, fakeFetch } from "./test/helpers.tsx";

describe("fileResolver", () => {
  it("reuses signed links until shortly before they expire, and shares in-flight requests", async () => {
    let now = 1_000_000;
    let n = 0;
    const f = fakeFetch({ "GET /api/v1/files/abc": () => ({ body: { url: `https://s3/abc?sig=${++n}`, expires: now + 60_000 } }) });
    const resolve = fileResolver(createClient({ fetch: f.fetch }), () => now);
    const [a, b] = await Promise.all([resolve("abc"), resolve("abc")]);
    expect(a).toBe("https://s3/abc?sig=1");
    expect(b).toBe(a);
    expect(await resolve("abc")).toBe(a);
    now += 45_000; // within 30 s of expiry
    expect(await resolve("abc")).toBe("https://s3/abc?sig=2");
    expect(f.calls).toHaveLength(2);
  });
  it("asks for a link that downloads under the name the post gives the file", async () => {
    const f = fakeFetch({ "GET /api/v1/files/abc": () => ({ body: { url: "https://s3/abc", expires: Date.now() + 300_000 } }) });
    const resolve = fileResolver(createClient({ fetch: f.fetch }));
    await resolve("abc", "a b.csv");
    await resolve("abc", "old.csv");
    expect(f.calls.map((c) => new URL(c.url, "https://c.test").searchParams.get("name"))).toEqual(["a b.csv", "old.csv"]);
  });
});

describe("toUploadItems", () => {
  it("converts photos to WebP with a preview and keeps other allowed files", async () => {
    const items = await toUploadItems(
      [
        new File(["j"], "IMG_1.HEIC", { type: "image/heic" }),
        new File(["p"], "spec.pdf", { type: "application/pdf" }),
        new File(["z"], "logs.zip", { type: "application/zip" }),
      ],
      fakeConverter,
    );
    expect(items.map((i) => [i.name, i.type, !!i.preview])).toEqual([
      ["IMG_1.webp", "image/webp", true],
      ["spec.pdf", "application/pdf", false],
      ["logs.zip", "application/octet-stream", false],
    ]);
  });
  it("sends JPEG with a preview when the browser can't make WebP", async () => {
    const jpeg = { toWebP: vi.fn(async (b: Blob) => ({ full: b, preview: b, type: "image/jpeg", width: 1, height: 1 })) };
    const items = await toUploadItems([new File(["x"], "IMG_2.HEIC", { type: "image/heic" })], jpeg);
    expect(items.map((i) => [i.name, i.type, !!i.preview])).toEqual([["IMG_2.jpg", "image/jpeg", true]]);
  });
  it("sends the original photo as an image when conversion fails", async () => {
    const broken = { toWebP: vi.fn(async () => Promise.reject(new Error("decode"))) };
    expect((await toUploadItems([new File(["x"], "b.jpg", { type: "image/jpeg" })], broken))[0]!.type).toBe("image/jpeg");
    expect((await toUploadItems([new File(["x"], "c.png", { type: "image/png" })], broken))[0]!.type).toBe("image/png");
    expect((await toUploadItems([new File(["x"], "d.heic", { type: "image/heic" })], broken))[0]!.type).toBe("application/octet-stream");
  });
});

describe("storedType", () => {
  it("sends a web page as text/html, so it opens sandboxed, and a CSV as a plain file", () => {
    expect(storedType(new File(["<p>"], "page.html", { type: "text/html" }))).toBe("text/html");
    expect(storedType(new File(["<p>"], "Page.HTM", { type: "" }))).toBe("text/html");
    expect(storedType(new File(["a,b"], "refunds.csv", { type: "text/csv" }))).toBe("application/octet-stream");
  });
});
