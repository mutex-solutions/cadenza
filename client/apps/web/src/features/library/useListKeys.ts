import { useContext, useEffect, useRef, useState, type RefObject } from "react";
import { rowHoldsOnlyAQuestion } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { artifactAction } from "../../app/actions.ts";
import { copyText } from "../../app/clipboard.ts";
import { useKeys } from "../../app/keys.tsx";
import { navigate, PathBase } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { rowLink } from "./RowMenu.tsx";
import { useStar } from "./useLibrary.ts";

const PAGE_ROWS = 10;

function rowEl(list: HTMLElement | null, id: string | undefined): HTMLElement | null {
  return id ? (list?.querySelector<HTMLElement>(`[data-row="${CSS.escape(id)}"]`) ?? null) : null;
}

/**
 * Moving through the library with keys: the list is one Tab stop; j k (↓ ↑), gg G (home end) and ctrl D U (pgdn pgup)
 * move inside it, o or enter opens, s stars, S shares, y copies the link and . opens the row's menu. Returns the id of
 * the row that takes Tab.
 */
export function useListKeys(list: RefObject<HTMLElement | null>, rows: LibraryItem[], currentId?: string): string | undefined {
  const [focused, setFocused] = useState<string | undefined>();
  const last = useRef<{ id: string; at: number; el: HTMLElement }>(undefined);
  const star = useStar();
  const { toaster, source } = useServices();
  const base = useContext(PathBase);
  const fallback = rows.find((r) => r.id === currentId)?.id ?? rows[0]?.id;
  const tabbable = rows.some((r) => r.id === focused) ? focused : fallback;

  useEffect(() => {
    const el = list.current;
    if (!el) return;
    const all = () => [...el.querySelectorAll<HTMLElement>("[data-row]")];
    const on = (e: FocusEvent) => {
      const row = (e.target as HTMLElement).closest("li")?.querySelector<HTMLElement>("[data-row]");
      const id = row?.dataset.row;
      if (id) setFocused(id);
      last.current = row && id ? { id, at: all().indexOf(row), el: e.target as HTMLElement } : undefined;
    };
    // A row that moves (a star puts it in Starred) or goes away takes focus with it: give it back to the row, or to
    // the one that took its place.
    const restore = () => {
      const was = last.current;
      const at = document.activeElement;
      if (!was || was.el.isConnected || (at && at !== document.body)) return;
      last.current = undefined;
      const now = all();
      (rowEl(el, was.id) ?? now[Math.min(was.at, now.length - 1)])?.focus();
    };
    const seen = new MutationObserver(restore);
    restore();
    el.addEventListener("focusin", on);
    seen.observe(el, { childList: true, subtree: true });
    return () => {
      el.removeEventListener("focusin", on);
      seen.disconnect();
    };
  }, [list, rows.length]);

  const inList = () => !!list.current?.contains(document.activeElement);
  const at = () => rows.findIndex((r) => r.id === tabbable);
  // Moving goes by the rows the list shows, so a draft (a row that is no artifact) is reached like any other.
  const go = (to: (at: number, last: number) => number) => {
    const shown = [...(list.current?.querySelectorAll<HTMLElement>("a.row") ?? [])];
    if (!inList() || !shown.length) return false;
    const here = shown.findIndex((el) => el.parentElement?.contains(document.activeElement));
    const from = here >= 0 ? here : shown.findIndex((el) => el.dataset.row === tabbable);
    shown[Math.max(0, Math.min(shown.length - 1, to(from, shown.length - 1)))]?.focus();
  };
  const onRow = (f: (row: LibraryItem) => boolean | void) => () => {
    const row = inList() ? rows[at()] : undefined;
    return row ? f(row) : false;
  };

  useKeys({
    "list-next": () => go((i) => i + 1),
    "list-prev": () => go((i) => i - 1),
    "list-first": () => go(() => 0),
    "list-last": () => go((_, last) => last),
    "list-page-down": () => go((i) => i + PAGE_ROWS),
    "list-page-up": () => go((i) => i - PAGE_ROWS),
    star: onRow(star),
    share: onRow((r) => {
      // As in the row's menu: what was shared with you has no Share.
      if (r.author === "shared") return false;
      if (rowHoldsOnlyAQuestion(r)) toaster.show(S.menu.nothingToShare);
      else navigate(base + artifactAction(r.id, "share"));
    }),
    "copy-link": onRow(
      (r) => void copyText(rowLink(r.id, source?.url)).then((ok) => toaster.show(ok ? S.toast.linkCopied : S.toast.copyBlocked)),
    ),
    menu: onRow((r) => rowEl(list.current, r.id)?.parentElement?.querySelector<HTMLButtonElement>(".row-more")?.click()),
  });
  return tabbable;
}
