import { afterEach, expect, it, vi } from "vitest";
import { downloadCopy, fileLinkOk } from "./download.ts";

afterEach(() => vi.unstubAllGlobals());

const FROM = "https://work.example";
const OWN = "https://home.example";

it("takes a source's file from the source and from its storage", () => {
  for (const url of [`${FROM}/blob/x?sig=1`, "https://bucket.s3.example/x?sig=1"]) expect(fileLinkOk(url, FROM, OWN), url).toBe(true);
  // Servers at home, and one on this computer.
  expect(fileLinkOk("http://192.168.1.5:9000/x", "http://192.168.1.5:8080", OWN)).toBe(true);
  expect(fileLinkOk("http://localhost:9000/x", "http://127.0.0.1:8080", OWN)).toBe(true);
});

it("takes no file from this computer, this app's own server or anything but the web", () => {
  const bad = [
    "http://localhost:8080/x",
    "http://a.localhost/x",
    "http://127.1/x",
    "http://0/x",
    "https://[::1]/x",
    "https://[::ffff:127.0.0.1]/x",
  ];
  for (const url of [...bad, `${OWN}/api/v1/me`, "/api/v1/me", "file:///x", "data:,x", "https://a:b@work.example/x"])
    expect(fileLinkOk(url, FROM, OWN), url).toBe(false);
});

it("asks nothing of an address that is not the source's to give", async () => {
  const fetch = vi.fn(async () => new Response("PK"));
  vi.stubGlobal("fetch", fetch);
  await expect(downloadCopy(`${OWN}/api/v1/me`, FROM, OWN)).rejects.toThrow("The copy couldn't be downloaded");
  expect(fetch).not.toHaveBeenCalled();
  expect((await downloadCopy(`${FROM}/x`, FROM, OWN)).size).toBe(2);
});
