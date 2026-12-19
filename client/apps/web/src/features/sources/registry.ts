/**
 * The other servers this web app shows next to its own (MP-2, the mock's
 * sources): each has its own client with its own PKCE tokens, its own
 * library store and its own live updates (polling the events of that
 * server). The home server keeps its cookie and its own services. One
 * source failing or signing out never touches another.
 */
import {
  addSource,
  checkServerUrl,
  createPkce,
  exchangeCode,
  LibraryStore,
  parseSources,
  readSignInReturn,
  removeSource,
  renameSource,
  serializeSources,
  signInUrl,
  sourceApiUrl,
  sourceId,
  SourceTokens,
  type GroupBy,
  type LibraryFilters,
  type LibraryState,
  type Source,
  type TokenShelf,
} from "@cadenza/app-state";
import { createClient, memoryStorage, SyncEngine, type Client } from "@cadenza/app-transport";

/** Where the list of sources is kept on this device. */
const LIST_KEY = "cadenza.sources";
/** The sign-in on its way: which source, its verifier and state. */
const PENDING_KEY = "cadenza.source-pending";
/** The page on this web app that takes a source's sign-in back. */
export const CALLBACK_PATH = "/sources/callback";
const HOME_NAME_KEY = "cadenza.source-home";

/** How a source is doing, for its band and its row in the sidebar. */
export type SourceStatus = "signed-out" | "loading" | "ok" | "offline";

/** One source as the screens see it. */
export interface SourceView {
  source: Source;
  status: SourceStatus;
  /** What needs you there. */
  needs: number;
  total: number;
  matching: number;
  starred: number;
  /** When the source last answered (ms), while it can't be reached. */
  lastOk?: number;
  /** The server's mode, from its /v1/version: "local", "public". */
  mode?: string;
}

/** What the source list, bands and settings show. */
export interface SourcesState {
  /** The home server lets its web app add other servers (/v1/version web_sources). */
  enabled: boolean;
  sources: SourceView[];
  /** This server's mode, for its band. */
  homeMode: string;
  homeName: string;
  /** The one source shown, "home" for this server, or null for all. */
  only: string | null;
  /** The Add a source dialog is open. */
  adding: boolean;
  session: string;
}

/** One source's live parts. */
export interface SourceScope {
  source: Source;
  client: Client;
  library: LibraryStore;
  sync: SyncEngine;
}

/** What the registry needs from the browser; tests pass fakes. */
export interface RegistryDeps {
  shelf: TokenShelf;
  fetch: typeof fetch;
  /** A verifier belongs to the tab that started sign-in, unlike refresh tokens. */
  tab?: TokenShelf;
  onSignInError?: (message: string) => void;
  homeApi?: string;
  exclusive?: (id: string, run: () => Promise<void>) => Promise<void>;
  assign: (url: string) => void;
  /** This web app's origin. */
  origin: string;
  now?: () => number;
  pollMs?: number;
  crypto?: { random(n: number): Uint8Array; sha256(d: Uint8Array): Promise<Uint8Array> };
  /** Called when something needs you on a source, with the source's name. */
  onNeedsYou?: (name: string, needs: number) => void;
}

const webCrypto = {
  random: (n: number) => globalThis.crypto.getRandomValues(new Uint8Array(n)),
  sha256: async (d: Uint8Array) => new Uint8Array(await globalThis.crypto.subtle.digest("SHA-256", Uint8Array.from(d))),
};

interface Pending {
  id: string;
  verifier: string;
  state: string;
}

function readPending(shelf: TokenShelf): Pending | null {
  try {
    const v = JSON.parse(shelf.getItem(PENDING_KEY) ?? "null") as Partial<Pending> | null;
    return v && typeof v.id === "string" && typeof v.verifier === "string" && typeof v.state === "string"
      ? { id: v.id, verifier: v.verifier, state: v.state }
      : null;
  } catch {
    return null;
  }
}

/**
 * The filters another source gets: the same search and chips, never a machine or session of this server.
 * @internal Exported for its tests.
 */
export function sourceFilters(f: LibraryFilters): LibraryFilters {
  return { ...f, machine: "", session: "" };
}

/** statusOf reads a source's status from its library store. */
export function statusOf(signedIn: boolean, s: LibraryState): SourceStatus {
  if (!signedIn || s.error?.unauthorized) return "signed-out";
  if (s.error) return "offline";
  return s.ready ? "ok" : "loading";
}

/** SourceRegistry keeps the other sources, their tokens and their stores. */
export class SourceRegistry {
  readonly tokens: SourceTokens;
  private readonly d: RegistryDeps;
  private readonly now: () => number;
  private list: Source[];
  private readonly scopes = new Map<string, SourceScope>();
  private readonly lastOk = new Map<string, number>();
  private readonly needs = new Map<string, number>();
  private readonly listeners = new Set<() => void>();
  private enabled = false;
  private started = false;
  private filters: LibraryFilters | null = null;
  private only: string | null = null;
  private readonly modes = new Map<string, string>();
  private homeMode = "";
  private homeName = "Home";
  private session = "";
  private groupBy: GroupBy = "machine";
  private readonly tab: TokenShelf;
  private adding = false;
  private state: SourcesState = { enabled: false, sources: [], homeMode: "", homeName: "Home", session: "", only: null, adding: false };

  constructor(d: RegistryDeps) {
    this.d = d;
    this.tab = d.tab ?? d.shelf;
    this.now = d.now ?? Date.now;
    this.tokens = new SourceTokens({ shelf: d.shelf, fetch: d.fetch, now: this.now, exclusive: d.exclusive });
    this.list = this.readList();
    this.tokens.onChange((id) => this.tokensChanged(id));
  }

  subscribe = (fn: () => void): (() => void) => {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  };

  getState = (): SourcesState => this.state;

  private readList(): Source[] {
    try {
      this.homeName = this.d.shelf.getItem(HOME_NAME_KEY) || "Home";
      return parseSources(this.d.shelf.getItem(LIST_KEY)).filter((s) => {
        const checked = checkServerUrl(s.url);
        return checked.ok && checked.url === s.url && s.id === sourceId(s.url) && s.id !== "home";
      });
    } catch {
      return [];
    }
  }

  private saveList(): void {
    try {
      this.d.shelf.setItem(LIST_KEY, serializeSources(this.list));
    } catch {
      /* storage blocked: the list lasts until the page reloads */
    }
  }

  /**
   * setEnabled follows the home server's web_sources. Off: no other source
   * shows and no token for one is kept on this device.
   */
  setEnabled(on: boolean, homeMode = ""): void {
    this.enabled = on;
    this.homeMode = homeMode;
    if (!on) {
      for (const id of [...this.scopes.keys()]) this.dropScope(id);
      this.tokens.clearAll(this.list.map((s) => s.id));
      try {
        this.tab.removeItem(PENDING_KEY);
      } catch {
        /* nothing kept */
      }
      this.adding = false;
      this.session = "";
      this.only = null;
    }
    this.publish();
  }

  /** A different home account must never inherit the previous account's sign-ins. */
  resetSession(): void {
    this.stop();
    this.tokens.clearAll(this.list.map((s) => s.id));
    this.tab.removeItem(PENDING_KEY);
    this.only = null;
    this.session = "";
    this.adding = false;
    this.publish();
  }

  /** start connects every signed-in source. */
  start(): void {
    this.started = true;
    if (!this.enabled) return this.publish();
    for (const s of this.list) if (this.tokens.signedIn(s.id)) this.connect(s);
    this.publish();
  }

  /** stop disconnects every source (the home server signed out); tokens stay. */
  stop(): void {
    this.started = false;
    for (const id of [...this.scopes.keys()]) this.dropScope(id);
    this.publish();
  }

  /** scope is a source's live parts while it is signed in. */
  scope(id: string): SourceScope | undefined {
    return this.scopes.get(id);
  }

  /** source is the source with this id. */
  source(id: string): Source | undefined {
    return this.list.find((s) => s.id === id);
  }

  /** follow applies the home library's search and chips to every source. */
  follow(f: LibraryFilters, groupBy: GroupBy): void {
    if (this.groupBy !== groupBy) {
      this.groupBy = groupBy;
      for (const sc of this.scopes.values()) sc.library.setGroupBy(groupBy);
    }
    if (f.machine || f.session) this.setOnly("home");
    const next = sourceFilters(f);
    if (this.filters && JSON.stringify(this.filters) === JSON.stringify(next)) return;
    this.filters = next;
    for (const sc of this.scopes.values()) {
      sc.library.setFilters(this.only === sc.source.id ? { ...next, session: this.session } : next);
    }
  }

  /** setAdding opens or closes the Add a source dialog. */
  setAdding(on: boolean): void {
    this.adding = on && this.enabled;
    this.publish();
  }

  /** setOnly shows one source ("home" for this server), or every source (null). */
  setOnly(id: string | null, session = ""): void {
    if (this.only === id && this.session === session) return;
    const prev = this.only;
    const oldSession = this.session;
    this.only = id;
    this.session = session;
    if (oldSession && prev && prev !== id) this.scope(prev)?.library.setFilters((f) => ({ ...f, session: "" }));
    if (id && (session || oldSession)) this.scope(id)?.library.setFilters((f) => ({ ...f, session }));
    this.publish();
  }

  /** add puts a server in the list; the caller signs in next. */
  add(url: string): { ok: true; source: Source } | { ok: false; error: string } {
    if (!this.enabled) return { ok: false, error: "This server doesn't let its web app add other servers." };
    const r = addSource(this.list, url, this.now());
    if (!r.ok) return r;
    const { id, url: address } = r.source;
    if (id === "home" || id === sourceId(this.d.origin) || id === sourceId(this.d.homeApi || this.d.origin)) {
      return { ok: false, error: "That's this server." };
    }
    const u = new URL(address);
    if (u.pathname !== "/") return { ok: false, error: "Enter the server address without a path." };
    if (u.protocol !== "https:" && !["localhost", "127.0.0.1", "[::1]"].includes(u.hostname)) {
      return { ok: false, error: "Use an https:// address for this server." };
    }
    if (this.nameTaken(id, r.source.name)) r.source.name = id;
    this.list = r.list;
    this.saveList();
    this.publish();
    return { ok: true, source: r.source };
  }

  private nameTaken(id: string, name: string): boolean {
    const same = (other: string) => other.toLowerCase() === name.toLowerCase();
    return (id !== "home" && same(this.homeName)) || this.list.some((s) => s.id !== id && same(s.name));
  }

  rename(id: string, value: string): string | undefined {
    const name = value.trim().replace(/\s+/g, " ");
    if (!name) return "Enter a name.";
    if (this.nameTaken(id, name)) return `Another source is already called ${name}`;
    if (id === "home") {
      this.homeName = name;
      this.d.shelf.setItem(HOME_NAME_KEY, name);
    } else {
      this.list = renameSource(this.list, id, name);
      this.saveList();
    }
    this.publish();
  }

  /** signIn opens the source's sign-in page; it comes back to CALLBACK_PATH with a code. */
  async signIn(id: string): Promise<void> {
    const s = this.source(id);
    if (!s || !this.enabled) return;
    try {
      const p = await createPkce(this.d.crypto ?? webCrypto);
      const pending: Pending = { id, verifier: p.verifier, state: p.state };
      this.tab.setItem(PENDING_KEY, JSON.stringify(pending));
      this.d.assign(signInUrl(s.url, p, this.d.origin + CALLBACK_PATH));
    } catch {
      this.d.onSignInError?.("Couldn't start sign-in. Open Cadenza over HTTPS and allow browser storage.");
    }
  }

  /**
   * finishSignIn redeems the code the callback page got; it runs in the
   * callback window. Returns the source's id, or throws why it failed.
   */
  async finishSignIn(returnUrl: string, deviceName: string): Promise<string> {
    const pending = readPending(this.tab);
    if (!pending) throw new Error("That sign-in has expired. Add the server again.");
    const r = readSignInReturn(returnUrl, pending.state);
    if (!r.ok) throw new Error(r.error);
    const s = this.source(pending.id);
    if (!s) throw new Error("That server isn't in your list any more.");
    const tokens = await exchangeCode(this.d.fetch, sourceApiUrl(s.url), r.code, pending.verifier, deviceName);
    this.tab.removeItem(PENDING_KEY);
    if (!this.readList().some((v) => v.id === s.id && v.url === s.url)) throw new Error("That server was removed.");
    this.tokens.set(s.id, tokens);
    return s.id;
  }

  /** signedInElsewhere picks up changes made in other tabs. */
  signedInElsewhere(): void {
    this.list = this.readList();
    if (this.only && this.only !== "home" && !this.source(this.only)) this.setOnly(null);
    for (const id of [...this.scopes.keys()]) if (!this.source(id) || !this.tokens.signedIn(id)) this.dropScope(id);
    for (const s of this.list) if (this.tokens.signedIn(s.id) && !this.scopes.has(s.id)) this.connect(s);
    this.publish();
  }

  /** signOut ends this device's sign-in to a source; the source stays in the list. */
  async signOut(id: string): Promise<void> {
    const sc = this.scopes.get(id);
    if (sc) await sc.client.call("logout").catch(() => undefined);
    this.tokens.clear(id);
  }

  /** remove signs out of a source and drops it from this device. Nothing on it changes. */
  async remove(id: string): Promise<void> {
    await this.signOut(id);
    this.list = removeSource(this.list, id);
    this.saveList();
    if (this.only === id) this.setOnly(null);
    this.publish();
  }

  private tokensChanged(id: string): void {
    const s = this.source(id);
    if (!s) return;
    if (this.tokens.signedIn(id)) {
      if (!this.scopes.has(id)) this.connect(s);
    } else this.dropScope(id);
    this.publish();
  }

  private connect(s: Source): void {
    if (!this.enabled || !this.started || this.scopes.has(s.id)) return;
    const api = sourceApiUrl(s.url);
    const client = createClient({
      baseUrl: api,
      token: () => this.tokens.token(s.id),
      fetch: this.tokens.fetchFor(s.id, api),
      onUnauthorized: () => {
        if (this.scope(s.id)?.client === client) this.tokens.clear(s.id);
      },
    });
    const library = new LibraryStore({ client, groupBy: this.groupBy });
    const sync = new SyncEngine({
      client,
      storage: memoryStorage(),
      eventSource: null, // an EventSource can't carry a token: poll this source's changes
      pollMs: this.d.pollMs,
      onEvent: () => library.changed(),
    });
    library.subscribe(() => this.libraryChanged(s.id));
    this.scopes.set(s.id, { source: s, client, library, sync });
    client.call("version").then(
      (v) => {
        if (this.scope(s.id)?.client !== client) return;
        this.modes.set(s.id, v.mode);
        this.publish();
      },
      () => undefined,
    );
    if (this.filters) library.setFilters({ ...this.filters, session: this.only === s.id ? this.session : "" });
    else void library.reload();
    void sync.start();
  }

  private dropScope(id: string): void {
    const sc = this.scopes.get(id);
    if (!sc) return;
    this.scopes.delete(id);
    sc.library.stop();
    void sc.sync.clear();
    this.needs.delete(id);
    this.lastOk.delete(id);
  }

  private libraryChanged(id: string): void {
    const sc = this.scopes.get(id);
    if (!sc) return;
    const st = sc.library.getState();
    if (st.ready && !st.loading && !st.error) this.lastOk.set(id, this.now());
    const n = st.counts?.needs_you;
    if (n !== undefined && !st.error) {
      const was = this.needs.get(id);
      this.needs.set(id, n);
      if (was !== undefined && n > was) this.d.onNeedsYou?.(this.source(id)?.name ?? sc.source.name, n);
    }
    this.publish();
  }

  private publish(): void {
    const sources: SourceView[] = this.enabled
      ? this.list.map((source) => {
          const sc = this.scopes.get(source.id);
          const signedIn = this.tokens.signedIn(source.id);
          const mode = this.modes.get(source.id);
          if (!sc)
            return {
              source,
              status: signedIn ? "loading" : "signed-out",
              needs: 0,
              total: 0,
              matching: 0,
              starred: 0,
              ...(mode ? { mode } : {}),
            };
          const st = sc.library.getState();
          const status = statusOf(signedIn, st);
          const lastOk = this.lastOk.get(source.id);
          return {
            source,
            status,
            needs: st.counts?.needs_you ?? 0,
            total: st.counts?.total ?? 0,
            matching: st.counts?.matching ?? 0,
            starred: st.counts?.starred ?? 0,
            ...(mode ? { mode } : {}),
            ...(status === "offline" && lastOk ? { lastOk } : {}),
          };
        })
      : [];
    this.state = {
      enabled: this.enabled,
      sources,
      homeMode: this.homeMode,
      homeName: this.homeName,
      session: this.session,
      only: this.enabled ? this.only : null,
      adding: this.adding,
    };
    for (const f of this.listeners) f();
  }
}
