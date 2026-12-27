// Opened pictures and videos on a copy's page (/p/, /s/): those in its text, and what is left when it is taken away.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderPost } from "./core.ts";
import { setLazyLoaders } from "./lazy.ts";
import { openMedia } from "./lazy/media.ts";
import { bootPage, watchPage } from "./page.ts";
import { dialog, file, installPictures, open, shown } from "./test/pictures.ts";
import { flush } from "./test/setup.ts";
import type { FileRef, MediaModule } from "./types.ts";

beforeEach(installPictures);
afterEach(() => {
  document.body.replaceChildren();
  vi.restoreAllMocks();
});

const json = (id: string, files: FileRef[]) =>
  `<script type="application/json" id="${id}">${JSON.stringify(files.map((f, index) => ({ index, file: f })))}</script>`;
function page(text: string, inText: FileRef[], below: FileRef[] = []): void {
  document.body.innerHTML =
    `<main><section class="summary">${text}</section><div id="cz-view" data-base="/s/a" data-copy="c_1" hidden></div>` +
    `${json("cz-post", below)}${json("cz-placed", inText)}<div id="cz-fallback"></div></main>`;
}
const img = (name: string) => `<img src="/s/a/files/${name}" alt="The ${name}">`;
const clip = file("clip.mp4", "video/mp4");

describe("the text's own pictures and videos", () => {
  it("open over the page when the copy has nothing else", async () => {
    page(`<p>${img("a.png")}</p><p><a href="https://e.com">${img("b.png")}</a></p>`, [file("a.png"), file("b.png")]);
    expect(bootPage(document, renderPost)).toBe(true);
    // One in a link stays the link's.
    expect(document.querySelectorAll("[data-opens]")).toHaveLength(1);
    document.querySelector<HTMLElement>("main img")!.click();
    await flush();
    expect(shown().getAttribute("aria-label")).toBe("Picture: The a.png");
  });

  it("open as one set, in the text's order, and are not drawn again below", async () => {
    page(`<p>${img("a.png")}<video src="/s/a/files/clip.mp4" controls></video><a href="/s/a/files/clip.mp4">clip.mp4</a></p>`, [
      clip,
      file("a.png"),
    ]);
    document.querySelector("main")!.lang = "vi";
    bootPage(document, renderPost);
    expect([...document.querySelectorAll("[data-opens]")].map((item) => item.closest("[lang]")?.getAttribute("lang"))).toEqual([
      "en",
      "en",
    ]);
    const video = document.querySelector("video")!;
    expect(video.controls).toBe(false);
    expect(document.querySelectorAll("main img, main video")).toHaveLength(2);
    await open(1);
    expect(shown().getAttribute("aria-label")).toBe("Video 2 of 2: clip.mp4");
  });

  it("a video plays in the text when the code for it can't be loaded", async () => {
    setLazyLoaders({ media: () => Promise.reject(new Error("offline")) } as Parameters<typeof setLazyLoaders>[0]);
    page(`<video src="/s/a/files/clip.mp4" controls></video>`, [clip]);
    bootPage(document, renderPost);
    await open();
    expect(document.querySelector("video")!.controls).toBe(true);
    expect(document.querySelector("[data-opens]")).toBeNull();
  });
});

describe("a copy that is taken away while a picture is open", () => {
  type Listener = (e: MessageEvent) => void;
  const hears = () => {
    let change: Listener = () => undefined;
    const reload = vi.fn();
    const addEventListener = (type: string, f: Listener) => void (type === "change" && (change = f));
    watchPage(document, () => ({ readyState: 1, close: () => undefined, addEventListener }), reload);
    return { reload, say: (kind: string) => change(new MessageEvent("change", { data: JSON.stringify({ kind, ref: "c_1" }) })) };
  };

  for (const kind of ["copy.taken_back", "shared.changed"])
    for (const f of [file("a.png"), clip])
      it(`${kind} takes the open ${f.name} along`, async () => {
        page("", [], [f]);
        bootPage(document, renderPost);
        await flush();
        const { say, reload } = hears();
        await open();
        expect(dialog()).not.toBeNull();
        say(kind);
        expect(document.querySelector(".cz-over")).toBeNull();
        expect(document.querySelector("img, video")).toBeNull();
        expect(reload).toHaveBeenCalledTimes(kind === "shared.changed" ? 1 : 0);
      });

  it("opens nothing when the viewer comes after that", async () => {
    let come = (_: MediaModule) => undefined as void;
    setLazyLoaders({ media: () => new Promise<MediaModule>((r) => (come = r)) } as Parameters<typeof setLazyLoaders>[0]);
    page("", [], [file("a.png")]);
    bootPage(document, renderPost);
    await flush();
    const { say } = hears();
    await open();
    say("copy.taken_back");
    come({ openMedia });
    await flush();
    expect(document.querySelector(".cz-over")).toBeNull();
    expect(document.querySelector("h1")?.textContent).toBe("This was taken back");
  });
});
