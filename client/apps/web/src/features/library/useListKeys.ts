import { useContext, useEffect, useRef, useState, type RefObject } from "react";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { useLateKeys, whenKeys } from "../../app/keys.tsx";
import { PathBase } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import type { FocusedRow } from "./watchRows.ts";
import type { Starred } from "./rowKeys.ts";

/**
 * Moving through the library with keys: the list is one Tab stop; j k (↓ ↑), gg G (home end) and ctrl D U (pgdn pgup)
 * move inside it, o or enter opens, s stars, S shares, y copies the link and . opens the row's menu. Returns the id of
 * the row that takes Tab.
 */
export function useListKeys(list: RefObject<HTMLElement | null>, rows: LibraryItem[], currentId?: string): string | undefined {
  const [focused, setFocused] = useState<string | undefined>();
  const last = useRef<FocusedRow>(undefined);
  /** The row s was pressed on last, as it is now, and the row that focus went to when it left its place. */
  const starred = useRef<Starred>(undefined);
  const services = useServices();
  const base = useContext(PathBase);
  const fallback = rows.find((r) => r.id === currentId)?.id ?? rows[0]?.id;
  const tabbable = rows.some((r) => r.id === focused) ? focused : fallback;

  useEffect(() => {
    const el = list.current;
    if (!el) return;
    return whenKeys((keys) => keys.watchRows(el, last, starred, setFocused));
  }, [list, rows.length]);

  useLateKeys((late) => late.rowKeys({ list: list.current, rows, tabbable, base, starred, services }));
  return tabbable;
}
