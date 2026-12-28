import { fireEvent, render } from "@testing-library/react";
import type { ReactNode } from "react";
import { vi } from "vitest";
import type { ImageConverter } from "@cadenza/app-state";
import { memoryStorage } from "@cadenza/app-transport";
import type { LibraryCounts, LibraryItem, ThreadSummary, ThreadView } from "@cadenza/app-transport/api";
import { createServices, ServicesProvider, type Services } from "../services.tsx";

interface Call {
  url: string;
  method: string;
  headers: Record<string, string>;
  body: unknown;
}

type Reply = { status?: number; body?: unknown };
export type Routes = Record<string, (call: Call) => Reply | Promise<Reply>>;

/** A fetch answering "METHOD /path" routes (or full URLs), recording every call. */
export function fakeFetch(routes: Routes) {
  const calls: Call[] = [];
  const fn = async (input: RequestInfo | URL, init: RequestInit = {}) => {
    const url = String(input);
    const method = init.method ?? "GET";
    let body: unknown = init.body;
    if (typeof body === "string") {
      try {
        body = JSON.parse(body);
      } catch {
        /* text */
      }
    }
    const call = { url, method, headers: (init.headers ?? {}) as Record<string, string>, body };
    calls.push(call);
    const path = url.startsWith("http") ? url : new URL(url, "http://x").pathname;
    const h = routes[`${method} ${url}`] ?? routes[`${method} ${path}`] ?? routes[`${method} ${new URL(url, "http://x").pathname}`];
    // Every server says what it is; one a test says nothing about is an older one, without features.
    if (!h && `${method} ${new URL(url, "http://x").pathname}` === "GET /api/v1/version")
      return new Response(JSON.stringify({ server: "0.3.1" }));
    if (!h) return new Response(JSON.stringify({ error: { kind: "not_found", message: `no route ${method} ${url}` } }), { status: 404 });
    const r = await h(call);
    return new Response(r.body === undefined ? "{}" : JSON.stringify(r.body), { status: r.status ?? 200 });
  };
  return {
    fetch: fn as typeof fetch,
    calls,
    of: (method: string, path: string) => calls.filter((c) => c.method === method && c.url.split("?")[0] === path),
  };
}

export const fakeConverter: ImageConverter = {
  async toWebP(input) {
    const bytes = await input.arrayBuffer();
    return {
      full: new Blob([new Uint8Array(bytes), "-full"], { type: "image/webp" }),
      preview: new Blob(["preview-of-", new Uint8Array(bytes)], { type: "image/webp" }),
      type: "image/webp",
      width: 100,
      height: 100,
    };
  },
};

export function makeServices(routes: Routes, extra: Partial<Parameters<typeof createServices>[0]> = {}) {
  const f = fakeFetch({ "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }), ...routes });
  const services = createServices({
    fetch: f.fetch,
    storage: memoryStorage(),
    eventSource: null,
    converter: fakeConverter,
    pollMs: 60_000,
    libraryDebounceMs: 0,
    ...extra,
  });
  return { services, f };
}

/** A browser without room: what is there stays, and nothing new goes in. Returns what makes room again. */
export function fullStorage(): () => void {
  const real = localStorage;
  const full = new Proxy(real, {
    ownKeys: (t) => Reflect.ownKeys(t),
    get: (_, k) => {
      if (k === "setItem")
        return () => {
          throw new DOMException("full", "QuotaExceededError");
        };
      const v: unknown = Reflect.get(real, k);
      return typeof v === "function" ? (v.bind(real) as unknown) : v;
    },
  });
  vi.stubGlobal("localStorage", full);
  return () => vi.stubGlobal("localStorage", real);
}

export function renderWith(ui: ReactNode, services: Services) {
  return render(<ServicesProvider value={services}>{ui}</ServicesProvider>);
}

export function thread(id: string, extra: Partial<ThreadSummary> = {}): ThreadSummary {
  return {
    id,
    title: `Thread ${id}`,
    status: "active",
    machine: "vm-03",
    agent: "claude-code",
    posts: 1,
    open_questions: 0,
    updated_at: Date.now() - 60_000,
    kind: "post",
    ...extra,
  };
}

export function threadView(id: string, extra: Partial<ThreadView> = {}): ThreadView {
  return {
    thread: thread(id),
    posts: [
      {
        id: "p_1",
        seq: 1,
        title: "Checkout redesign",
        summary_html: "<p>Promo field <strong>below</strong> total</p>",
        attachments: [
          {
            index: 0,
            template: "ui-change",
            version: 1,
            data: {
              template: "ui-change",
              version: 1,
              slots: [{ name: "summary", block: "text", label: "Summary", value: { md: "x", html: "<p>x</p>" } }],
            },
          },
        ],
        created_at: Date.now() - 120_000,
      },
    ],
    questions: [],
    replies: [],
    ...extra,
  };
}

/** One library row from Codex session s1 on machine m1 ("vm0"), repo shop-web. */
export function libItem(id: string, extra: Partial<LibraryItem> = {}): LibraryItem {
  return {
    ...thread(id, { title: `Artifact ${id}`, machine: "vm0", agent: "codex" }),
    author: "agents",
    machine_id: "m1",
    session_id: "s_c7d1",
    repo: "shop-web",
    groups: { client: "m:m1", author: "agents" },
    ...extra,
  };
}

/** A first library page with counts that match the items. */
export function libPage(items: LibraryItem[], extra: Partial<LibraryCounts> = {}, next?: string) {
  const counts: LibraryCounts = {
    total: items.length,
    matching: items.length,
    needs_you: items.filter((i) => i.needs_you).length,
    starred: items.filter((i) => i.starred).length,
    clients: [
      { key: "yours", total: 0, matching: 0, needs_you: 0 },
      { key: "m:m1", name: "vm0", total: 0, matching: 0, needs_you: 0 },
      { key: "m:m2", name: "macbook", total: 0, matching: 0, needs_you: 0 },
    ],
    agents: [],
    authors: [],
    ...extra,
  };
  return { body: { items, counts, next, as_of: 1 } };
}

/** A mouse press as a browser sends it; `n` is 2 for the second click of a double click. */
export function press(el: Element, n = 1) {
  fireEvent.mouseDown(el, { detail: n });
  if (el.isConnected) fireEvent.click(el, { detail: n });
}
