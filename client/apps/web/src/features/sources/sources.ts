// The other servers this web app shows, as the rest of the app sees them. Most people have none, so what talks to them
// (registry.ts) isn't in the first load: it comes with the page when this browser has other servers, and otherwise once
// somebody is signed in. What was asked for before it was there is done in the same order when it is, but for what ends
// sign-ins or forgets: that is done at once (sourcesKept.ts), as those it would find later are somebody else's.
import type { GroupBy, LibraryFilters } from "@cadenza/app-state";
import { byItself, untilLoaded } from "../../app/staleChunks.ts";
import type { SourceRegistry } from "./registry.ts";
import type { RegistryDeps, SourceScope, SourcesState } from "./sourceModel.ts";
import { closeKept, endKept, forgetKept, HOME_NAME_KEY, LIST_KEY, OWED_KEY, read, takeList } from "./sourcesKept.ts";
import { emptySources, homeNameOf, whenRegistryLoads, type Known } from "./sourcesStart.ts";

type Registry = typeof SourceRegistry;

export class Sources {
  private readonly d: RegistryDeps;
  private real?: SourceRegistry;
  private known: Known = { enabled: false, homeMode: "", hostedOff: false, account: "" };
  private asked: ((r: SourceRegistry) => void)[] = [];
  private followed?: [LibraryFilters, GroupBy];
  private loading?: Promise<void>;
  private readonly listeners = new Set<() => void>();
  private state: SourcesState;

  constructor(d: RegistryDeps) {
    this.d = d;
    this.state = emptySources(this.kept(HOME_NAME_KEY) || homeNameOf(d.origin));
    whenRegistryLoads((R) => this.use(R as Registry));
    if (!this.real) this.loadIfAny();
  }

  private kept(key: string): string {
    return read(this.d.shelf, key) ?? "";
  }

  private use(R: Registry): void {
    const r = new R(this.d);
    this.real = r;
    r.begin(this.known);
    for (const f of this.asked.splice(0)) f(r);
    if (this.followed) r.follow(...this.followed);
    r.subscribe(this.tell);
    this.tell();
  }

  private readonly tell = (): void => {
    for (const f of this.listeners) f();
  };

  /** `waits`: the first screen waits for it, so it says when it can't come. */
  private load(waits: boolean): void {
    if (this.real) return;
    this.loading ??= untilLoaded(() => import("./registry.ts"), waits ? undefined : byItself()).then(
      () => undefined,
      () => void (this.loading = undefined),
    );
  }

  /** Whether this browser has other servers in its list, known before anything has loaded. */
  listed(): boolean {
    return this.kept(LIST_KEY).includes('"url"');
  }

  /** Both lists are JSON; an entry in either has an address. */
  private loadIfAny(): void {
    if (this.listed() || this.kept(OWED_KEY).includes('"url"')) this.load(true);
  }

  /** Resolves when the servers this browser has can be shown: at once when there are none. */
  async ready(): Promise<void> {
    this.loadIfAny();
    await this.loading;
  }

  private ask(f: (r: SourceRegistry) => void, meanwhile?: Partial<SourcesState>): void {
    if (this.real) return f(this.real);
    this.asked.push(f);
    if (meanwhile) this.show(meanwhile);
  }

  private show(now: Partial<SourcesState>): void {
    this.state = { ...this.state, ...now };
    this.tell();
  }

  /** Everything else about the other servers. Only for files that import registry.ts, which then is there. */
  get full(): SourceRegistry {
    if (!this.real) throw new Error("import sources/registry.ts where Sources.full is used");
    return this.real;
  }

  subscribe = (fn: () => void): (() => void) => {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  };

  getState = (): SourcesState => this.real?.getState() ?? this.state;

  scope(id: string): SourceScope | undefined {
    return this.real?.scope(id);
  }

  setEnabled(on: boolean, homeMode = "", hostedOff = false): void {
    if (this.real) return this.real.setEnabled(on, homeMode, hostedOff);
    this.known = { ...this.known, enabled: on, homeMode, hostedOff };
    if (!on) {
      closeKept(this.d);
      this.setAdding(false);
      this.setOnly(null);
    }
    this.show({ enabled: on, homeMode, hostedOff });
  }

  setAccount(account: string): void {
    if (this.real) return this.real.setAccount(account);
    if (!account) return;
    if (takeList(this.d, account)) this.forgetDevice();
    this.known = { ...this.known, account };
  }

  forgetDevice(replacement?: string): void {
    if (this.real) return this.real.forgetDevice(replacement);
    forgetKept(this.d, replacement);
    this.setOnly(null);
    this.show({ homeName: homeNameOf(this.d.origin) });
  }

  resetSession(): void {
    if (this.real) return this.real.resetSession();
    endKept(this.d, (this.d.now ?? Date.now)());
    this.known = { ...this.known, account: "" };
    this.asked = [(r) => r.tellEnded()];
    this.show({ adding: false });
    this.loadIfAny();
  }

  start(): void {
    this.ask((r) => r.start());
    this.load(false);
  }

  stop(): void {
    this.ask((r) => r.stop());
  }

  signedInElsewhere(): void {
    if (this.real) this.real.signedInElsewhere();
    else this.loadIfAny();
  }

  retrySignOuts(): void {
    this.real?.retrySignOuts();
  }

  askNow(): void {
    this.real?.askNow();
  }

  follow(f: LibraryFilters, groupBy: GroupBy): void {
    if (this.real) this.real.follow(f, groupBy);
    else this.followed = [f, groupBy];
  }

  setAdding(on: boolean, url = ""): void {
    this.ask((r) => r.setAdding(on, url), { adding: on && this.state.enabled, addingUrl: url });
  }

  setOnly(id: string | null, session = ""): void {
    this.ask((r) => r.setOnly(id, session));
  }

  sortShown(): ReturnType<SourceRegistry["sortShown"]> {
    return this.real?.sortShown() ?? [];
  }
}
