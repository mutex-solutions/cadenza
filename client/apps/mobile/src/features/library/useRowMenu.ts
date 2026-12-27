import { isOriginal, setPublished } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { useRemoveReceived } from "../shared/useRemoveReceived";
import type { Managed } from "./ManageSheets";
import type { RowMenuActions } from "./RowMenuSheet";
import { starSaid } from "./starSaid";
import { useSetArchived } from "./useArchived";

/** What the screen around the library does for a row's menu. */
export interface RowMenuLinks {
  copyLink: (source: string, id: string) => void;
  access: (source: string, id: string) => void;
  share?: (source: string, id: string, title: string, kind: string) => void;
}

/** What the menu of a row of this source does; `received` is a copy someone sent you. */
export function useRowMenu(src: string, links: RowMenuLinks, manage: (m: Managed) => void, received = false): RowMenuActions {
  const { sources, toast } = useShell();
  const setArchived = useSetArchived();
  const removeReceived = useRemoveReceived(received ? sources.conns[src]?.client : undefined, src);
  const publish = (source: string, id: string, on: boolean) => {
    const client = sources.conns[source]?.client;
    if (!client) return;
    const changed = () => void sources.library.reload(source);
    const failed = (e: unknown) => {
      changed(); // agents are out also when a page could not be closed
      toast(errorText(e));
    };
    setPublished(client, id, on).then((said) => {
      changed();
      toast(said.text, () => void said.undo().then(changed, failed), said.ms);
    }, failed);
  };
  return {
    copyLink: (it) => links.copyLink(src, it.id),
    access: (it) => links.access(src, it.id),
    share: links.share ? (it) => links.share?.(src, it.id, it.title, it.kind) : undefined,
    archive: (it) => setArchived(src, it.id, it.status !== "archived"),
    rename: (it) => manage({ source: src, item: it, action: "rename" }),
    remove: (it) => manage({ source: src, item: it, action: "delete" }),
    report: (it) => manage({ source: src, item: it, action: "report" }),
    leave: (it) => manage({ source: src, item: it, action: "leave" }),
    removeReceived: removeReceived && ((it) => void removeReceived(it.id, it.title)),
    publish: (it, on) => publish(src, it.id, on),
    star: (it, on) => {
      if ((it.author === "shared" && !isOriginal(it)) || it.shared_url) return;
      void sources.library.star(src, it.id, on).then((end) => {
        const said = starSaid(on, end);
        if (said) toast(said);
      });
    },
    toast: (t) => toast(t),
  };
}
