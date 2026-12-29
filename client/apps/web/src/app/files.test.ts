import { describe, expect, it } from "vitest";
import { createClient } from "@cadenza/app-transport";
import { fileResolver } from "./files.ts";
import { sendFiles } from "./uploads.ts";
import { fakeConverter, fakeFetch } from "./test/helpers.tsx";

describe("fileResolver", () => {
  it("reuses signed links until shortly before they expire, and shares in-flight requests", async () => {
    let now = 1_000_000;
    let n = 0;
    const f = fakeFetch({ "GET /api/v1/files/abc": () => ({ body: { url: `https://s3/abc?sig=${++n}`, expires: 1, expires_in: 60 } }) });
    const resolve = fileResolver(createClient({ fetch: f.fetch }), () => now);
    const [a, b] = await Promise.all([resolve("abc"), resolve("abc")]);
    expect(a).toBe("https://s3/abc?sig=1");
    expect(b).toBe(a);
    expect(await resolve("abc")).toBe(a);
    now += 45_000; // within 30 s of expiry
    expect(await resolve("abc")).toBe("https://s3/abc?sig=2");
    expect(f.calls).toHaveLength(2);
  });
  it.each([-1, 1])("reuses a link of an older server on a device whose clock is a day off (%d)", async (days) => {
    let n = 0;
    const server = Date.now() + days * 86_400_000;
    const fetch = async () =>
      new Response(JSON.stringify({ url: `https://s3/abc?sig=${++n}`, expires: server + 300_000 }), {
        headers: { Date: new Date(server).toUTCString() },
      });
    let now = 0;
    const resolve = fileResolver(createClient({ fetch: fetch as typeof globalThis.fetch }), () => now);
    await resolve("abc");
    expect(await resolve("abc")).toBe("https://s3/abc?sig=1");
    now = 280_000;
    expect(await resolve("abc")).toBe("https://s3/abc?sig=2");
  });
  it("asks for a link that downloads under the name the post gives the file", async () => {
    const f = fakeFetch({ "GET /api/v1/files/abc": () => ({ body: { url: "https://s3/abc", expires: Date.now() + 300_000 } }) });
    const resolve = fileResolver(createClient({ fetch: f.fetch }));
    await resolve("abc", "a b.csv");
    await resolve("abc", "old.csv");
    expect(f.calls.map((c) => new URL(c.url, "https://c.test").searchParams.get("name"))).toEqual(["a b.csv", "old.csv"]);
  });
});

describe("sendFiles", () => {
  it("prepares the files and uploads them to the account of the client", async () => {
    const f = fakeFetch({
      "GET /api/v1/pictures": () => ({ body: { keep_sharp: false } }),
      "POST /api/v1/uploads": () => ({ body: { uploads: [], existing: [] } }),
    });
    const client = createClient({ fetch: f.fetch });
    expect(await sendFiles(client, [], { converter: fakeConverter, fetch: f.fetch })).toEqual([]);
    expect(f.calls).toHaveLength(0);
    const refs = await sendFiles(client, [new File(["x"], "a.png", { type: "image/png" })], { converter: fakeConverter, fetch: f.fetch });
    expect(refs.map((r) => [r.name, r.type])).toEqual([["a.webp", "image/webp"]]);
    expect(f.of("GET", "/api/v1/pictures")).toHaveLength(1);
  });
});
