// A drawing uses the ordinary picture viewer, including its zoom and pin coordinates.
import type { PostView } from "@cadenza/app-transport/api";
import { stripExternal } from "./blocks/svgsafe.ts";

export function drawing(
  post: PostView,
  dark: boolean,
  resolve: (hash: string, name?: string) => Promise<string>,
  render?: () => Promise<string>,
) {
  const source = post.attachments.find((a) => a.file?.drawing || (render && a.file?.name.toLowerCase().endsWith(".excalidraw")));
  const info = source?.file?.drawing;
  if (!source?.file) return;
  const hash = (dark && info?.svg_dark) || info?.svg;
  const png = info?.png ? post.attachments.find((a) => a.file?.sha256 === info.png) : undefined;
  if (!hash && !render) return;
  const picture = {
    ...(png ?? source),
    file: {
      ...(png?.file ?? source.file),
      name: post.seq ? `${post.title} · version ${post.seq}` : post.title,
      drawingAlt: post.summary,
      type: "image/png",
    },
  };
  const attachments = post.attachments.filter((a) => a !== source || !png).map((a) => (a === (png ?? source) ? picture : a));
  let pending: Promise<string> | undefined;
  let url: string | undefined;
  let closed = false;
  async function load() {
    const svg = hash
      ? await fetch(await resolve(hash)).then((r) => {
          if (!r.ok) throw Error();
          return r.text();
        })
      : await render?.();
    if (!svg) throw Error();
    const doc = new DOMParser().parseFromString(svg, "image/svg+xml");
    if (doc.documentElement.localName !== "svg" || closed) throw Error();
    stripExternal(doc);
    url = URL.createObjectURL(new Blob([new XMLSerializer().serializeToString(doc.documentElement)], { type: "image/svg+xml" }));
    return url;
  }
  return {
    attachments,
    resolveFile: (id: string, name?: string) =>
      id === picture.file.sha256
        ? (pending ??= load().catch((e) => {
            if (!png?.file) throw e;
            return resolve(id, png.file.name);
          }))
        : resolve(id, name),
    close: () => {
      closed = true;
      if (url) URL.revokeObjectURL(url);
    },
  };
}
