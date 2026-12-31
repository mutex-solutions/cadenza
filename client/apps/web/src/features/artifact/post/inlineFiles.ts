import { dropPictureSpace, keepPictureSpace, MAX_IMAGE_SIDE } from "@cadenza/app-state";
import type { AttachmentView } from "@cadenza/app-transport/api";
import { opensPicture, opensVideo } from "@cadenza/viewer";

type FileRef = NonNullable<AttachmentView["file"]>;

/** drawn: a drawing's picture, made on this page. */
type InlineFile = FileRef & { drawn?: boolean };

/** A picture or video of the text, and where it is. */
type Placed = { file: FileRef; el: HTMLElement; caption: string };

/** How the server names an attached file in a canvas's text; older canvases keep the bare file name. */
const FILE_SCHEME = "cadenza-file:";

/** The file name an image's address stands for, where a space is "%20". */
function nameIn(src: string): string {
  try {
    return decodeURIComponent(src);
  } catch {
    // A stray % is part of the name.
    return src;
  }
}

/** The attached files a canvas's text names in an image (`![](promo-after.png)`), by name. */
export function inlineNames(html: string): Set<string> {
  const out = new Set<string>();
  for (const m of html.matchAll(/<img\s[^>]*src="([^"]+)"/gi)) {
    const src = m[1] ?? "";
    if (src.startsWith(FILE_SCHEME)) out.add(src);
    else if (!/^(?:[a-z]+:|\/)/i.test(src)) out.add(nameIn(src));
  }
  return out;
}

/**
 * Puts a canvas's attached files where its text names them: images and a video's player through the signed link,
 * and a download link for everything but images. A press on a picture or video calls open with all of them, and with what plays a video in its place where that can't be. The server's sanitized HTML keeps the file name as the image's src.
 */
export async function placeInlineFiles(
  root: HTMLElement,
  files: InlineFile[],
  resolve: (sha256: string, name: string) => Promise<string>,
  open?: (all: Placed[], at: number, without?: () => void) => void,
): Promise<void> {
  const byName = new Map(files.flatMap((f) => [[f.name, f] as const, [FILE_SCHEME + f.sha256, f] as const]));
  const images = [...root.querySelectorAll<HTMLImageElement>("img[data-file], img[src]")].flatMap((img) => {
    const src = img.dataset.file ?? img.getAttribute("src") ?? "";
    const f = byName.get(src.startsWith(FILE_SCHEME) ? src : nameIn(src));
    return f ? [{ img, f }] : [];
  });
  // One inside a link stays the link's.
  const opens = open
    ? images
        .filter(({ img, f }) => /^(image|video)\//.test(f.type) && !img.closest("a"))
        .map(({ img, f }): Placed => ({ file: f, el: img, caption: img.alt }))
    : [];
  for (const [i, { file, el, caption }] of opens.entries())
    if (file.type.startsWith("image/")) opensPicture(el, caption || file.name, () => open?.(opens, i));
  // Every picture's place is kept before the first link is asked for.
  for (const { img, f } of images) {
    if (!f.type.startsWith("image/")) continue;
    img.classList.add("cz-inline-img");
    // A capped preview gives only the proportion. Use it when even the preview fills the column.
    if (f.drawn && f.height === MAX_IMAGE_SIDE && f.width && f.width < (img.parentElement?.clientWidth ?? 0)) continue;
    keepPictureSpace(img, f);
  }
  for (const { img, f } of images) {
    const url = await resolve(f.sha256, f.name).catch(() => "");
    if (!url) {
      // What is under a drawing stays where it is, with its picture or without.
      if (!f.drawn) dropPictureSpace(img);
      continue;
    }
    if (f.type.startsWith("image/")) {
      img.addEventListener("load", () => dropPictureSpace(img), { once: true });
      img.src = url;
    } else {
      const a = root.ownerDocument.createElement("a");
      a.href = url;
      a.textContent = f.name;
      a.className = "cz-inline-file";
      a.setAttribute("download", f.name);
      img.replaceWith(a);
      if (!f.type.startsWith("video/")) continue;
      const v = root.ownerDocument.createElement("video");
      v.controls = v.playsInline = true;
      v.preload = "metadata";
      v.src = url;
      v.className = "cz-inline-img";
      v.setAttribute("aria-label", f.name);
      a.before(v);
      const at = opens.findIndex((p) => p.el === img);
      const placed = opens[at];
      if (placed) placed.el = opensVideo(v, f.name, (without) => open?.(opens, at, without));
    }
  }
}
