// Operations offered by the artifact around this version, not by the viewer itself.
import { S } from "@cadenza/strings";
import { useServices } from "../../../app/services.tsx";
import { versionOnScreen } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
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
  open: (start: Start) => void;
} | null>(null);

export function useDrawingActions(view: ThreadView | undefined, round: number, edit: boolean, filesOf: () => Promise<string | undefined>) {
  const { resolveFile, toaster } = useServices();
  const [start, open] = useState<Start>();
  const post = view?.posts[round];
  const t = view?.thread;
  const file = post?.attachments.find((a) => a.file?.name.toLowerCase().endsWith(".excalidraw"))?.file;
  const convert = useFeature("drawings", (t?.kind === "upload" && !!file) || !!post?.attachments.some((a) => a.template));
  const newest = Math.max(1, versionOnScreen(view?.posts ?? []));
  const shownVersion = Math.max(1, versionOnScreen(view?.posts ?? [], post?.id));
  const latest = newest === shownVersion;
  const actions = {
    id: t?.id ?? "",
    title: t?.title ?? "",
    version: shownVersion,
    edit,
    drawing: t?.kind === "drawing",
    note: t?.kind === "canvas" && latest,
    convert,
    open,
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
        ? () => open({ id: actions.id, title: actions.title, version: shownVersion, file: sceneFile, resolve })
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
