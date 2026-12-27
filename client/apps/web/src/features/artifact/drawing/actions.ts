// Operations offered by the artifact around this version, not by the viewer itself.
import { S } from "@cadenza/strings";
import { useServices } from "../../../app/services.tsx";
import { versionOnScreen } from "@cadenza/app-state";
import type { FileRef, ThreadView } from "@cadenza/app-transport/api";
import { useFeature } from "../../../app/useFeature.ts";
import { createContext, useState } from "react";
import type { Start } from "./session.ts";
export const DrawingActions = createContext<{
  id: string;
  version: number;
  title: string;
  edit: boolean;
  drawing: boolean;
  note: boolean;
  convert: boolean;
  /** Opened from a .cadenza file. */
  opened: boolean;
  /** What a drawing made from this is called: the second one has a number. */
  copyTitle: () => string;
  open: (start: Start) => void;
  /** The newest drawing on the server, or the one of this name in a note: the page can still show this browser's copy. */
  fresh: (name?: string) => Start["fresh"];
} | null>(null);

const isScene = (name: string) => name.toLowerCase().endsWith(".excalidraw");

/** Whether these are what an exported drawing holds: its picture, its shapes, then the photos inside. */
export function isExported(attachments: { file?: FileRef }[]): boolean {
  const [picture, shapes, ...photos] = attachments.map((a) => a.file);
  const isPicture = (f?: FileRef) => !!f?.type.startsWith("image/");
  return isPicture(picture) && !!shapes && isScene(shapes.name) && photos.every(isPicture);
}

/** The newest version with a drawing in it. */
function newestDrawing(view: ThreadView | undefined, name?: string) {
  for (const { id, attachments } of view?.posts.toReversed() ?? []) {
    const file = attachments.find((a) => a.file && isScene(a.file.name) && (!name || a.file.name === name))?.file;
    if (file) return { file, version: Math.max(1, versionOnScreen(view?.posts ?? [], id)) };
  }
}

export function useDrawingActions(view: ThreadView | undefined, round: number, edit: boolean, filesOf: () => Promise<string | undefined>) {
  const { client, library, resolveFile, toaster } = useServices();
  const [start, open] = useState<Start>();
  const post = view?.posts[round];
  const t = view?.thread;
  const file = post?.attachments.find((a) => a.file && isScene(a.file.name))?.file;
  const convert = useFeature("drawings", (t?.kind === "upload" && !!file) || !!post?.attachments.some((a) => a.template));
  const newest = Math.max(1, versionOnScreen(view?.posts ?? []));
  const shownVersion = Math.max(1, versionOnScreen(view?.posts ?? [], post?.id));
  const latest = newest === shownVersion;
  const id = t?.id ?? "";
  const fresh = (name?: string) => async () => {
    // Not through the store: it gives its own copy when another read of this began after this one.
    return newestDrawing(await client.call("thread-view", { params: { id } }), name);
  };
  const title = t?.title ?? "";
  const copyTitle = () => {
    const taken = new Set(library.getState().items.map((it) => it.title));
    let name = `${title} (drawing)`;
    for (let n = 2; taken.has(name); n++) name = `${title} (drawing ${n})`;
    return name;
  };
  const actions = {
    id,
    title,
    version: shownVersion,
    edit,
    drawing: t?.kind === "drawing",
    note: t?.kind === "canvas" && latest,
    convert,
    opened: !!view?.origin,
    copyTitle,
    open,
    fresh,
  };
  const sceneFile = actions.drawing && file;
  const resolve = async (hash: string) => resolveFile(hash, undefined, await filesOf());
  return {
    newest,
    shownVersion,
    tools: { actions, start, file, kind: t?.kind ?? "" },
    close: () => open(undefined),
    edit:
      sceneFile && edit && latest
        ? () => open({ id: actions.id, title: actions.title, version: shownVersion, file: sceneFile, resolve, fresh: fresh() })
        : undefined,
    download: sceneFile
      ? async () => {
          try {
            const scene = await import("./scene.ts");
            scene.download(await scene.readScene(sceneFile, resolve));
          } catch {
            toaster.show(S.drawing.failed);
          }
        }
      : undefined,
  };
}
