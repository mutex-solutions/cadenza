// Use the post viewer for the server-rendered page. Unsaved files resolve only within this response.
import { useEffect, useRef } from "react";
import type { PagePreview } from "@cadenza/app-transport/api";
import { renderPost } from "@cadenza/viewer";
import { useServices } from "../../app/services.tsx";
import { chosenFile, unsavedLinks } from "./chosenFiles.ts";
export function Preview({ preview }: { preview: PagePreview }) {
  const root = useRef<HTMLDivElement>(null);
  const { resolveFile } = useServices();
  useEffect(() => {
    if (!root.current) return;
    const viewer = renderPost(root.current, [{ index: 0, data: preview.view }], {
      pageFrame: "/page-frame.html",
      resolveFile: unsavedLinks(resolveFile),
      localFile: chosenFile,
      followsLook: true,
      ...(preview.html ? { inlineHtml: preview.html } : {}),
    });
    return () => viewer.destroy();
  }, [preview, resolveFile]);
  return <div ref={root} className="sample-page" />;
}
