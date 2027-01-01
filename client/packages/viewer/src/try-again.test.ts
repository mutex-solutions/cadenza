// A file whose link gets no answer, or comes late: it is asked for again, by itself and by hand, but never in a loop.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as core from "./core.ts";
import { drawing } from "./drawing.ts";
import { ref } from "./test/fixtures.ts";
import { installIO, options } from "./test/setup.ts";
import type { FileRef, PostViewer } from "./types.ts";

const { renderPost } = core;
/** The host says that the server answers again. */
const back = () => (core as unknown as { loadMissed: () => void }).loadMissed();
const pass = (ms: number) => vi.advanceTimersByTimeAsync(ms);

const PAGE = ref("./page.html", "text/html");
const OTHER = { ...ref("./other.html", "text/html"), sha256: "f".repeat(64) };
const never = () => new Promise<never>(() => undefined);
/** As the client ends a read nobody answered, and as a server refuses one. */
const unanswered = () => new Promise<never>((_, no) => setTimeout(() => no(Object.assign(new Error("offline"), { status: 0 })), 30_000));
const refusal = (status: number) => Promise.reject(Object.assign(new Error("no"), { status }));

let viewer: PostViewer | undefined;
beforeEach(() => {
  installIO(true);
  vi.useFakeTimers();
  // The part of a wait that is left to chance.
  vi.spyOn(Math, "random").mockReturnValue(0);
  core.setLazyLoaders({ chart: never, diagram: never, inpage: () => Promise.reject(new Error("no part")) });
});
afterEach(() => {
  viewer?.destroy();
  viewer = undefined;
  document.body.replaceChildren();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

type Link = (sha256: string, name?: string, again?: boolean) => Promise<string>;
function draw(files: FileRef[], resolveFile: Link, over: object = {}) {
  const el = document.createElement("div");
  document.body.append(el);
  const asked = vi.fn(resolveFile);
  viewer = renderPost(
    el,
    files.map((file, index) => ({ index, file })),
    options({ resolveFile: asked as never, ...over }),
  );
  return {
    el,
    asked,
    lost: () => el.querySelector(".cz-unavailable")?.textContent,
    button: () => el.querySelector<HTMLElement>(".cz-lost button"),
  };
}
const good: Link = async (sha) => `https://files.test/${sha}`;

describe("a web page whose link gets no answer", () => {
  it("says so after the limit, and comes by itself a moment later, by a new link", async () => {
    const link = vi.fn<Link>().mockImplementationOnce(unanswered).mockImplementation(good);
    const { el, asked, lost } = draw([PAGE], link);
    await pass(29_000);
    expect(el.textContent).toContain("Loading page");
    await pass(1_500);
    expect(lost()).toBe("Can't load this page right now.");
    expect(asked).toHaveBeenCalledTimes(1);
    await pass(5_000);
    expect(asked).toHaveBeenCalledTimes(2);
    expect(asked).toHaveBeenLastCalledWith(PAGE.sha256, PAGE.name, true);
    expect(el.querySelectorAll("iframe")).toHaveLength(1);
    expect(lost()).toBeUndefined();
    expect(el.textContent).not.toContain("Loading page");
  });

  it("takes an answer that comes after 31 seconds for none, and asks anew", async () => {
    const late = () => new Promise<string>((yes) => setTimeout(() => yes("https://files.test/late"), 31_000));
    const read = vi.fn(async () => "<p>hi</p>");
    const link = vi.fn<Link>().mockImplementationOnce(late).mockImplementation(good);
    const { el, lost } = draw([{ ...PAGE, size: 0 }], link, { fetchText: read });
    await pass(30_500);
    expect(lost()).toContain("Can't load this page");
    await pass(10_000);
    expect(el.querySelectorAll("iframe")).toHaveLength(1);
    expect(read.mock.calls.map(([url]: unknown[]) => url)).toContain(`https://files.test/${PAGE.sha256}`);
  });

  it("is asked for once more only, until the server is back or somebody asks", async () => {
    const { asked, lost, button } = draw([PAGE], unanswered);
    await pass(600_000);
    expect(asked).toHaveBeenCalledTimes(2);
    back();
    await pass(600_000);
    expect(asked).toHaveBeenCalledTimes(3);
    button()!.click();
    await pass(600_000);
    expect(asked).toHaveBeenCalledTimes(4);
    expect(lost()).toContain("Can't load this page");
  });

  it("waits for the server where it is known to be away, and asks when it is back", async () => {
    let away = true;
    const link = vi
      .fn<Link>()
      .mockImplementationOnce(() => refusal(0))
      .mockImplementation(good);
    const { el, asked } = draw([PAGE], link, { away: () => away });
    await pass(600_000);
    expect(asked).toHaveBeenCalledTimes(1);
    away = false;
    back();
    await pass(0);
    expect(asked).toHaveBeenCalledTimes(2);
    expect(el.querySelectorAll("iframe")).toHaveLength(1);
  });

  it("still gets its second try when the server came back while the first one hung", async () => {
    let away = true;
    const { asked } = draw([PAGE], vi.fn<Link>().mockImplementationOnce(unanswered).mockImplementation(good), { away: () => away });
    await pass(10_000);
    away = false;
    back();
    await pass(0);
    expect(asked).toHaveBeenCalledTimes(1);
    await pass(25_500);
    expect(asked).toHaveBeenCalledTimes(2);
  });

  it.each([403, 404, 410])("is not asked for again by itself once the server answers %i", async (status) => {
    const { asked, lost, button } = draw([PAGE], () => refusal(status));
    await pass(600_000);
    back();
    await pass(600_000);
    expect(asked).toHaveBeenCalledTimes(1);
    expect(lost()).toContain("Can't load this page");
    expect(button()).not.toBeNull();
  });

  it("is not asked for again by itself when its link says that the file is gone", async () => {
    vi.stubGlobal("fetch", async () => new Response("", { status: 404 }));
    const { asked } = draw([PAGE], good, { fetchText: undefined });
    await pass(600_000);
    back();
    await pass(600_000);
    expect(asked).toHaveBeenCalledTimes(1);
  });

  it("asks nothing more once the reader has left", async () => {
    const { asked } = draw([PAGE], unanswered);
    await pass(31_000);
    viewer!.destroy();
    back();
    await pass(600_000);
    expect(asked).toHaveBeenCalledTimes(1);
  });

  it("draws nothing for a reader who left while the second try was on its way", async () => {
    const slow = () => new Promise<string>((yes) => setTimeout(() => yes("https://files.test/x"), 10_000));
    const read = vi.fn(async () => "<p>hi</p>");
    const { el } = draw(
      [PAGE],
      vi
        .fn<Link>()
        .mockImplementationOnce(() => refusal(0))
        .mockImplementation(slow),
      { fetchText: read },
    );
    await pass(6_000);
    viewer!.destroy();
    await pass(60_000);
    expect(el.childNodes).toHaveLength(0);
  });
});

describe("when a server with many open pages comes back", () => {
  const chance = (...parts: number[]) => parts.forEach((part) => vi.mocked(Math.random).mockReturnValueOnce(part));

  /** Two pages that failed while the server was away, which is back now. answer: what it gives then. */
  async function returned(answer: Link) {
    let away = true;
    const drawn = draw([PAGE, OTHER], (sha) => (away ? refusal(0) : answer(sha)), { away: () => away });
    await pass(1_000);
    drawn.asked.mockClear();
    const is = (now: boolean) => {
      away = now;
      if (!now) back();
    };
    return { ...drawn, is, files: () => drawn.asked.mock.calls.map(([sha]) => sha) };
  }

  it("each file waits its own time of up to 8 seconds, however often the host says so", async () => {
    const { is, files, lost, button } = await returned(good);
    chance(0.75, 0.25);
    is(false);
    back();
    await pass(1_900);
    back();
    expect(files()).toEqual([]);
    expect(lost()).toContain("Can't load this page");
    expect(button()).not.toBeNull();
    await pass(100);
    expect(files()).toEqual([OTHER.sha256]);
    await pass(3_900);
    expect(files()).toEqual([OTHER.sha256]);
    await pass(100);
    expect(files()).toEqual([OTHER.sha256, PAGE.sha256]);
    await pass(600_000);
    expect(files()).toHaveLength(2);
  });

  it("has one try, and then only the button", async () => {
    const { is, files } = await returned(() => refusal(503));
    chance(0.5, 0.5);
    is(false);
    await pass(600_000);
    expect(files()).toEqual([PAGE.sha256, OTHER.sha256]);
  });

  it("asks nothing when the server is away again by then, and once when it is back for good", async () => {
    const { is, files } = await returned(good);
    chance(0.5, 0.5);
    is(false);
    await pass(1_000);
    is(true);
    await pass(600_000);
    expect(files()).toEqual([]);
    is(false);
    await pass(600_000);
    expect(files()).toEqual([PAGE.sha256, OTHER.sha256]);
  });

  it("the button ends the wait, and there is no second request", async () => {
    const { is, files, button } = await returned(good);
    chance(0.5, 0.5);
    is(false);
    await pass(1_000);
    button()!.click();
    await pass(0);
    expect(files()).toEqual([PAGE.sha256]);
    await pass(600_000);
    expect(files()).toEqual([PAGE.sha256, OTHER.sha256]);
  });

  it("leaving ends the wait", async () => {
    const { is, files } = await returned(good);
    chance(0.5, 0.5);
    is(false);
    await pass(1_000);
    viewer!.destroy();
    await pass(600_000);
    expect(files()).toEqual([]);
  });

  it("files that failed together are not asked for together, where nobody knew that it was away", async () => {
    const { asked } = draw([PAGE, OTHER], () => refusal(0));
    chance(0.5, 0.25);
    await pass(6_900);
    expect(asked).toHaveBeenCalledTimes(2);
    await pass(200);
    expect(asked).toHaveBeenCalledTimes(3);
    expect(asked).toHaveBeenLastCalledWith(OTHER.sha256, OTHER.name, true);
    await pass(2_000);
    expect(asked).toHaveBeenCalledTimes(4);
    await pass(600_000);
    expect(asked).toHaveBeenCalledTimes(4);
  });

  it("a server that is back during that wait gets one request", async () => {
    const { asked } = draw([PAGE], () => refusal(0));
    await pass(1_000);
    chance(0.5);
    back();
    await pass(600_000);
    expect(asked).toHaveBeenCalledTimes(2);
  });
});

it("two pages in one artifact fail and come back each for itself", async () => {
  const tries: Record<string, number> = {};
  const link: Link = (sha) => {
    tries[sha] = (tries[sha] ?? 0) + 1;
    if (sha === OTHER.sha256) return refusal(404);
    return tries[sha] === 1 ? unanswered() : good(sha);
  };
  const { el } = draw([PAGE, OTHER], link);
  await pass(31_000);
  expect([...el.querySelectorAll(".cz-lost button")].map((b) => b.getAttribute("aria-label"))).toEqual([
    `Try again: ${PAGE.name}`,
    `Try again: ${OTHER.name}`,
  ]);
  await pass(600_000);
  expect(tries).toEqual({ [PAGE.sha256]: 2, [OTHER.sha256]: 1 });
  expect(el.querySelectorAll('[data-index="0"] iframe')).toHaveLength(1);
  expect(el.querySelector('[data-index="1"] .cz-unavailable')).not.toBeNull();
});

describe("Try again", () => {
  it("asks for a new link, says that it loads, keeps the focus and then gives it to what came", async () => {
    let answer = (_: string) => undefined as void;
    const held: Link = () => new Promise((yes) => (answer = yes));
    const link = vi
      .fn<Link>()
      .mockImplementationOnce(() => refusal(404))
      .mockImplementation(held);
    const { el, asked, lost, button } = draw([PAGE], link);
    await pass(0);
    const b = button()!;
    expect(b.textContent).toBe("Try again");
    expect(b.closest("[lang]")?.getAttribute("lang")).toBe("en");
    expect(el.querySelector(".cz-unavailable")?.getAttribute("role")).toBe("status");
    b.focus();
    b.click();
    b.click();
    expect(asked).toHaveBeenCalledTimes(2);
    expect(lost()).toBe("Loading…");
    expect(document.activeElement).toBe(b);
    answer("https://files.test/new");
    await pass(0);
    expect(el.querySelectorAll("iframe")).toHaveLength(1);
    expect(document.activeElement).toBe(el.querySelector(".cz-page"));
    expect(document.activeElement?.getAttribute("role")).toBe("group");
    expect(document.activeElement?.getAttribute("aria-label")).toBe(PAGE.name);
  });

  it("does not wait for a try of its own that hangs", async () => {
    const link = vi
      .fn<Link>()
      .mockImplementationOnce(() => refusal(0))
      .mockImplementationOnce(unanswered)
      .mockImplementation(good);
    const { el, button } = draw([PAGE], link);
    await pass(6_000);
    button()!.click();
    await pass(0);
    expect(el.querySelectorAll("iframe")).toHaveLength(1);
    await pass(60_000);
    expect(el.querySelectorAll("iframe")).toHaveLength(1);
    expect(el.querySelector(".cz-unavailable")).toBeNull();
  });
});

describe("what else is asked for again", () => {
  it("a picture, which comes back with its own element and its pins", async () => {
    const shot = { ...ref("./a.png", "image/webp"), preview_sha256: undefined };
    const { el, lost } = draw(
      [shot],
      vi
        .fn<Link>()
        .mockImplementationOnce(() => refusal(0))
        .mockImplementation(good),
    );
    await pass(0);
    expect(lost()).toBe("Can't load this image right now.");
    viewer!.setMarkers([{ id: "r1", label: "1", spot: { attachment: 0, x: 0.5, y: 0.5 } }]);
    await pass(5_000);
    expect(el.querySelector("img")?.getAttribute("src")).toBe(`https://files.test/${shot.sha256}`);
    expect(el.querySelectorAll(".cz-image .cz-marker")).toHaveLength(1);
    expect(lost()).toBeUndefined();
  });

  it("a video, with its player and its Download", async () => {
    const clip = ref("./v.mp4", "video/mp4");
    const { el, lost } = draw(
      [clip],
      vi
        .fn<Link>()
        .mockImplementationOnce(() => refusal(0))
        .mockImplementation(good),
    );
    await pass(0);
    expect(lost()).toBe("Can't load this video right now.");
    await pass(5_000);
    expect(el.querySelector("video")?.getAttribute("src")).toBe(`https://files.test/${clip.sha256}`);
    expect(el.querySelector(".cz-video-bar button")?.textContent).toBe("Download");
    expect(lost()).toBeUndefined();
  });

  it.each([
    ["./run.log", ".cz-text-file", "line"],
    ["./refunds.csv", ".cz-table-file", "a,b\n1,2"],
  ])("the preview of %s, whose card stays meanwhile", async (name, shown, text) => {
    const link = vi
      .fn<Link>()
      .mockImplementationOnce(() => refusal(0))
      .mockImplementation(good);
    const { el, asked } = draw([ref(name, "application/octet-stream")], link, { fetchText: async () => text });
    await pass(0);
    expect(el.querySelector(".cz-file")).not.toBeNull();
    expect(el.querySelector(shown)).toBeNull();
    await pass(5_000);
    expect(el.querySelectorAll(shown)).toHaveLength(1);
    expect(asked).toHaveBeenCalledTimes(2);
  });

  it("a drawing, which doesn't keep its first failure", async () => {
    const file = { sha256: "json", name: "map.excalidraw", size: 1, type: "application/json", drawing: { svg: "light", shapes: 1 } };
    const post = { id: "p", title: "Map", created_at: 1, attachments: [{ index: 0, file }] };
    vi.stubGlobal("fetch", async () => new Response('<svg xmlns="http://www.w3.org/2000/svg"/>'));
    vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:picture");
    const link = vi
      .fn<Link>()
      .mockImplementationOnce(() => refusal(0))
      .mockImplementation(good);
    const picture = drawing(post as never, false, link)!;
    await expect(picture.resolveFile("json")).rejects.toThrow();
    await expect(picture.resolveFile("json")).resolves.toBe("blob:picture");
  });
});
