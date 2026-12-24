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
 * Puts a canvas's attached files where its text names them: images through the signed link, others as a
 * download link. The server's sanitized HTML keeps the file name as the image's src.
 */
export async function placeInlineFiles(
  root: HTMLElement,
  files: FileRef[],
  resolve: (sha256: string, name: string) => Promise<string>,
): Promise<void> {
  const byName = new Map(files.flatMap((f) => [[f.name, f] as const, [FILE_SCHEME + f.sha256, f] as const]));
  for (const img of [...root.querySelectorAll<HTMLImageElement>("img[data-file], img[src]")]) {
    const src = img.dataset.file ?? img.getAttribute("src") ?? "";
    const f = byName.get(src.startsWith(FILE_SCHEME) ? src : decodeURIComponent(src));
    if (!f) continue;
    const url = await resolve(f.sha256, f.name).catch(() => "");
    if (!url) continue;
    if (f.type.startsWith("image/")) {
      img.src = url;
      img.classList.add("cz-inline-img");
    } else {
      const a = root.ownerDocument.createElement("a");
      a.href = url;
      a.textContent = f.name;
      a.className = "cz-inline-file";
      a.setAttribute("download", f.name);
      img.replaceWith(a);
    }
  }
}
