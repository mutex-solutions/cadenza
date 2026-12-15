import type { LibraryItem } from "@cadenza/app-transport/api";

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
    groups: { machine: "m:m1", author: "agents" },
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
    groups: { machine: "yours", author: "yours" },
    ...extra,
  });
}
