/** Test data for the sharing feature's tests. */
import type { Person, SentCopy, ShareHost, SharedItem } from "@cadenza/app-transport/api";

export const mai: Person = { id: "o_mai", handle: "mai", name: "Mai", server: "c.test" };

export function host(x: Partial<ShareHost> = {}): ShareHost {
  return { id: "h1", name: "Mutex", url: "https://mutex.test", agents_may_publish: true, publishes: true, copies: [], created_at: 0, ...x };
}

export function sent(x: Partial<SentCopy> = {}): SentCopy {
  return {
    id: "sc1",
    artifact_id: "t_1",
    title: "Plan",
    audience: "public",
    host_id: "h1",
    host: "Mutex",
    link: "https://mutex.test/p/x",
    version: 1,
    behind: 0,
    sync: "manual",
    state: "public",
    created_at: 0,
    updated_at: 0,
    ...x,
  };
}

export function shared(x: Partial<SharedItem> = {}): SharedItem {
  return { id: "c1", from: mai, state: "request", kind: "post", created_at: 0, updated_at: 0, ...x };
}
