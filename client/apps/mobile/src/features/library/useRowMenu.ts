import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import type { Managed } from "./ManageSheets";
import type { RowMenuActions } from "./RowMenuSheet";

/** What the screen around the library does for a row's menu. */
export interface RowMenuLinks {
  copyLink: (source: string, id: string) => void;
  access: (source: string, id: string) => void;
  share?: (source: string, id: string, title: string) => void;
}

/** What the menu of a row of this source does. */
export function useRowMenu(src: string, links: RowMenuLinks, manage: (m: Managed) => void): RowMenuActions {
  const { sources, toast } = useShell();
  const setPublished = (source: string, id: string, on: boolean) => {
    const client = sources.conns[source]?.client;
    if (!client) return;
    client.call(on ? "artifact-publish" : "artifact-unpublish", { params: { id } }).then(
      () => {
        void sources.library.reload(source);
        toast(on ? "Published again" : "Unpublished", () => setPublished(source, id, !on));
      },
      (e: unknown) => toast(errorText(e)),
    );
  };
  return {
    copyLink: (it) => links.copyLink(src, it.id),
    access: (it) => links.access(src, it.id),
    share: links.share ? (it) => links.share?.(src, it.id, it.title) : undefined,
    rename: (it) => manage({ source: src, item: it, action: "rename" }),
    remove: (it) => manage({ source: src, item: it, action: "delete" }),
    report: (it) => manage({ source: src, item: it, action: "report" }),
    publish: (it, on) => setPublished(src, it.id, on),
    star: (it, on) => {
      if (it.author !== "shared" && !it.shared_url) void sources.library.star(src, it.id, on);
    },
    toast: (t) => toast(t),
  };
}
