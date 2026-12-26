// Files that come late: after the reader went on to another picture, or after the link of the open one ran out.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { draw, file, gallery, installPictures, key, named, open, press } from "../test/pictures.ts";
import { flush } from "../test/setup.ts";

beforeEach(installPictures);
afterEach(() => {
  document.body.replaceChildren();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  for (const k of ["share", "canShare"]) Reflect.deleteProperty(navigator, k);
});

const settled = async () => {
  for (let i = 0; i < 4; i++) await flush();
};
const refused = () => Object.assign(new Error("no press"), { name: "NotAllowedError" });
const nameOf = (call: unknown[] | undefined) => (call?.[0] as { files: File[] }).files[0]?.name;

it("Share hands over the picture on screen, not one whose file came late", async () => {
  let release = (_: Response) => undefined as void;
  const share = vi.fn().mockRejectedValueOnce(refused()).mockResolvedValue(undefined);
  Object.assign(navigator, { share, canShare: () => true });
  const get = vi.fn().mockReturnValueOnce(new Promise<Response>((r) => (release = r)));
  vi.stubGlobal(
    "fetch",
    get.mockImplementation(async () => new Response("second")),
  );
  await draw([gallery(2)]);
  await open();
  await press(named(/^Share/));
  await key("ArrowRight");
  release(new Response("first"));
  await settled();
  expect(share).not.toHaveBeenCalled();
  await press(named(/^Share/));
  await settled();
  expect(nameOf(share.mock.lastCall)).toBe("g2.png");
});

it("Share hands nothing over once the picture is closed", async () => {
  let release = (_: Response) => undefined as void;
  const share = vi.fn().mockResolvedValue(undefined);
  Object.assign(navigator, { share, canShare: () => true });
  vi.stubGlobal("fetch", vi.fn().mockReturnValueOnce(new Promise<Response>((r) => (release = r))));
  await draw([gallery(2)]);
  await open();
  await press(named(/^Share/));
  await key("Escape");
  release(new Response("first"));
  await settled();
  expect(share).not.toHaveBeenCalled();
});

it("Download asks for the link again: the first one may have run out", async () => {
  const { opts } = await draw([{ index: 0, file: file("clip.mp4", "video/mp4") }]);
  await open();
  vi.mocked(opts.resolveFile).mockResolvedValue("https://files.test/renewed");
  const saved: string[] = [];
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
    saved.push(this.href);
  });
  await press(named(/^Download/));
  await settled();
  expect(saved).toEqual(["https://files.test/renewed"]);
});
