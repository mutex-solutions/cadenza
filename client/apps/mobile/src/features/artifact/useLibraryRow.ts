import { useMemo, useRef } from "react";
import type { RowItem } from "@cadenza/app-state";
import { useLibrary } from "../../app/shell";

/** The library's row of an artifact: it carries what the thread doesn't, the template, the repo and the session. */
export function useLibraryRow(id: string): RowItem | undefined {
  const { libs } = useLibrary();
  const listed = useMemo(() => libs.flatMap((l) => l.items).find((x) => x.id === id) as RowItem | undefined, [libs, id]);
  // Answering can take the row out of a filtered library: what it said still holds.
  const last = useRef(listed);
  if (listed) last.current = listed;
  return listed ?? (last.current?.id === id ? last.current : undefined);
}
