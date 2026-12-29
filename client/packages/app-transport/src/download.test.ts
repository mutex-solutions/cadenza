import { afterEach, expect, it, vi } from "vitest";
import { downloadCopy, fetchFile, fileLinkOk } from "./download.ts";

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
    "http://localhost.:8080/x",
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
  const ok = (url: string) => fileLinkOk(url, FROM, OWN);
  const fetch = vi.fn(async () => new Response("PK"));
  vi.stubGlobal("fetch", fetch);
  await expect(downloadCopy(`${OWN}/api/v1/me`, ok)).rejects.toThrow("The copy couldn't be downloaded");
  expect(fetch).not.toHaveBeenCalled();
  expect((await downloadCopy(`${FROM}/x`, ok)).size).toBe(2);
});

/** Answers each address with where it is sent on to, else with the file, and notes what was asked. */
function sentOn(to: Record<string, string>) {
  const asked: string[] = [];
  const fetch: typeof globalThis.fetch = async (input, init) => {
    asked.push(String(input));
    expect(init?.redirect).toBe("manual");
    const location = to[String(input)];
    return location ? new Response(null, { status: 302, headers: { location } }) : new Response("PK");
  };
  return { asked, fetch };
}

it("follows a link that is sent on only to where the source has files", async () => {
  const ok = (url: string) => url.startsWith(FROM);
  const near = sentOn({ [`${FROM}/a`]: "/b", [`${FROM}/b`]: `${FROM}/c` });
  expect(await (await fetchFile(`${FROM}/a`, ok, {}, near.fetch)).text()).toBe("PK");
  expect(near.asked).toEqual([`${FROM}/a`, `${FROM}/b`, `${FROM}/c`]);
  const away = sentOn({ [`${FROM}/a`]: "http://192.168.1.1/admin" });
  await expect(fetchFile(`${FROM}/a`, ok, {}, away.fetch)).rejects.toThrow();
  expect(away.asked).toEqual([`${FROM}/a`]);
  const round = sentOn({ [`${FROM}/a`]: `${FROM}/a` });
  await expect(fetchFile(`${FROM}/a`, ok, {}, round.fetch)).rejects.toThrow();
  expect(round.asked.length).toBeLessThan(10);
});

it("follows nothing in a browser, which doesn't say where a link is sent on to", async () => {
  const opaque = async () => ({ ok: false, status: 0, type: "opaqueredirect", headers: new Headers() }) as Response;
  await expect(fetchFile(`${FROM}/a`, () => true, {}, opaque)).rejects.toThrow();
});
