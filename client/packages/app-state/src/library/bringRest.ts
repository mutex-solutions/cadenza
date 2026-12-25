// Fetches rows of a box that lie below the pages: those you ask for, and by itself what a session lacks of its first five.
import { BOX_ROWS, boxKey } from "./boxKeys.ts";
import { boxTotal, rowsIn } from "./boxes.ts";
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

const rowsOf = (v: LibraryView, key: string, by: GroupBy) => rowsIn(v, key, by).items;

type Box = Awaited<ReturnType<typeof fetchBox>>;

/** Asks for a box down to `rows` rows and hands it to `take`; false when the list got a new order or was left meanwhile. */
async function askRest(s: ShownView, key: string, rows: number, take: (box: Box) => void): Promise<boolean> {
  const turn = s.view()?.turn;
  const same = () => {
    const v = s.view();
    return v && v.turn === turn ? v : undefined;
  };
  const ask = async () => {
    const v = same();
    return v && fetchBox(s.client, key, s.by, rowsOf(v, key, s.by), rows + v.waiting.length);
  };
  const taken = await fetchSettled(ask, s.stamp, (box) => {
    // Checked here, not by who waits for this: a sign-out can come between.
    if (!box || !same()) return false;
    take(box);
    return true;
  });
  return !!taken;
}

/** Fetches a box down to `rows` rows; false when the list got a new order meanwhile. */
export function bringRest(s: ShownView, key: string, rows: number): Promise<boolean> {
  return askRest(s, key, rows, (box) => s.change((v) => addRest(v, key, box.rows, box.whole, s.now())));
}

/** Whether an open session has fewer rows here than it shows at first, and the server has more. */
function lacksRows(v: LibraryView, key: string, by: GroupBy): boolean {
  if (!key.startsWith("s:") || (v.old.includes(key.slice(2)) && !v.opened[key])) return false;
  const here = rowsOf(v, key, by).filter((i) => !i.starred).length;
  return here < BOX_ROWS && here < boxTotal(v, key, by);
}

/** How long an answer waits for others, to be shown in one change: each change draws the whole list anew. */
const GATHER_MS = 100;

/** Brings each session on screen to its five newest rows; one that fails is tried again after the next answer. */
export async function fillSessions(s: ShownView): Promise<void> {
  const first = s.view();
  if (!first?.next || s.by !== "client") return;
  const keys = new Set(first.items.flatMap((i) => (i.starred ? [] : boxKey(i, s.by))));
  const lacks = (key: string) => {
    const v = s.view();
    return !!v && v.turn === first.turn && lacksRows(v, key, s.by);
  };
  const got = new Map<string, { box: Box; stamp: unknown }>();
  let timer: ReturnType<typeof setTimeout> | undefined;
  let again = Promise.resolve();
  const show = () => {
    clearTimeout(timer);
    timer = undefined;
    const answers = [...got].filter(([key]) => lacks(key));
    got.clear();
    const fits = answers.filter(([, one]) => one.stamp === s.stamp());
    // Rows came or went while the others were on their way: those answers are too old, so they are asked for again.
    for (const [key, one] of answers) {
      if (one.stamp !== s.stamp()) again = again.then(() => askAgain(key));
    }
    if (fits.length) s.change((v) => fits.reduce((out, [key, { box }]) => addRest(out, key, box.rows, box.whole, s.now()), v));
  };
  const askAgain = async (key: string) => {
    if (lacks(key)) await bringRest(s, key, BOX_ROWS).catch(() => false);
  };
  await eachOf([...keys].filter(lacks), async (key) => {
    if (!lacks(key)) return;
    const keep = (box: Box) => {
      got.set(key, { box, stamp: s.stamp() });
      timer ??= setTimeout(show, GATHER_MS);
    };
    await askRest(s, key, BOX_ROWS, keep).catch(() => false);
  });
  show();
  await again;
}
