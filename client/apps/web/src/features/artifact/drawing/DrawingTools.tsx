// The drawing editor and the action that opens it.
import { Suspense, useContext, type ContextType } from "react";
import type { FileRef } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { lazy } from "../../../app/lazy.ts";
import { navigate, PathBase, artifactPath } from "../../../app/router.tsx";
import { useFileLinks } from "../member/useMembership.ts";
import type { DrawingActions } from "./actions.ts";
import type { Start } from "./session.ts";
const Editor = lazy(() => import("./DrawingEditor.tsx"));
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
      {start && (
        <Suspense fallback={null}>
          <Editor start={start} denied={!!start.id && !edit} owner={owner} close={finish} />
        </Suspense>
      )}
      {file && kind === "upload" && actions.convert && (
        <button type="button" className="cz-link" onClick={() => open({ title: title + " (drawing)", file, resolve })}>
          {S.drawing.convert}
        </button>
      )}
    </>
  );
}
