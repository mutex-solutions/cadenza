// Fetches rows of a box that lie below the pages: those you ask for, and by itself what a session lacks of its first five.
import { BOX_ROWS, boxKey } from "./boxKeys.ts";
import { boxTotal } from "./boxes.ts";
import { eachOf, fetchBox, fetchSettled } from "./fetchView.ts";
import type { GroupBy } from "./filters.ts";
import { addRest, type LibraryView } from "./view.ts";

/** The view a store shows of one server, while a request for more of it is under way. */
export interface ShownView {
  client: Parameters<typeof fetchBox>[0];
  by: GroupBy;
  now: () => number;
  /** The view as it is; undefined when what is asked for now no longer belongs to it. */
  view: () => LibraryView | undefined;
  /** Differs once other rows came or went. */
  stamp: () => unknown;
  change: (f: (v: LibraryView) => LibraryView) => void;
}

const rowsOf = (v: LibraryView, key: string, by: GroupBy) => v.items.filter((i) => boxKey(i, by) === key);

/** Fetches a box down to `rows` rows; false when the list got a new order meanwhile. */
export async function bringRest(s: ShownView, key: string, rows: number): Promise<boolean> {
  const turn = s.view()?.turn;
  const same = () => {
    const v = s.view();
    return v && v.turn === turn ? v : undefined;
  };
  const ask = async () => {
    const v = same();
    return v && fetchBox(s.client, key, s.by, rowsOf(v, key, s.by), rows + v.waiting.length);
  };
  const box = await fetchSettled(ask, s.stamp);
  if (!box || !same()) return false;
  s.change((v) => addRest(v, key, box.rows, box.whole, s.now()));
  return true;
}

/** Whether an open session has fewer rows here than it shows at first, and the server has more. */
function lacksRows(v: LibraryView, key: string, by: GroupBy): boolean {
  if (!key.startsWith("s:") || (v.old.includes(key.slice(2)) && !v.opened[key])) return false;
  const here = rowsOf(v, key, by).filter((i) => !i.starred).length;
  return here < BOX_ROWS && here < boxTotal(v, key, by);
}

/** Brings each session on screen to its five newest rows; one that fails is tried again after the next answer. */
export async function fillSessions(s: ShownView): Promise<void> {
  const first = s.view();
  if (!first?.next || s.by !== "client") return;
  const keys = new Set(first.items.flatMap((i) => (i.starred ? [] : boxKey(i, s.by))));
  const lacks = (key: string) => {
    const v = s.view();
    return !!v && v.turn === first.turn && lacksRows(v, key, s.by);
  };
  await eachOf([...keys].filter(lacks), async (key) => {
    if (lacks(key)) await bringRest(s, key, BOX_ROWS).catch(() => false);
  });
}
