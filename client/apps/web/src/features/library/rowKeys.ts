/** What the keys do in the library's list: useListKeys.ts says which. It loads with the key list, after the rows. */
import type { RefObject } from "react";
import { rowHoldsOnlyAQuestion } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { artifactAction } from "../../app/actions.ts";
import type { KeyHandlers } from "../../app/keyHandlers.ts";
import { navigate } from "../../app/router.tsx";
import type { Services } from "../../app/services.tsx";
import { copyRowLink } from "./copyRowLink.ts";
import { focusBack, rowEl } from "./rowEl.ts";
import { starRow } from "./starRow.ts";

export interface Starred {
  row: LibraryItem;
  until: number;
  heir?: string;
}

const PAGE_ROWS = 10;

/** The list, and what its keys act through. */
interface RowKeysFor {
  list: HTMLElement | null;
  rows: LibraryItem[];
  /** The id of the row that takes Tab. */
  tabbable: string | undefined;
  /** Where the list's artifacts open. */
  base: string;
  starred: RefObject<Starred | undefined>;
  services: Services;
}

export function rowKeys({ list, rows, tabbable, base, starred, services }: RowKeysFor): KeyHandlers {
  // Pressed again right away, s takes the star back, also when another row has focus since.
  const star = (row: LibraryItem) => {
    const was = starred.current;
    const again = was?.heir === row.id && performance.now() < was.until ? was.row : row;
    starred.current = { row: { ...again, starred: !again.starred }, until: performance.now() + 1500 };
    starRow(services, again);
    if (again !== row) focusBack(list, again.id);
  };
  const inList = () => !!list?.contains(document.activeElement);
  // Moving goes by the rows the list shows, so a draft (a row that is no artifact) is reached like any other.
  const go = (to: (at: number, last: number) => number) => {
    const shown = [...(list?.querySelectorAll<HTMLElement>("a.row") ?? [])];
    if (!inList() || !shown.length) return false;
    const here = shown.findIndex((el) => el.parentElement?.contains(document.activeElement));
    const from = here >= 0 ? here : shown.findIndex((el) => el.dataset.row === tabbable);
    shown[Math.max(0, Math.min(shown.length - 1, to(from, shown.length - 1)))]?.focus();
  };
  const onRow = (f: (row: LibraryItem) => boolean | void) => () => {
    if (!inList()) return false;
    // A draft can have focus while the last artifact still takes Tab.
    const id = document.activeElement?.closest("li")?.querySelector<HTMLElement>("[data-row]")?.dataset.row;
    const row = id && rows.find((r) => r.id === id);
    return row ? f(row) : false;
  };

  return {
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
      if (rowHoldsOnlyAQuestion(r)) services.toaster.show(S.menu.nothingToShare);
      else navigate(base + artifactAction(r.id, "share"));
    }),
    menu: onRow((r) => rowEl(list, r.id)?.parentElement?.querySelector<HTMLButtonElement>(".row-more")?.click()),
    "copy-link": onRow((r) => void copyRowLink(r.id, services)),
  };
}
