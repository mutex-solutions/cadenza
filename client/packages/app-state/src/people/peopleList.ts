/**
 * The people in a field that takes several: a box for each, and what is still typed. It knows nothing of what they are
 * chosen for: whoever makes one gives it the check of an address, and reads `boxes`.
 */
import { newId } from "../artifact/newId.ts";
import { endOfPeople, isPeople, splitPeople } from "./split.ts";

/** One person in the field. */
export interface PersonBox {
  readonly id: string;
  /** As it is shown and used: "mai@example.com", "@bao". */
  readonly name: string;
  /** Why this can't be a person: it has to be changed or removed. */
  readonly wrong?: string;
  /** Why the last try didn't work; it can be tried again. */
  readonly failed?: string;
}

export interface PeopleState {
  readonly boxes: readonly PersonBox[];
  readonly typed: string;
  /** What just changed, for a screen reader. */
  readonly said: string;
  /** Something is being done with the boxes: they can't be changed or removed. */
  readonly busy: boolean;
}

/** Says how a typed address is written, or why it is none. */
export type ReadPerson = (typed: string) => { name: string; wrong?: string };

/** The most boxes at once; more stays typed. */
const MOST = 60;

const countPeople = (n: number): string => (n === 1 ? "1 person" : `${n} people`);
/** One person however their address is written. */
const sameAs = (name: string): string => name.replace(/^@/, "").toLowerCase();

export class PeopleList {
  private state: PeopleState = { boxes: [], typed: "", said: "", busy: false };
  private readonly listeners = new Set<() => void>();

  constructor(private readonly read: ReadPerson) {}

  getState = (): PeopleState => this.state;

  subscribe = (fn: () => void): (() => void) => {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  };

  private set(change: Partial<PeopleState>): void {
    this.state = { ...this.state, ...change };
    for (const fn of this.listeners) fn();
  }

  /** The field's text as it is now. Each entry a comma ended becomes a box, and all of a list that arrived at once. */
  type(text: string): void {
    const pasted = text.length - this.state.typed.length > 1 && isPeople(text);
    const end = pasted ? text.length : endOfPeople(text);
    if (end) this.take(text.slice(0, end), text.slice(end).trimStart());
    else this.set({ typed: text.trimStart() });
  }

  /** Pasted text with several people in it: each is a box, and so is what was typed before it. False for anything else. */
  paste(text: string): boolean {
    if (!isPeople(text)) return false;
    this.take(`${this.state.typed},${text}`, "");
    return true;
  }

  /** What is typed becomes a box (Enter). */
  add(): void {
    this.take(this.state.typed, "");
  }

  private take(text: string, typed: string): void {
    const boxes = [...this.state.boxes];
    const names = splitPeople(text);
    const said: string[] = [];
    while (names.length && boxes.length < MOST) {
      const { name, wrong } = this.read(names.shift() ?? "");
      if (boxes.some((b) => sameAs(b.name) === sameAs(name))) {
        said.push(`${name} is already in the list.`);
        continue;
      }
      boxes.push(wrong ? { id: newId(), name, wrong } : { id: newId(), name });
      said.push(wrong ? `${name}: ${wrong}` : `${name} added.`);
    }
    // A long list isn't read out name by name.
    const change = said.length > 3 ? `${boxes.length - this.state.boxes.length} added.` : said.join(" ");
    this.set({
      boxes,
      typed: [...names, typed].filter(Boolean).join(", "),
      said: change && `${change} ${countPeople(boxes.length)}.`,
    });
  }

  remove(id: string): void {
    const box = this.state.boxes.find((b) => b.id === id);
    if (!box || this.state.busy) return;
    const boxes = this.state.boxes.filter((b) => b !== box);
    this.set({ boxes, said: `${box.name} removed. ${countPeople(boxes.length)}.` });
  }

  /** Backspace in the empty field. */
  removeLast(): void {
    const last = this.state.boxes.at(-1);
    if (last && !this.state.typed) this.remove(last.id);
  }

  /** Puts a box back into the field as text, to correct it; what was typed becomes a box first. */
  change(id: string): void {
    const box = this.state.boxes.find((b) => b.id === id);
    if (!box || this.state.busy) return;
    this.set({ boxes: this.state.boxes.filter((b) => b !== box) });
    if (this.state.typed.trim()) this.add();
    this.set({ typed: box.name, said: `Change ${box.name}.` });
  }

  /** The people to do something with: what is typed counts, what is wrong doesn't. */
  ready(): PersonBox[] {
    return this.state.boxes.filter((b) => !b.wrong);
  }

  /** How many `ready` has once what is typed is a box too. */
  count(): number {
    const seen = new Set(this.ready().map((b) => sameAs(b.name)));
    for (const typed of splitPeople(this.state.typed)) {
      const { name, wrong } = this.read(typed);
      if (!wrong) seen.add(sameAs(name));
    }
    return Math.min(seen.size, MOST);
  }

  /** While busy the boxes only change by done and failed. */
  busy(on: boolean): void {
    this.set({ busy: on, ...(on ? { boxes: this.state.boxes.map(({ failed: _, ...b }) => b) } : {}) });
  }

  /** It worked for this person: the box goes. */
  done(id: string): void {
    this.set({ boxes: this.state.boxes.filter((b) => b.id !== id) });
  }

  /** It didn't: the box stays and says why. With fresh the next try is a new one. */
  failed(id: string, why: string, fresh = false): void {
    const box = this.state.boxes.find((b) => b.id === id);
    if (!box) return;
    const now = { ...box, id: fresh ? newId() : id, failed: why };
    this.set({ boxes: this.state.boxes.map((b) => (b === box ? now : b)), said: `${box.name}: ${why}` });
  }
}

/** Why some text stays in the field, or "". */
export function fullLine({ boxes, typed }: PeopleState): string {
  return boxes.length >= MOST && typed ? `At most ${MOST} people at a time. The rest stays in the field until these are done.` : "";
}

/** What the empty field says. */
export const peoplePlaceholder = ({ boxes }: PeopleState): string => (boxes.length ? "Add more" : "Add @handles or emails");
