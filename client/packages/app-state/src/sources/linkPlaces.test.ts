import type { Client } from "@cadenza/app-transport";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { readVersion } from "../serverFeatures.ts";
import { confirmPage, fileFrom, ownFileAddress, ownFileLink, uploadTo } from "./linkPlaces.ts";
import { pageFrom } from "./pageFrom.ts";

const AT = "https://api.example";

/** Every address has a file, but for those that are sent on. */
const sentOn: Record<string, string> = {};
beforeEach(() => {
  vi.stubGlobal("fetch", async (at: string) => {
    const location = sentOn[at];
    return location ? new Response(null, { status: 302, headers: { location } }) : new Response("x");
  });
});
afterEach(() => vi.unstubAllGlobals());
const NAMED = { files: ["https://files.example"], pages: [AT, "https://App.example:443"] };

/** A server at AT whose version says links_at; an Error is no answer. */
function server(links_at?: unknown, baseUrl = AT) {
  const said = { links_at };
  const call = vi.fn(async () => {
    if (said.links_at instanceof Error) throw said.links_at;
    return { ...said };
  });
  return { said, call, client: { baseUrl, call } as unknown as Client };
}

it("sends a file only to the server or where it keeps its files", async () => {
  const sent: string[] = [];
  const to = (url: string) => {
    const { client } = server(NAMED);
    const call = vi.fn(async (name: string, how?: { body: { files: { sha256: string }[] } }) =>
      name === "upload" ? { uploads: [{ sha256: how?.body.files[0]?.sha256, url, headers: {} }], existing: [] } : { links_at: NAMED },
    );
    const item = { data: new Blob(["x"]), name: "x", type: "application/octet-stream" };
    const fetch = async (at: unknown) => (sent.push(String(at)), new Response(""));
    return uploadTo({ ...client, call } as unknown as Client, [item], { fetch: fetch as typeof globalThis.fetch });
  };
  await expect(to("http://192.168.1.1/x")).rejects.toThrow("isn't its own");
  await to("https://files.example/x");
  await to(`${AT}/x`);
  expect(sent).toEqual(["https://files.example/x", `${AT}/x`]);
});

describe("a file of a server that says where its files are", () => {
  it("is there or on the server, and nowhere else", async () => {
    const { client } = server(NAMED);
    for (const at of [`${AT}/blob/x?sig=1`, "https://files.example/x?sig=1"]) expect(await fileFrom(client, at), at).toBe("named");
    for (const at of ["https://other.example/x", "http://files.example/x", "https://files.example:8443/x", "https://app.example/x"])
      expect(await fileFrom(client, at), at).toBe(false);
    await expect(ownFileLink(client, "https://other.example/x")).rejects.toThrow("Couldn't get the file. Try again.");
    expect(await ownFileLink(client, "https://files.example/x")).toBe("https://files.example/x");
    expect(await ownFileAddress(client, "https://files.example/x")).toBe("https://files.example/x");
    sentOn["https://files.example/near"] = `${AT}/blob/y`;
    expect(await ownFileAddress(client, "https://files.example/near")).toBe(`${AT}/blob/y`);
    sentOn["https://files.example/away"] = "http://127.0.0.1:9000/x";
    await expect(ownFileAddress(client, "https://files.example/away")).rejects.toThrow("Couldn't get the file. Try again.");
  });

  it("is asked for once, and again when it is somewhere new", async () => {
    const { client, call, said } = server(NAMED);
    await fileFrom(client, `${AT}/x`);
    expect(call).not.toHaveBeenCalled();
    await fileFrom(client, "https://files.example/x");
    await fileFrom(client, "https://files.example/y");
    expect(call).toHaveBeenCalledTimes(1);
    said.links_at = { ...NAMED, files: ["https://new.example"] };
    expect(await fileFrom(client, "https://new.example/x")).toBe("named");
    expect(await fileFrom(client, "https://files.example/x")).toBe(false);
  });

  it("is still only there when it stops answering", async () => {
    const { client, said } = server(NAMED);
    await fileFrom(client, "https://files.example/x");
    said.links_at = new Error("offline");
    expect(await fileFrom(client, "https://other.example/x")).toBe(false);
  });

  it("is never on this device or the server a copy goes to, whatever it says", async () => {
    const { client } = server({ files: ["http://127.0.0.1:9000", "https://home.example"], pages: [] });
    expect(await fileFrom(client, "http://127.0.0.1:9000/x")).toBe(false);
    expect(await fileFrom(client, "https://home.example/x", { own: "https://home.example" })).toBe(false);
  });

  it("is nowhere else when its list makes no sense", async () => {
    for (const files of [undefined, "https://files.example", [null, 7, "x"]])
      expect(await fileFrom(server({ files }).client, "https://files.example/x")).toBe(false);
  });
});

it("judges a file by its link alone where the server doesn't say", async () => {
  for (const says of [undefined, new Error("offline")]) {
    const { client } = server(says);
    expect(await fileFrom(client, "https://files.example/x")).toBe("likely");
    expect(await fileFrom(client, "http://localhost:9000/x")).toBe(false);
  }
  expect(await fileFrom(server(NAMED, "").client, "https://files.example/x")).toBe("named");
  expect(await fileFrom(server(NAMED, "").client, "file:///x")).toBe(false);
});

it("takes no file of this device for the app's own server's, unless the page is from this device too", async () => {
  const own = server(NAMED, "").client;
  const here = ["http://127.0.0.1:9000/x", "http://localhost/x", "http://[::ffff:0:0]:9000/x"];
  for (const at of here) expect(await fileFrom(own, at), at).toBe(false);
  vi.stubGlobal("location", { origin: "https://home.example" });
  for (const at of here) expect(await fileFrom(own, at), at).toBe(false);
  expect(await fileFrom(own, "https://home.example/x")).toBe("named");
  vi.stubGlobal("location", { origin: "http://localhost:7380" });
  for (const at of here) expect(await fileFrom(own, at), at).toBe("named");
});

it("takes a page where the server has pages, and any before it has said", async () => {
  const { client } = server(NAMED);
  expect(pageFrom(client, "https://other.example/p/x")).toBe(true);
  await readVersion(client);
  for (const at of [`${AT}/p/x`, "https://app.example/s/x"]) expect(pageFrom(client, at), at).toBe(true);
  for (const at of ["https://other.example/p/x", "https://files.example/p/x", "nowhere"]) expect(pageFrom(client, at), at).toBe(false);
  const old = server();
  await readVersion(old.client);
  expect(pageFrom(old.client, "https://other.example/p/x")).toBe(true);
});

it("confirms a connection only at a web page for it", () => {
  const good = "https://app.example/connect?code=KQ7-4XM";
  expect(confirmPage(good)).toBe(good);
  for (const bad of [
    "cadenza://add-source/connect",
    "javascript:x()//connect",
    "https://a:b@app.example/connect",
    "https://app.example/login",
    "https:/app.example/connect",
    `https://app.example/${"a".repeat(4096)}/connect`,
    "",
    undefined,
  ])
    expect(confirmPage(bad), String(bad)).toBeUndefined();
});
