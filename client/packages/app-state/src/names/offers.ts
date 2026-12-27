/** Whom a people field offers while you type: the server says who that is. A whole @name or email works without it. */
import { ApiError, type Client } from "@cadenza/app-transport";
import type { FoundPerson } from "@cadenza/app-transport/api";
import { wasLine } from "./names.ts";

/** The server is asked once the typing rests this long: it answers 60 times a minute. */
const REST_MS = 200;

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
  private asked = 0;
  /** A server before v0.3.8 has no list. */
  private none = false;

  constructor(private readonly client: Pick<Client, "call">) {}

  getState = (): OffersState => this.state;

  subscribe = (fn: () => void): (() => void) => {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  };

  private show(people: readonly FoundPerson[]): void {
    if (!people.length && !this.state.people.length) return;
    this.state = people.length ? { people } : NOBODY;
    for (const fn of this.listeners) fn();
  }

  /** Looks for people who fit what is typed; with nothing typed, for those to offer first. */
  ask(typed: string): void {
    clearTimeout(this.timer);
    const mine = ++this.asked;
    const q = typed.trim().replace(/^@/, "");
    // An email address says it all, and the list has none.
    if (this.none || q.includes("@")) return this.show([]);
    this.timer = setTimeout(() => {
      this.client.call("people-find", { query: { q } }).then(
        ({ people }) => mine === this.asked && this.show(isWhole(people, q) ? [] : people),
        (e: unknown) => {
          if (e instanceof ApiError && e.status === 404) this.none = true;
          if (mine === this.asked) this.show([]);
        },
      );
    }, REST_MS);
  }

  /** The field was left, or somebody was chosen. An answer on its way is dropped. */
  close(): void {
    clearTimeout(this.timer);
    this.asked++;
    this.show([]);
  }
}

/** The one person there is to offer is typed already. */
function isWhole(people: readonly FoundPerson[], q: string): boolean {
  return people.length === 1 && people[0]?.handle === q.toLowerCase();
}

/** The small line under a person: "@mai.pham · was @maip until 2 March", with the server when there are several. */
export function offerLine(p: FoundPerson, server?: string): string {
  return [`@${p.handle}${server ? ` on ${server}` : ""}`, wasLine(p)].filter(Boolean).join(" · ");
}
