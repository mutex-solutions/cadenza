import { ApiError, type Client } from "@cadenza/app-transport";
import type { LibraryCounts, LibraryItem, LibraryPage, LibraryQuery, Usage } from "@cadenza/app-transport/api";

import { heardFeatures } from "../serverFeatures.ts";

export { EMPTY_VIEW } from "../library/view.ts";

/** A source at the warning threshold with a rate for every action. */
export const usageAtWarning: Usage = {
  artifacts: 8000,
  max_artifacts: 10000,
  bytes: 0,
  max_bytes: 0,
  machines: 1,
  limits: {
    streams: 77,
    invites_per_day: 20,
    share_invites_per_day: 20,
    copies_per_hour: 60,
    repeat_per_hour: 60,
    comments_per_minute: 30,
    versions_per_minute: 30,
  },
};

/** A library item for tests: by default from an agent session on machine m1. */
export function libItem(id: string, extra: Partial<LibraryItem> = {}): LibraryItem {
  return {
    id,
    title: `Artifact ${id}`,
    status: "active",
    machine: "vm0",
    agent: "claude-code",
    posts: 1,
    kind: "post",
    open_questions: 0,
    updated_at: 1_000,
    machine_id: "m1",
    session_id: "s1",
    repo: "shop-web",
    author: "agent",
    groups: { client: "m:m1", author: "agents" },
    ...extra,
  };
}

/** One of your own uploads or canvases. */
export function yourItem(id: string, extra: Partial<LibraryItem> = {}): LibraryItem {
  return libItem(id, {
    machine_id: undefined,
    session_id: undefined,
    repo: undefined,
    author: "you",
    groups: { client: "yours", author: "yours" },
    ...extra,
  });
}

/** A server's library in memory: the rows by newest change, in pages, with the filters and counts a list asks for. */
export function fakeLibrary(rows: LibraryItem[], { countsSessions = true, older = false } = {}) {
  const lib = {
    rows,
    /** A server before 0.3.18: it doesn't name its agents, nor know the filters that came with them. */
    older,
    /** The query of each library request. */
    asked: [] as LibraryQuery[],
    fail: undefined as Error | undefined,
    /** Runs before each answer, e.g. to change something while a request is under way. */
    meanwhile: undefined as (() => void) | undefined,
    put(id: string, patch: Partial<LibraryItem> = {}) {
      const had = lib.rows.find((r) => r.id === id);
      lib.rows = [...lib.rows.filter((r) => r.id !== id), { ...(had ?? libItem(id)), ...patch }];
    },
    drop(id: string) {
      lib.rows = lib.rows.filter((r) => r.id !== id);
    },
    client: undefined as unknown as Client,
  };
  const sorted = () => [...lib.rows].sort((a, b) => b.updated_at - a.updated_at || (a.id < b.id ? 1 : -1));
  const keeps = (q: LibraryQuery) => (r: LibraryItem) =>
    (!q.need || !!r.needs_you) &&
    (!q.star || !!r.starred) &&
    (!q.session || r.session_id === q.session) &&
    (!q.who || r.groups.author === q.who) &&
    (!q.agent || lib.older || (r.groups.author === "agents" && r.agent === q.agent)) &&
    (!q.q || r.title.includes(q.q));
  const counted = (list: LibraryItem[]) => {
    const clients = [...new Set(lib.rows.map((r) => r.groups.client))].map((key) => {
      const mine = lib.rows.filter((r) => r.groups.client === key);
      return { key, total: mine.length, matching: mine.length, needs_you: mine.filter((r) => r.needs_you).length };
    });
    const some = (f: (r: LibraryItem) => boolean | undefined) => lib.rows.filter(f).length;
    return {
      total: lib.rows.length,
      matching: list.length,
      needs_you: some((r) => r.needs_you),
      starred: some((r) => r.starred),
      clients,
      authors: [],
      ...(!lib.older && { agents: [...new Set(lib.rows.flatMap((r) => (r.groups.author === "agents" ? r.agent : [])))].sort() }),
    } as LibraryCounts;
  };
  const session = (id: string) => {
    const mine = lib.rows.filter((r) => r.session_id === id && !r.starred);
    return { id, total: mine.length, unread: mine.filter((r) => r.unread).length, needs_you: mine.filter((r) => r.needs_you).length };
  };
  const page = (q: LibraryQuery): LibraryPage => {
    const list = sorted().filter(keeps(q));
    const from = q.cursor ? list.findIndex((r) => `after:${r.id}` === q.cursor) + 1 : 0;
    const items = list.slice(from, from + (q.limit ?? 50));
    const more = from + items.length < list.length;
    const ids = [...new Set(items.flatMap((r) => r.session_id ?? []))];
    return {
      items,
      as_of: 1,
      ...(more && { next: `after:${items.at(-1)?.id}` }),
      ...(!q.cursor && { counts: counted(list) }),
      ...(q.sessions && countsSessions && { sessions: ids.map(session) }),
    };
  };
  const call = async (name: string, opts?: { query?: LibraryQuery; params?: { id: string } }) => {
    if (name === "machines") return { machines: [] };
    if (name === "thread-view") {
      if (lib.fail) throw lib.fail;
      const thread = lib.rows.find((r) => r.id === opts?.params?.id);
      if (!thread) throw new ApiError("not_found", "Artifact not found.", 404);
      return { thread, posts: [], questions: [], replies: [] };
    }
    if (name !== "library") return undefined;
    lib.asked.push(opts?.query ?? {});
    const answer = page(opts?.query ?? {});
    lib.meanwhile?.();
    if (lib.fail) throw lib.fail;
    return answer;
  };
  lib.client = { baseUrl: "", call, url: () => "", authHeaders: () => ({}) } as unknown as Client;
  heardFeatures(lib.client);
  return lib;
}
