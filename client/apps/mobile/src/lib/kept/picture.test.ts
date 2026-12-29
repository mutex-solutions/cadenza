import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { FakeFileReader } from "../../test/fileReader";
import { pictureAt } from "./picture";

const LINK = "https://home.example/files/x";
const STORE = "https://files.example/x";
const own = (url: string) => /^https:\/\/(home|files)\.example\//.test(url);

beforeEach(() => {
  vi.stubGlobal("FileReader", FakeFileReader);
});
afterEach(() => {
  vi.unstubAllGlobals();
});

/** The web: where each address is sent on to; every other one has the picture. */
function web(to: Record<string, string>, headers: Record<string, string> = {}) {
  const asked: string[] = [];
  let stopped = false;
  vi.stubGlobal("fetch", async (at: string, init?: RequestInit) => {
    asked.push(at);
    expect(init).toMatchObject({ redirect: "manual", credentials: "omit" });
    init?.signal?.addEventListener("abort", () => (stopped = true));
    return to[at] ? new Response(null, { status: 302, headers: { location: to[at] } }) : new Response("webp", { headers });
  });
  return { asked, stopped: () => stopped };
}

it("reads a picture in one go, from where its link is sent on to", async () => {
  const { asked } = web({ [LINK]: STORE });
  expect(await pictureAt(LINK, own, 10)).toEqual({ at: STORE, base64: btoa("webp") });
  expect(asked).toEqual([LINK, STORE]);
});

it("reads nothing from an address on the way that isn't the source's", async () => {
  const { asked } = web({ [LINK]: "http://192.168.1.1/x" });
  await expect(pictureAt(LINK, own, 10)).rejects.toThrow();
  expect(asked).toEqual([LINK]);
});

it("says only where a big picture is, and stops its download", async () => {
  const { stopped } = web({}, { "content-length": "11" });
  expect(await pictureAt(LINK, own, 10)).toEqual({ at: LINK });
  expect(stopped()).toBe(true);
});
