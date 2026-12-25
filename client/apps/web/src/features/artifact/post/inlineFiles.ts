import { dropPictureSpace, pictureSpace } from "@cadenza/app-state";
import type { AttachmentView } from "@cadenza/app-transport/api";

type FileRef = NonNullable<AttachmentView["file"]>;

/** How the server names an attached file in a canvas's text; older canvases keep the bare file name. */
const FILE_SCHEME = "cadenza-file:";

/** The attached files a canvas's text names in an image (`![](promo-after.png)`), by name. */
export function inlineNames(html: string): Set<string> {
  const out = new Set<string>();
  for (const m of html.matchAll(/<img\s[^>]*src="([^"]+)"/gi)) {
    const src = m[1] ?? "";
    if (src.startsWith(FILE_SCHEME)) out.add(src);
    else if (!/^(?:[a-z]+:|\/)/i.test(src)) out.add(decodeURIComponent(src));
  }
  return out;
}

/**
 * Puts a canvas's attached files where its text names them: images and a video's player through the signed link,
 * and a download link for everything but images. The server's sanitized HTML keeps the file name as the image's src.
 */
export async function placeInlineFiles(
  root: HTMLElement,
  files: FileRef[],
  resolve: (sha256: string, name: string) => Promise<string>,
): Promise<void> {
  const byName = new Map(files.flatMap((f) => [[f.name, f] as const, [FILE_SCHEME + f.sha256, f] as const]));
  const images = [...root.querySelectorAll<HTMLImageElement>("img[data-file], img[src]")].flatMap((img) => {
    const src = img.dataset.file ?? img.getAttribute("src") ?? "";
    const f = byName.get(src.startsWith(FILE_SCHEME) ? src : decodeURIComponent(src));
    return f ? [{ img, f }] : [];
  });
  // Every picture's place is kept before the first link is asked for.
  for (const { img, f } of images) {
    if (!f.type.startsWith("image/")) continue;
    img.classList.add("cz-inline-img");
    for (const [side, px] of Object.entries(pictureSpace(f))) img.setAttribute(side, px);
  }
  for (const { img, f } of images) {
    const url = await resolve(f.sha256, f.name).catch(() => "");
    if (!url) {
      dropPictureSpace(img);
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
    }
  }
}
