// The requests behind a library view: its pages again as far as they went, what lies below them, and the rest of a box.
import { ApiError, clipChars, type Client } from "@cadenza/app-transport";
import type { LibraryItem, LibraryPage, LibraryQuery } from "@cadenza/app-transport/api";
import { askLibrary } from "./askLibrary.ts";
import { boxKey, boxQuery } from "./boxKeys.ts";
import type { GroupBy } from "./filters.ts";
import { hasWords } from "./hasWords.ts";
import { MAX_LIMIT, starredBeyond } from "./starred.ts";
import { olderThan, withSessions, type Fresh, type LibraryView } from "./view.ts";

type Lists = Pick<Client, "call">;

/** The first page of a query, and further ones until they go as far down as the rows in `held`. */
async function pagesOf(client: Lists, query: LibraryQuery, want: number, held: readonly LibraryItem[]) {
  let page: LibraryPage = await askLibrary(client, { ...query, limit: Math.min(MAX_LIMIT, want) });
  const { counts, still_reading: stillReading } = page;
  let sessions = withSessions(undefined, page);
  const items = [...page.items];
  for (let end = items.at(-1); page.next && page.items.length && end; end = items.at(-1)) {
    const have = new Set(items.map((i) => i.id));
    const last = end;
    const below = held.filter((i) => !have.has(i.id) && olderThan(i, last)).length;
    const missing = Math.max(held.length - items.length, below);
    if (missing <= 0) break;
    const cursor = page.next;
    page = await askLibrary(client, { ...query, limit: Math.min(MAX_LIMIT, missing), cursor });
    items.push(...page.items.filter((i) => !have.has(i.id)));
    sessions = withSessions(sessions, page);
    if (page.next === cursor) break;
  }
  return { items, counts, stillReading, sessions, next: page.next || undefined };
}

export interface FetchOptions {
  query: LibraryQuery;
  by: GroupBy;
  pageSize: number;
  /** The view to bring up to date; without it only the first page is read. */
  had?: LibraryView;
}

/** The pages again, as far down as they are loaded, with the rest of each opened box. */
export async function fetchPages(client: Lists, o: FetchOptions): Promise<Fresh> {
  const held = o.had?.pages ?? [];
  const { items: pages, ...main } = await pagesOf(client, o.query, Math.max(o.pageSize, held.length), held);
  const fresh: Fresh = { ...main, pages, starred: [], needing: [], rest: {}, whole: [], unsure: [] };
  if (!fresh.next) return fresh;
  const { had } = o;
  await eachOf(Object.entries(had?.rest ?? {}), async ([key, rows]) => {
    const above = held.filter((i) => boxKey(i, o.by) === key);
    const aboveIds = new Set(above.map((i) => i.id));
    const box =
      had && unchanged(had, fresh, key)
        ? { rows, whole: had.whole.includes(key) }
        : await fetchBox(client, key, o.by, [...above, ...rows.filter((i) => !aboveIds.has(i.id))]);
    fresh.rest[key] = box.rows;
    if (box.whole) fresh.whole.push(key);
  });
  return fresh;
}

/** Whether a session is as it was: the same counts, and the same rows on the pages. What lies below them is the same too. */
function unchanged(had: LibraryView, fresh: Fresh, key: string): boolean {
  const id = key.startsWith("s:") ? key.slice(2) : "";
  const a = had.sessions?.[id];
  const b = fresh.sessions?.[id];
  if (!a || !b || had.unsure.includes(key) || a.total !== b.total || a.unread !== b.unread || a.needs_you !== b.needs_you) return false;
  const rows = (pages: LibraryItem[]) => pages.flatMap((i) => (i.session_id === id ? `${i.id} ${i.updated_at}` : [])).join();
  return rows(had.pages) === rows(fresh.pages);
}

const REQUESTS_AT_ONCE = 4;

/** Does something for each entry, a few at a time. */
export async function eachOf<T>(list: readonly T[], f: (one: T) => Promise<void>): Promise<void> {
  const left = [...list];
  const worker = async () => {
    for (let one = left.shift(); one !== undefined; one = left.shift()) await f(one);
  };
  await Promise.all(Array.from({ length: REQUESTS_AT_ONCE }, worker));
}

/** The rows that need you below the pages, of a list without a filter; when they can't be read, those known stay. */
export async function fetchNeeding(client: Lists, fresh: Fresh, had: LibraryItem[] = []): Promise<LibraryItem[]> {
  const here = new Set([...fresh.pages, ...fresh.starred].filter((i) => i.needs_you).map((i) => i.id));
  if (!fresh.next || (fresh.counts?.needs_you ?? 0) <= here.size) return [];
  const ask = askLibrary(client, { need: true, limit: MAX_LIMIT });
  return ask.then((page) => page.items.filter((i) => !here.has(i.id))).catch(() => had);
}

/** The starred rows below the pages; when they can't be read, those known stay. */
export async function fetchStarred(client: Client, query: LibraryQuery, fresh: Fresh, had: LibraryItem[] = []): Promise<LibraryItem[]> {
  const page = { items: fresh.pages, next: fresh.next, counts: fresh.counts, as_of: 0 };
  return starredBeyond(client, query, page).catch(() => had);
}

/** The newest rows of one box: at least `want`, and down to the last one held. */
export async function fetchBox(client: Lists, key: string, by: GroupBy, held: readonly LibraryItem[], want = held.length) {
  const query = boxQuery(key);
  let page = await pagesOf(client, query, query.session ? Math.max(1, want) : MAX_LIMIT, held);
  const mine = () => page.items.filter((i) => boxKey(i, by) === key);
  // Starred rows, and those of a sibling group, came along without counting.
  while (page.next && mine().filter((i) => !i.starred).length < want) {
    const more = await askLibrary(client, { ...query, limit: query.session ? 50 : MAX_LIMIT, cursor: page.next });
    if (!more.items.length) break;
    const have = new Set(page.items.map((i) => i.id));
    page = { ...page, items: [...page.items, ...more.items.filter((i) => !have.has(i.id))], next: more.next || undefined };
  }
  return { rows: mine(), whole: !page.next };
}

/**
 * Asks until nothing else changed the list meanwhile, a few times at most: an older answer could bring back what left.
 * `take` runs in the same step as that check, so nothing can change in between.
 */
export async function fetchSettled<T, R>(ask: () => Promise<T>, stamp: () => unknown, take: (got: T) => R): Promise<R | undefined> {
  for (let tries = 0; tries < 3; tries++) {
    const at = stamp();
    let got: T;
    try {
      got = await ask();
    } catch (err) {
      if (stamp() === at) throw err;
      continue;
    }
    if (stamp() === at) return take(got);
  }
  return undefined;
}

const CHECKS_AT_ONCE = 8;

/** Which of these artifacts left the library: deleted, archived (unless the list shows those) or no longer yours to see. */
export async function leftLibrary(client: Lists, ids: readonly string[], archived: boolean): Promise<string[]> {
  const left = async (id: string) => {
    try {
      const { thread } = await client.call("thread-view", { params: { id }, query: { view: "summary" } });
      return (thread.status === "archived") !== archived;
    } catch (err) {
      // Anything else says nothing about the artifact.
      return err instanceof ApiError && [403, 404, 410].includes(err.status);
    }
  };
  const out: string[] = [];
  for (let n = 0; n < ids.length; n += CHECKS_AT_ONCE) {
    const some = ids.slice(n, n + CHECKS_AT_ONCE);
    const gone = await Promise.all(some.map(left));
    out.push(...some.filter((_, i) => gone[i]));
  }
  return out;
}

/** How much of a title the search is given, which takes 1,024 bytes; words match by their start, so a cut one still finds it. */
const TITLE_MAX = 200;

/** One artifact's row, wherever it is in the library: found by its title, as no request gives a single row. */
export async function fetchRow(client: Lists, id: string): Promise<LibraryItem | undefined> {
  const { thread } = await client.call("thread-view", { params: { id }, query: { view: "summary" } });
  if (!thread.title) return undefined;
  // A search for signs only ("???") finds nothing: such a title is looked for in the whole library.
  const q = hasWords(thread.title) ? clipChars(thread.title, TITLE_MAX) : undefined;
  // Many can share a title: every page is looked through.
  for (let cursor: string | undefined, more = true; more;) {
    const page: LibraryPage = await askLibrary(client, { ...(q && { q }), limit: MAX_LIMIT, ...(cursor && { cursor }) });
    const row = page.items.find((i) => i.id === id);
    if (row) return row;
    more = !!page.next && page.next !== cursor;
    cursor = page.next;
  }
  return undefined;
}
