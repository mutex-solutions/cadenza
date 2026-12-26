/** The core's side of opened pictures: which ones form a set, and where a comment on one belongs on the page. */
import { PICTURES } from "@cadenza/strings";
import type { FileRef } from "@cadenza/app-transport/api";
import { h } from "./dom.ts";
import { loadMedia } from "./lazy.ts";
import { fromPicture, onPicture } from "./spots.ts";
import type { LooseFile, Marker, MediaHost, MediaItem, MediaView, Opener, Spot, ViewerOptions } from "./types.ts";

/** Where an item belongs in the post, as a comment on it names it. */
type Home = Pick<Spot, "attachment" | "block" | "quote">;

const isVideo = (f: FileRef) => f.type.startsWith("video/");

/** A button on the page opens box: the picture itself, or the one on a video. */
const buttonOf = (box: HTMLElement) => box.querySelector<HTMLElement>("[data-opens]") ?? box;

function captionOf(box: HTMLElement): string {
  const own = box.closest("figure")?.querySelector("figcaption")?.textContent ?? "";
  const side = sideOf(box);
  return side && own ? `${side}: ${own}` : side || own;
}

/** Which picture of a before and after pair box is. */
function sideOf(box: HTMLElement): string {
  if (box.classList.contains("cz-compare-before")) return "Before";
  return box.classList.contains("cz-compare-after") ? "After" : "";
}

/** The block's name, without the comments that may stand beside it. */
const labelOf = (slot: HTMLElement | null) => slot?.querySelector(":scope > h3")?.firstChild?.textContent ?? "";

function homeOf(box: HTMLElement): Home | undefined {
  const section = box.closest<HTMLElement>(".cz-attachment");
  if (!section) return undefined;
  const block = box.closest<HTMLElement>(".cz-slot")?.dataset.slot;
  const nth = box.closest<HTMLElement>(".cz-gallery-item")?.dataset.item;
  const caption = captionOf(box);
  const quote = nth ? `Image ${nth}${caption ? `: ${caption}` : ""}` : sideOf(box);
  return { attachment: Number(section.dataset.index), ...(block ? { block } : {}), ...(quote ? { quote } : {}) };
}

/** Whether the comment at spot is on the item at home. One that doesn't say which picture it means is on the first. */
function isAt(spot: Spot, home: Home): boolean {
  if (spot.attachment !== home.attachment || (spot.block ?? "") !== (home.block ?? "")) return false;
  const nth = /^Image (\d+)/.exec(home.quote ?? "")?.[1];
  if (nth) return (/^Image (\d+)/.exec(spot.quote ?? "")?.[1] ?? "1") === nth;
  return !/^(Before|After)$/.test(spot.quote ?? "") || spot.quote === home.quote;
}

export class PostOpener implements Opener {
  private readonly doc: Document;
  private readonly opts: ViewerOptions;
  private readonly host: MediaHost;
  private readonly boxes = new Map<HTMLElement, FileRef>();
  private markers: Marker[] = [];
  private view: MediaView | undefined;
  /** Counts what was asked for: only the last one opens, and none after the post is gone. */
  private asked = 0;

  constructor(doc: Document, opts: ViewerOptions, host: MediaHost) {
    this.doc = doc;
    this.opts = opts;
    this.host = host;
  }

  add(box: HTMLElement, file: FileRef): void {
    this.boxes.set(box, file);
  }

  prepare(): void {
    loadMedia().catch(() => undefined);
  }

  open(box: HTMLElement, without: () => void): void {
    const slot = box.closest(".cz-slot");
    const set = [...this.boxes].filter(([b]) => b.closest(".cz-slot") === slot && b.isConnected);
    // As the page shows them, not as they were drawn.
    set.sort(([a], [b]) => (a.compareDocumentPosition(b) & 4 /* FOLLOWING */ ? -1 : 1));
    const items = set.map(([b, file]) => ({
      file,
      video: isVideo(file),
      title: labelOf(b.closest<HTMLElement>(".cz-slot")) || file.name,
      caption: captionOf(b),
      el: b,
    }));
    this.start(
      items,
      set.findIndex(([b]) => b === box),
      (item) => item.el && homeOf(item.el),
      without,
    );
  }

  openFiles(files: LooseFile[], at: number, without?: () => void): void {
    const items = files.map((f) => ({
      file: f.file,
      video: isVideo(f.file),
      title: f.file.name,
      caption: f.caption ?? "",
      ...(f.el ? { el: f.el } : {}),
    }));
    const home = (item: MediaItem): Home | undefined => {
      const attachment = files[items.indexOf(item)]?.attachment;
      return attachment === undefined ? undefined : { attachment };
    };
    const openIt = () => {
      const file = files[at]?.file;
      if (file) void this.opts.resolveFile(file.sha256, file.name).then((url) => this.opts.openLink?.(url));
    };
    this.start(items, at, home, without ?? openIt);
  }

  private start(items: MediaItem[], at: number, home: (item: MediaItem) => Home | undefined, without: () => void): void {
    const mine = ++this.asked;
    const { host } = this;
    const comment = host.comment;
    const show = ({ openMedia }: Awaited<ReturnType<typeof loadMedia>>) => {
      if (mine !== this.asked || this.view || !items[at]) return;
      this.view = openMedia({
        doc: this.doc,
        items,
        at,
        host,
        resolve: (item) => this.opts.resolveFile(item.file.sha256, item.file.name),
        pins: (item) => {
          const on = home(item);
          return on
            ? this.markers.flatMap((m) => (isAt(m.spot, on) ? [{ ...onPicture(item.el, m.spot), id: m.id, label: m.label }] : []))
            : [];
        },
        nextPin: () => String(this.markers.length + 1),
        ...(comment && items.some(home)
          ? {
              comment: (item, place) => {
                const on = home(item);
                return on ? comment({ ...on, ...fromPicture(item.el, place) }) : Promise.resolve();
              },
            }
          : {}),
        openPin: (id) => this.opts.onMarkerClick?.(id),
        closed: (last) => {
          this.view = undefined;
          const from = last.el;
          if (!from) return;
          from.scrollIntoView?.({ block: "nearest", inline: "nearest" });
          buttonOf(from).focus({ preventScroll: true });
        },
      });
    };
    loadMedia().then(show, () => mine === this.asked && without());
  }

  setMarkers(markers: Marker[]): void {
    this.markers = markers;
    this.view?.refresh();
  }

  destroy(): void {
    this.asked++;
    this.view?.close();
    this.boxes.clear();
  }
}

/** Makes a picture on the page a button that opens it: by a press, Enter or Space. */
export function opensPicture(img: HTMLElement, name: string, open: () => void): void {
  img.addEventListener("click", open);
  for (const [k, v] of Object.entries({
    "data-opens": "",
    tabindex: "0",
    lang: "en",
    role: "button",
    "aria-haspopup": "dialog",
    "aria-label": PICTURES.open(name),
  }))
    img.setAttribute(k, v);
  img.addEventListener("keydown", (e) => {
    if (e.key !== "Enter" && e.key !== " ") return;
    e.preventDefault();
    e.stopPropagation();
    open();
  });
}

/**
 * Puts a button over a video on the page and takes its player away: open shows it over the page, or calls what it is
 * given, which plays it in its place. Gives the box both are in, where the video was.
 */
export function opensVideo(v: HTMLVideoElement, name: string, open: (without: () => void) => void): HTMLElement {
  const doc = v.ownerDocument;
  const box = h(doc, "div", { class: "cz-video-box" });
  const play = playButton(doc, name, () =>
    open(() => {
      play.remove();
      v.controls = true;
      v.play().catch(() => undefined);
    }),
  );
  v.controls = false;
  v.replaceWith(box);
  box.append(v, play);
  // The button is as wide as the video.
  v.addEventListener("loadedmetadata", () => {
    if (v.videoWidth) box.style.maxWidth = `${v.videoWidth}px`;
  });
  return box;
}

/** The button over a video on the page, which has no player of its own there. */
function playButton(doc: Document, name: string, open: () => void): HTMLButtonElement {
  const b = h(doc, "button", {
    class: "cz-play",
    attrs: { lang: "en", type: "button", "data-opens": "", "aria-haspopup": "dialog", "aria-label": PICTURES.play(name) },
  });
  b.addEventListener("click", open);
  return b;
}
