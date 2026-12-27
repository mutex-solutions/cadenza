// The drawing editor and the action that opens it.
import { useContext, type ContextType } from "react";
import type { FileRef } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { EditorWindow } from "./EditorWindow.tsx";
import { navigate, PathBase, artifactPath } from "../../../app/router.tsx";
import { useFileLinks } from "../member/useMembership.ts";
import type { DrawingActions } from "./actions.ts";
import type { Start } from "./session.ts";

interface Props {
  actions: NonNullable<ContextType<typeof DrawingActions>>;
  start?: Start;
  kind: string;
  file?: FileRef;
  owner?: string;
  close: (share?: boolean) => void;
}
export function DrawingTools({ actions, start, kind, file, owner, close }: Props) {
  const resolve = useFileLinks();
  const base = useContext(PathBase);
  const { id, title, open, edit } = actions;
  function finish(saved?: string, share?: boolean) {
    if (saved && saved !== id) navigate(base + artifactPath(saved) + (share ? "?do=share" : ""));
    else close(share);
  }
  return (
    <>
      {start && <EditorWindow start={start} denied={!!start.id && !edit} owner={owner} close={finish} />}
      {file && kind === "upload" && actions.convert && (
        <button type="button" className="cz-btn draw-convert" onClick={() => open({ title: title + " (drawing)", file, resolve })}>
          {S.drawing.convert}
        </button>
      )}
    </>
  );
}
