/** Whom a people field offers while you type: the server says who that is. A whole @name or email works without it. */
import { ApiError, type Client } from "@cadenza/app-transport";
import type { FoundPerson } from "@cadenza/app-transport/api";
import { fitsPerson } from "../library/searchWords.ts";
import { nextTryIn } from "../nextTry.ts";
import { wasLine } from "./names.ts";

/** The server is asked once the typing rests this long: it answers 60 times a minute. */
const REST_MS = 300;
/** What was asked is not asked again for this long. */
const KEPT_MS = 60_000;
/** As many as the server lists at most. */
const MOST = 20;

/** What was asked, and whom the server gave; nobody yet while its answer is on the way. */
interface Asked {
  readonly at: number;
  readonly people?: readonly FoundPerson[];
}

export interface OffersState {
  readonly people: readonly FoundPerson[];
}

const NOBODY: OffersState = { people: [] };

/** A typed @name can have different casing from the same person in suggestions. */
export function unchosenPeople(found: readonly FoundPerson[], chosen?: readonly string[]): readonly FoundPerson[] {
  if (!chosen?.length) return found;
  const names = new Set(chosen.map((name) => name.toLowerCase()));
  return found.filter((p) => !names.has(`@${p.handle}`.toLowerCase()));
}

export class PeopleOffers {
  private state = NOBODY;
  private readonly listeners = new Set<() => void>();
  private timer: ReturnType<typeof setTimeout> | undefined;
  /** What is typed now; undefined while the field is not in use. */
  private typed: string | undefined;
  /** By what was asked, the latest answer last. */
  private readonly asked = new Map<string, Asked>();
  /** When the server, which had too many questions, takes one again. */
  private until = 0;
  /** A server before v0.3.8 has no list. */
  private none = false;

  constructor(private readonly client: Pick<Client, "call">) {}

  getState = (): OffersState => this.state;

  subscribe = (fn: () => void): (() => void) => {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  };

  private show(people: readonly FoundPerson[]): void {
    // The same people again are no new list: the row the arrow keys are on stays.
    if (JSON.stringify(people) === JSON.stringify(this.state.people)) return;
    this.state = people.length ? { people } : NOBODY;
    for (const fn of this.listeners) fn();
  }

  /** Looks for people who fit what is typed; with nothing typed, for those to offer first. */
  ask(typed: string): void {
    const q = typed.trim().replace(/^@/, "");
    // An email address says it all, and the list has none.
    if (this.none || q.includes("@")) return this.close();
    this.typed = q;
    this.look();
    this.plan();
  }

  /** What was asked for q within the last minute. */
  private kept(q: string): Asked | undefined {
    const last = this.asked.get(q.toLowerCase());
    return last && Date.now() - last.at < KEPT_MS ? last : undefined;
  }

  /** Shows whom the server gave for what is typed. Until it has answered: who fits of all it gave before. */
  private look(): void {
    const q = this.typed;
    if (q !== undefined) this.show(this.kept(q)?.people ?? this.fitting(q));
  }

  /** Asks for what is typed once the typing rests and the server takes a question. */
  private plan(): void {
    clearTimeout(this.timer);
    const q = this.typed;
    if (q === undefined || this.kept(q)) return;
    this.timer = setTimeout(() => void this.find(q), Math.max(REST_MS, this.until - Date.now()));
  }

  /** Who fits of everybody the server gave, those of its latest answers first. */
  private fitting(q: string): FoundPerson[] {
    const all = new Map<string, FoundPerson>();
    for (const { people } of [...this.asked.values()].reverse()) for (const p of people ?? []) if (!all.has(p.id)) all.set(p.id, p);
    return [...all.values()].filter((p) => fitsPerson(p, q)).slice(0, MOST);
  }

  private async find(q: string): Promise<void> {
    const key = q.toLowerCase();
    const before = this.asked.get(key);
    const at = Date.now();
    this.asked.set(key, { at, people: before?.people });
    try {
      const { people } = await this.client.call("people-find", { query: { q } });
      this.asked.delete(key);
      this.asked.set(key, { at, people });
      this.look();
    } catch (e) {
      if (before) this.asked.set(key, before);
      else this.asked.delete(key);
      if (e instanceof ApiError && e.status === 404) {
        this.none = true;
        return this.close();
      }
      // Any other error is quiet, and the next letter asks again.
      if (!(e instanceof ApiError && e.rateLimited)) return;
      this.until = Date.now() + nextTryIn(e, 1000);
      this.plan();
    }
  }

  /** The field was left, or somebody was chosen. An answer on its way shows nobody any more. */
  close(): void {
    clearTimeout(this.timer);
    this.typed = undefined;
    this.show([]);
  }
}

/** The small line under a person: "@mai.pham · was @maip until 2 March", with the server when there are several. */
export function offerLine(p: FoundPerson, server?: string): string {
  return [`@${p.handle}${server ? ` on ${server}` : ""}`, wasLine(p)].filter(Boolean).join(" · ");
}
