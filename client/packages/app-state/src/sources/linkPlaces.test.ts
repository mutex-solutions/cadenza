import type { Client } from "@cadenza/app-transport";
import { describe, expect, it, vi } from "vitest";
import { readVersion } from "../serverFeatures.ts";
import { confirmPage, fileFrom, ownFileLink, pageFrom } from "./linkPlaces.ts";

const AT = "https://api.example";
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

describe("a file of a server that says where its files are", () => {
  it("is there or on the server, and nowhere else", async () => {
    const { client } = server(NAMED);
    for (const at of [`${AT}/blob/x?sig=1`, "https://files.example/x?sig=1"]) expect(await fileFrom(client, at), at).toBe("named");
    for (const at of ["https://other.example/x", "http://files.example/x", "https://files.example:8443/x", "https://app.example/x"])
      expect(await fileFrom(client, at), at).toBe(false);
    await expect(ownFileLink(client, "https://other.example/x")).rejects.toThrow("Couldn't get the file. Try again.");
    expect(await ownFileLink(client, "https://files.example/x")).toBe("https://files.example/x");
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
