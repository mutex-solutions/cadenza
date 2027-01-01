// A drawing uses the ordinary picture viewer, including its zoom and pin coordinates.
import { isDrawingFile } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { drawingJoins } from "./drawingJoins.ts";
import { stripExternal } from "./blocks/svgsafe.ts";

/** The white sheet under the shapes, which the editor draws first. */
function lay(svg: Element, paper: string): void {
  const sheet = svg.querySelector(":scope > rect");
  const size = ["width", "height"].map((name) => sheet?.getAttribute(name)).join(" ");
  if (svg.getAttribute("viewBox") === `0 0 ${size}`) sheet?.setAttribute("fill", paper);
}

/** In bytes: a larger file isn't loaded only to say what is joined in it. */
const MAX_SCENE = 512 * 1024;

/** paper: what the dark picture lies on, as the colour its filter makes the theme's from. */
export function drawing(
  post: PostView,
  dark: boolean,
  resolve: (hash: string, name?: string, again?: boolean) => Promise<string>,
  render?: () => Promise<string>,
  paper?: string,
) {
  const source = post.attachments.find((a) => a.file?.drawing || (render && a.file && isDrawingFile(a.file)));
  const scene = source?.file;
  if (!scene) return;
  const info = scene.drawing;
  const hash = (dark && info?.svg_dark) || info?.svg;
  const png = info?.png ? post.attachments.find((a) => a.file?.sha256 === info.png) : undefined;
  if (!hash && !render) return;
  const joins = async () => {
    const r = await fetch(await resolve(scene.sha256, scene.name));
    return r.ok ? drawingJoins(await r.json()) : "";
  };
  // The place kept for it is the drawing's own size: the PNG is drawn sharper than that.
  const [, , width, height] = (info?.box ?? []).map(Math.round);
  const picture = {
    ...(png ?? source),
    file: {
      ...(png?.file ?? scene),
      ...(width && height ? { width, height } : {}),
      name: post.seq ? `${post.title} · version ${post.seq}` : post.title,
      drawingAlt: post.summary,
      ...(isDrawingFile(scene) && scene.size <= MAX_SCENE ? { joins } : {}),
      type: "image/png",
    },
  };
  const attachments = post.attachments.filter((a) => a !== source || !png).map((a) => (a === (png ?? source) ? picture : a));
  let pending: Promise<string> | undefined;
  let url: string | undefined;
  let closed = false;
  async function load(again?: boolean) {
    const svg = hash
      ? await fetch(await (again ? resolve(hash, undefined, true) : resolve(hash))).then((r) => {
          if (!r.ok) throw Object.assign(Error(), { status: r.status });
          return r.text();
        })
      : await render?.();
    if (!svg) throw Error();
    const doc = new DOMParser().parseFromString(svg, "image/svg+xml");
    if (doc.documentElement.localName !== "svg" || closed) throw Error();
    stripExternal(doc);
    if (dark && paper) lay(doc.documentElement, paper);
    url = URL.createObjectURL(new Blob([new XMLSerializer().serializeToString(doc.documentElement)], { type: "image/svg+xml" }));
    return url;
  }
  return {
    attachments,
    resolveFile: (id: string, name?: string, again?: boolean) => {
      if (id !== picture.file.sha256) return resolve(id, name, again);
      return (pending ??= load(again)
        .catch((e) => {
          if (!png?.file) throw e;
          return resolve(id, png.file.name, again);
        })
        // The next one to ask tries anew.
        .catch((e) => {
          pending = undefined;
          throw e;
        }));
    },
    close: () => {
      closed = true;
      if (url) URL.revokeObjectURL(url);
    },
  };
}
