import { useEffect, useRef } from "react";
import { archivedLine, sawArchived } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useArchive } from "./useArchive.ts";

/** Under a row in Archived: which agent archived it and when, and Restore. On screen, it counts as seen. */
export default function ArchivedBy({ item, now }: { item: LibraryItem; now: number }) {
  const { client } = useServices();
  const archive = useArchive(item.id);
  const line = useRef<HTMLDivElement>(null);
  const { id, archived_by: by } = item;
  const at = by?.at;
  useEffect(() => {
    const el = line.current;
    if (!el || at === undefined || typeof IntersectionObserver !== "function") return;
    const io = new IntersectionObserver((es) => {
      if (!es.some((e) => e.isIntersecting)) return;
      io.disconnect();
      sawArchived(client, [{ id, archived_by: { agent: "", at } }]);
    });
    io.observe(el);
    return () => io.disconnect();
  }, [client, id, at]);
  if (!by) return null;
  return (
    <div className="archby" ref={line}>
      <Icon name="archive" size={13} />
      <span>{archivedLine(by, now)}</span>
      <button type="button" className="linkbtn" aria-label={`${S.menu.restore} ${item.title}`} onClick={() => archive(false)}>
        {S.menu.restore}
      </button>
    </div>
  );
}
