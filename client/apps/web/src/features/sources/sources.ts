// The other servers this web app shows, as the rest of the app sees them. Most people have none, so what talks to them
// (registry.ts) isn't in the first load: it comes with the page when this browser has other servers, and otherwise once
// somebody is signed in. What was asked for before it was there is done in the same order when it is.
import type { GroupBy, LibraryFilters } from "@cadenza/app-state";
import { untilLoaded } from "../../app/staleChunks.ts";
import type { SourceRegistry } from "./registry.ts";
import type { RegistryDeps, SourceScope, SourcesState } from "./sourceModel.ts";
import { emptySources, HOME_NAME_KEY, homeNameOf, LIST_KEY, OWED_KEY, whenRegistryLoads } from "./sourcesStart.ts";

type Registry = typeof SourceRegistry;

export class Sources {
  private readonly d: RegistryDeps;
  private real?: SourceRegistry;
  private readonly asked: ((r: SourceRegistry) => void)[] = [];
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
    try {
      return this.d.shelf.getItem(key) ?? "";
    } catch {
      return "";
    }
  }

  private use(R: Registry): void {
    const r = new R(this.d);
    this.real = r;
    for (const f of this.asked.splice(0)) f(r);
    if (this.followed) r.follow(...this.followed);
    r.subscribe(this.tell);
    this.tell();
  }

  private readonly tell = (): void => {
    for (const f of this.listeners) f();
  };

  private load(): void {
    if (this.real) return;
    this.loading ??= untilLoaded(() => import("./registry.ts")).then(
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
    if (this.listed() || this.kept(OWED_KEY).includes('"url"')) this.load();
  }

  /** Resolves when the servers this browser has can be shown: at once when there are none. */
  async ready(): Promise<void> {
    this.loadIfAny();
    await this.loading;
  }

  private ask(f: (r: SourceRegistry) => void, meanwhile?: Partial<SourcesState>): void {
    if (this.real) return f(this.real);
    this.asked.push(f);
    if (!meanwhile) return;
    this.state = { ...this.state, ...meanwhile };
    this.tell();
  }

  /** Everything else about the other servers. Only for files that import registry.ts, which then is there. */
  get full(): SourceRegistry {
    if (!this.real) throw new Error("Import sources/registry.ts where Sources.full is used.");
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
    this.ask((r) => r.setEnabled(on, homeMode, hostedOff), { enabled: on, homeMode, hostedOff });
  }

  setAccount(account: string): void {
    this.ask((r) => r.setAccount(account));
  }

  forgetDevice(): void {
    this.ask((r) => r.forgetDevice());
  }

  resetSession(): void {
    this.ask((r) => r.resetSession(), { adding: false });
  }

  start(): void {
    this.ask((r) => r.start());
    this.load();
  }

  stop(): void {
    this.ask((r) => r.stop());
  }

  signedInElsewhere(): void {
    this.ask((r) => r.signedInElsewhere());
    this.loadIfAny();
  }

  retrySignOuts(): void {
    this.real?.retrySignOuts();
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
