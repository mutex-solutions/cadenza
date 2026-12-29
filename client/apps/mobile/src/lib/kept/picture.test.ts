import { afterEach, expect, it, vi } from "vitest";
import { phoneAnswer } from "../../test/phoneAnswer";
import { pictureAt } from "./picture";

const LINK = "https://home.example/files/x";
const STORE = "https://files.example/x";
const own = (url: string) => /^https:\/\/(home|files)\.example\//.test(url);

afterEach(() => {
  vi.unstubAllGlobals();
});

/** The web: where each address is sent on to; every other one has the picture. */
function web(to: Record<string, string>, headers: Record<string, string> = {}, parts = ["webp"]) {
  const asked: string[] = [];
  const picture = phoneAnswer(parts, { headers });
  let stopped = false;
  vi.stubGlobal("fetch", async (at: string, init?: RequestInit) => {
    asked.push(at);
    expect(init).toMatchObject({ redirect: "manual", credentials: "omit" });
    init?.signal?.addEventListener("abort", () => (stopped = true));
    return to[at] ? new Response(null, { status: 302, headers: { location: to[at] } }) : picture;
  });
  return { asked, stopped: () => stopped, told: picture.told };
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

it.each<Record<string, string>>([{}, { "content-length": "3" }])(
  "stops a picture that turns out big, whatever its answer says: %o",
  async (headers) => {
    const { stopped, told } = web({}, headers, ["12345", "67890", "1", "2", "3"]);
    expect(await pictureAt(LINK, own, 10)).toEqual({ at: LINK });
    expect(stopped()).toBe(true);
    expect(told()).toBe(3);
  },
);

it("puts together a picture that comes in parts, up to the most it reads", async () => {
  web({}, {}, ["12345", "67890"]);
  expect(await pictureAt(LINK, own, 10)).toEqual({ at: LINK, base64: btoa("1234567890") });
});

it("fails when the connection ends halfway", async () => {
  const half = phoneAnswer([]);
  let fail = (_why: string) => {};
  Object.assign(half, {
    addListener: (event: string, hear: typeof fail) => (event === "didFailWithError" && (fail = hear), { remove: () => undefined }),
    startStreaming: async () => (fail("connection reset"), null),
  });
  vi.stubGlobal("fetch", async () => half);
  await expect(pictureAt(LINK, own, 10)).rejects.toThrow("connection reset");
});

it("does not assemble a picture already here that is too large", async () => {
  web({}, {}, ["12345678901"]);
  const sizes: number[] = [];
  vi.stubGlobal(
    "Uint8Array",
    new Proxy(Uint8Array, {
      construct(type, args) {
        sizes.push(args[0]);
        return Reflect.construct(type, args);
      },
    }),
  );
  expect(await pictureAt(LINK, own, 10)).toEqual({ at: LINK });
  expect(sizes).not.toContain(11);
});
