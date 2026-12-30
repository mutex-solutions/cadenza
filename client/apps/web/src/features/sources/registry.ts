// The other servers this web app shows next to its own, each with its own PKCE tokens, library store and live
// updates. One failing never touches another.
import { connect } from "../../app/live.ts";
import { forgetMarks } from "../../app/activeMarks.ts";
import { noWayTo, offlineNow } from "../../app/noWayTo.ts";
import { keptSaves } from "../../app/kept.ts";
import {
  ownWork,
  addSource,
  createPkce,
  readVersion,
  removeSource,
  renameSource,
  serializeSources,
  signInUrl,
  type GroupBy,
  type LibraryFilters,
  type Source,
} from "@cadenza/app-state";
import { LibraryStore, SourceTokens } from "@cadenza/app-state/web";
import { createClient, deviceChange, memoryStorage, noting, readArtifact, type AskedReads } from "@cadenza/app-transport";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { forgetWords } from "../../app/unsentWords.ts";
import { askNow } from "./askNow.ts";
import { OwedSignOuts } from "./owedSignOuts.ts";
import { homeIds, readList } from "./sourceList.ts";
import { dropPending, forgetKept, HOME_NAME_KEY, keep, LIST_KEY, PENDING_KEY, read, takeList } from "./sourcesKept.ts";
import { sourceNames } from "./sourceNames.ts";
import { CALLBACK_PATH, emptySources, homeNameOf, registryLoaded, type Known } from "./sourcesStart.ts";
import { reachSource, type Reached } from "./reachSource.ts";
import { notifyNeedsYou } from "./notifyNeedsYou.ts";
import { followSources } from "./pictures.ts";
import { refuseAddress } from "./refuseAddress.ts";
import {
  isAway,
  signInBlock,
  sourceFilters,
  viewOf,
  webCrypto,
  type Pending,
  type RegistryDeps,
  type SourceScope,
  type SourcesState,
  type SourceView,
} from "./sourceModel.ts";

export class SourceRegistry {
  readonly tokens: SourceTokens;
  private readonly d: RegistryDeps;
  private readonly owed: OwedSignOuts;
  /** Why this page can't sign in to another source, "" when it can (signInBlock). */
  readonly noSignIn: string;
  readonly now: () => number;
  private list: Source[];
  private readonly scopes = new Map<string, SourceScope & { cancelAsk(): void }>();
  private readonly lastOk = new Map<string, number>();
  private readonly needs = new Map<string, number>();
  private readonly listeners = new Set<() => void>();
  private enabled = false;
  private started = false;
  private filters: LibraryFilters | null = null;
  private only: string | null = null;
  private readonly modes = new Map<string, string>();
  private homeMode = "";
  private hostedOff = false;
  private homeName: string;
  /** The signed-in home account (Me.owner_id), "" while unknown or signed out. */
  private account = "";
  private session = "";
  private groupBy: GroupBy = "date";
  private adding = false;
  private addingUrl = "";
  private state: SourcesState;

  constructor(d: RegistryDeps) {
    this.d = d;
    this.now = d.now ?? Date.now;
    this.tokens = new SourceTokens({ shelf: d.shelf, fetch: d.fetch, now: this.now, exclusive: d.exclusive });
    this.owed = new OwedSignOuts(d, this.now);
    this.noSignIn = signInBlock(d.origin);
    this.homeName = read(d.shelf, HOME_NAME_KEY) || homeNameOf(d.origin);
    this.list = readList(d);
    this.state = emptySources(this.homeName);
    this.tokens.onChange((id) => this.tokensChanged(id));
  }

  subscribe = (fn: () => void): (() => void) => {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  };

  getState = (): SourcesState => this.state;

  /** Starts with what was said before this had loaded. What that ended is gone already (sourcesKept.ts). */
  begin({ enabled, homeMode, hostedOff, account }: Known): void {
    this.subscribe(() => followSources(this));
    this.enabled = enabled;
    this.homeMode = homeMode;
    this.hostedOff = hostedOff;
    this.account = account;
    this.publish();
  }

  homeIds(): string[] {
    return homeIds(this.d);
  }

  private saveList(): void {
    keep(this.d.shelf, LIST_KEY, serializeSources(this.list));
  }

  /** setEnabled follows the home server's web_sources (off keeps no other source or token here); hostedOff hides Cadenza Hosted. */
  setEnabled(on: boolean, homeMode = "", hostedOff = false): void {
    this.enabled = on;
    this.homeMode = homeMode;
    this.hostedOff = hostedOff;
    if (!on) {
      for (const id of [...this.scopes.keys()]) this.dropScope(id);
      this.tokens.clearAll(this.list.map((s) => s.id));
      for (const s of this.list) forgetWords(s.id);
      this.owed.clear();
      dropPending(this.d);
      this.adding = false;
      this.session = "";
      this.only = null;
    }
    this.publish();
  }

  /** setAccount follows the signed-in home account. Another account starts with no sources, names or tokens, so
   * it never sees the previous account's servers or uses its sign-ins.
   */
  setAccount(account: string): void {
    if (!account) return;
    if (takeList(this.d, account)) this.forgetDevice();
    this.account = account;
    this.publish();
  }

  /** Ends every sign-in. Only a replacement home keeps the list. */
  forgetDevice(replacement?: string): void {
    for (const id of [...this.scopes.keys()]) this.dropScope(id);
    this.tokens.clearAll(this.list.map((s) => s.id));
    this.list = replacement ? readList(this.d) : [];
    this.homeName = homeNameOf(this.d.origin);
    forgetKept(this.d, replacement);
    this.only = null;
  }

  /** Ends a source's sign-in: here at once, and on the source now or when it can next be reached. */
  private async leave(s: Source): Promise<void> {
    const [refresh, access] = [this.tokens.refreshToken(s.id), this.tokens.token(s.id)];
    this.tokens.clear(s.id);
    if (refresh) await this.owed.end(s.url, refresh, access);
  }

  /** Tells the sources that were out of reach of the sign-outs they missed. */
  retrySignOuts(): void {
    if (this.enabled) this.owed.retry();
  }

  /** Asks every source now, also those that still count as there. */
  askNow(): void {
    for (const sc of this.scopes.values()) sc.ask();
  }

  /** Tells the sources of the sign-ins that ended before this had loaded, whether it reaches them otherwise or not. */
  tellEnded(): void {
    this.owed.retry();
  }

  /** The home account signed out: every source's sign-in ends, so a different home account never inherits them. */
  resetSession(): void {
    for (const s of this.list) void this.leave(s);
    this.stop();
    this.tokens.clearAll(this.list.map((s) => s.id));
    dropPending(this.d);
    this.account = "";
    this.only = null;
    this.session = "";
    this.adding = false;
    this.publish();
  }

  start(): void {
    this.started = true;
    if (!this.enabled) return this.publish();
    for (const s of this.list) if (this.tokens.signedIn(s.id)) this.connect(s);
    this.retrySignOuts();
    this.publish();
  }

  /** stop disconnects every source; tokens stay. */
  stop(): void {
    this.started = false;
    for (const id of [...this.scopes.keys()]) this.dropScope(id);
    this.publish();
  }

  scope(id: string): SourceScope | undefined {
    return this.scopes.get(id);
  }

  source(id: string): Source | undefined {
    return this.list.find((s) => s.id === id);
  }

  /** follow applies the home library's search and chips to the shown sources only; hidden ones never get it. */
  follow(f: LibraryFilters, groupBy: GroupBy): void {
    if (this.groupBy !== groupBy) {
      this.groupBy = groupBy;
      for (const sc of this.scopes.values()) sc.library.setGroupBy(groupBy);
    }
    if (f.machine || f.session) this.setOnly("home");
    const next = sourceFilters(f);
    if (this.filters && JSON.stringify(this.filters) === JSON.stringify(next)) return;
    this.filters = next;
    this.pushFilters();
  }

  private pushFilters(): void {
    const f = this.filters;
    if (!f) return;
    for (const sc of this.scopes.values()) {
      if (this.only && this.only !== sc.source.id) continue;
      sc.library.setFilters(this.only ? { ...f, session: this.session } : f);
    }
  }

  /** setAdding opens or closes Add server, with its address filled in when one is given. */
  setAdding(on: boolean, url = ""): void {
    this.adding = on && this.enabled;
    this.addingUrl = url;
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
    // The sources now shown catch up with the search they didn't get while hidden.
    if (!id || id !== prev) this.pushFilters();
    this.publish();
  }

  /** The New button: every source shown makes its order new. Answers with the newest row that waited in each. */
  sortShown(): { library: LibraryStore; row: LibraryItem }[] {
    const shown = [...this.scopes.values()].filter((sc) => !this.only || this.only === sc.source.id);
    return shown.flatMap(({ library }) => {
      const row = library.sort();
      return row ? [{ library, row }] : [];
    });
  }

  private validate(url: string): ReturnType<typeof addSource> {
    if (!this.enabled) return { ok: false, error: "This server doesn't let its web app add other servers." };
    if (this.noSignIn) return { ok: false, error: this.noSignIn };
    const r = addSource(this.list, url, this.now());
    const error = r.ok ? refuseAddress(r.source, this.homeIds(), this.hostedOff) : undefined;
    return error ? { ok: false, error } : r;
  }

  /** check asks the address whether it is a Cadenza server before anything is added or the tab leaves: an error, or its mode. */
  async check(url: string): Promise<Reached> {
    const r = this.validate(url);
    return r.ok ? reachSource(this.d.fetch, r.source.url) : { error: r.error };
  }

  /** add puts a server in the list; the caller signs in next. */
  add(url: string): { ok: true; source: Source } | { ok: false; error: string } {
    const r = this.validate(url);
    if (!r.ok) return r;
    const { id } = r.source;
    if (this.nameTaken(id, r.source.name)) r.source.name = id;
    // A newly added server starts signed out, whatever an older entry left behind. Words left there are looked at when
    // somebody signs in (enterSource): the same person has them again.
    this.tokens.clear(id);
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
    if (!s || !this.enabled || !this.account) return;
    if (this.noSignIn) return this.d.onSignInError?.(this.noSignIn);
    try {
      const p = await createPkce(this.d.crypto ?? webCrypto);
      const pending: Pending = { id, url: s.url, verifier: p.verifier, state: p.state, account: this.account, at: this.now() };
      (this.d.tab ?? this.d.shelf).setItem(PENDING_KEY, JSON.stringify(pending));
      this.d.assign(signInUrl(s.url, p, this.d.origin + CALLBACK_PATH));
    } catch {
      this.d.onSignInError?.("Couldn't start sign-in. Allow this site to store data in the browser, then try again.");
    }
  }

  /** The sign-in on its way in this tab, used up as it is read (finish.ts). */
  takePending(): unknown {
    const raw = read(this.d.tab ?? this.d.shelf, PENDING_KEY);
    dropPending(this.d);
    return raw;
  }

  /** The plain fetch, without any token. */
  get fetch(): typeof fetch {
    return this.d.fetch;
  }

  /** Whether the source is still in this device's list at this address. */
  listed(id: string, url: string): boolean {
    return readList(this.d).some((v) => v.id === id && v.url === url);
  }

  /** Whether web sources are on and this is still the signed-in home account. */
  current(account: string): boolean {
    return this.enabled && !!account && this.account === account;
  }

  /** signedInElsewhere picks up changes made in other tabs. */
  signedInElsewhere(): void {
    this.list = readList(this.d);
    this.homeName = read(this.d.shelf, HOME_NAME_KEY) || homeNameOf(this.d.origin);
    if (this.only && this.only !== "home" && !this.source(this.only)) this.setOnly(null);
    for (const id of [...this.scopes.keys()]) if (!this.source(id) || !this.tokens.signedIn(id)) this.dropScope(id);
    for (const s of this.list) if (this.tokens.signedIn(s.id) && !this.scopes.has(s.id)) this.connect(s);
    this.publish();
  }

  /** signOut ends this device's sign-in to a source; the source stays in the list. */
  async signOut(id: string): Promise<void> {
    const s = this.source(id);
    const told = s && this.leave(s);
    forgetWords(id);
    // Never wait long for the source: the token and the words here are gone already.
    if (told) await Promise.race([told, new Promise((ok) => setTimeout(ok, 3000))]);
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
    const api = s.url;
    const reads: AskedReads = { asked: [] };
    const direct = createClient({
      baseUrl: api,
      token: () => this.tokens.token(s.id),
      session: () => this.tokens.session(s.id, api),
      onUnauthorized: () => {
        if (this.scope(s.id)?.client === client) this.tokens.clear(s.id);
      },
      showsAuthors: "asked",
      showsDrawings: true,
      noWay: noWayTo(api),
      offline: offlineNow,
    });
    const { client, own } = ownWork(noting(direct, reads), (id) => library.changed(id), keptSaves);
    const changes = askNow(client, this.now);
    const library = new LibraryStore({ client, groupBy: this.groupBy, defer: changes.defer });
    const sync = connect({
      libraryOnly: true,
      client: changes.client,
      reads,
      storage: memoryStorage(),
      eventSource: null, // an EventSource can't carry a token: poll this source's changes
      pollMs: this.d.pollMs,
      onEvent: (e) => {
        const read = readArtifact(e);
        if (read) return library.markSeen(read, e.at);
        if (!deviceChange(e.kind)) library.changed(own(e));
        this.d.onEvent?.(client, e, s.id);
      },
      onResync: () => library.changed(),
      onGone: (id) => this.d.recent?.gone(s.id, id),
    });
    library.subscribe(() => {
      changes.rows(library.getState().error);
      this.libraryChanged(s.id);
    });
    // Asking for changes is the first to find the server gone, or back.
    let away = false;
    sync.subscribe((now) => {
      const was = away;
      away = isAway(now);
      if (away !== was && this.scope(s.id)?.sync === sync) this.publish();
    });
    const ask = () => changes.ask({ sync, library });
    this.scopes.set(s.id, { source: s, client, library, sync, ask, cancelAsk: () => changes.rows() });
    readVersion(client).then(
      (v) => {
        if (this.scope(s.id)?.client !== client) return;
        this.modes.set(s.id, v.mode);
        this.publish();
      },
      () => undefined,
    );
    if (this.filters && (!this.only || this.only === s.id))
      library.setFilters({ ...this.filters, session: this.only === s.id ? this.session : "" });
    else void library.reload();
    void sync.start();
  }

  private dropScope(id: string): void {
    const sc = this.scopes.get(id);
    if (!sc) return;
    this.scopes.delete(id);
    forgetMarks(sc.client);
    sc.cancelAsk();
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
      if (this.d.toaster && was !== undefined && n > was)
        notifyNeedsYou(this.d.toaster, sourceNames(this.state).name(id) ?? sc.source.name, n);
    }
    this.publish();
  }

  private publish(): void {
    const sources: SourceView[] = this.enabled
      ? this.list.map((source) => {
          const { id } = source;
          const scope = this.scopes.get(id);
          return viewOf(source, {
            signedIn: this.tokens.signedIn(id),
            library: scope?.library.getState(),
            away: scope && isAway(scope.sync.getState()),
            lastOk: this.lastOk.get(id),
            mode: this.modes.get(id),
          });
        })
      : [];
    this.state = {
      enabled: this.enabled,
      sources,
      homeMode: this.homeMode,
      homeName: this.homeName,
      hostedOff: this.hostedOff,
      session: this.session,
      only: this.enabled ? this.only : null,
      adding: this.adding,
      addingUrl: this.addingUrl,
    };
    for (const f of this.listeners) f();
  }
}

registryLoaded(SourceRegistry);
