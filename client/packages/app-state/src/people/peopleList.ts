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

const CANT_CHANGE = "Send or remove some before you change a marked one.";

const countPeople = (n: number): string => (n === 1 ? "1 person" : `${n} people`);
/** One person however their address is written. */
const sameAs = (name: string): string => name.replace(/^@/, "").toLowerCase();

/** Whether all that is typed fits in boxes once one of them is back in the field. */
const roomToChange = ({ boxes, typed }: PeopleState): boolean => boxes.length - 1 + splitPeople(typed).length <= MOST;

/**
 * Whether people arrived behind the text there was, as a phone gives a paste. A list that replaced the text can start with
 * the same letters: "mai", then "mai@x.com, bao@x.com".
 */
function arrivedAfter(before: string, text: string): boolean {
  const added = text.slice(before.length);
  const oneAddress = added.startsWith("@") && /^[^@]+@[^@]+\.[^@]+$/.test(splitPeople(text)[0] ?? "");
  return text.startsWith(before) && isPeople(added) && !oneAddress;
}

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
    const before = this.state.typed;
    const pasted = text.length - before.length > 1 && isPeople(text);
    if (pasted && arrivedAfter(before, text)) return void this.paste(text.slice(before.length));
    const end = pasted ? text.length : endOfPeople(text);
    if (end) this.take(splitPeople(text.slice(0, end)), text.slice(end).trimStart());
    else this.set({ typed: text.trimStart() });
  }

  /**
   * Pasted text with several people in it: each is a box, and so is what was typed before it, without what was selected
   * (from, to). False for anything else.
   */
  paste(text: string, from = 0, to = 0): boolean {
    if (!isPeople(text)) return false;
    const { typed } = this.state;
    const kept = splitPeople(typed.slice(0, from) + typed.slice(to)).filter((name) => name !== "@");
    this.take([...kept, ...splitPeople(text)]);
    return true;
  }

  /** What is typed becomes a box (Enter). */
  add(): void {
    this.take(splitPeople(this.state.typed));
  }

  /** Somebody chosen beside the field; what is typed stays typed. */
  put(name: string): void {
    this.take([name], this.state.typed);
  }

  private take(entries: string[], typed = ""): void {
    const { boxes, rest, said } = this.fill(entries);
    // A long list isn't read out name by name.
    const change = said.length > 3 ? `${boxes.length - this.state.boxes.length} added.` : said.join(" ");
    this.set({
      boxes,
      typed: [...rest, typed].filter(Boolean).join(", "),
      said: change && `${change} ${countPeople(boxes.length)}.`,
    });
  }

  /** The boxes with these entries added, as many as fit. */
  private fill(entries: string[]): { boxes: PersonBox[]; rest: string[]; said: string[] } {
    const boxes = [...this.state.boxes];
    const names = [...entries];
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
    return { boxes, rest: names, said };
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
    if (!roomToChange(this.state)) return this.set({ said: CANT_CHANGE });
    this.set({ boxes: this.state.boxes.filter((b) => b !== box) });
    if (this.state.typed.trim()) this.add();
    this.set({ typed: box.name, said: `Change ${box.name}.` });
  }

  /** The people to do something with: what is typed counts, what is wrong doesn't. */
  ready(): PersonBox[] {
    return this.state.boxes.filter((b) => !b.wrong);
  }

  /** The names `ready` has once what is typed is boxes too. */
  next(): string[] {
    return this.fill(splitPeople(this.state.typed)).boxes.flatMap((b) => (b.wrong ? [] : b.name));
  }

  /** Marks every @handle: on another server it can be somebody else, so each is looked at again. */
  doubtHandles(why: string): void {
    if (this.state.busy || !this.state.boxes.some((b) => b.name.startsWith("@"))) return;
    this.set({ boxes: this.state.boxes.map((b) => (b.name.startsWith("@") ? { ...b, wrong: why } : b)), said: why });
  }

  count(): number {
    return this.next().length;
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

/** Why some text stays in the field, and why a marked box can't be put back into it, or "". */
export function fullLine(state: PeopleState): string {
  const { boxes, typed } = state;
  const lines: string[] = [];
  if (boxes.length >= MOST && typed) lines.push(`At most ${MOST} people at a time. The rest stays in the field until these are done.`);
  if (boxes.some((b) => b.wrong ?? b.failed) && !roomToChange(state)) lines.push(CANT_CHANGE);
  return lines.join(" ");
}

/** What the empty field says. */
export const peoplePlaceholder = ({ boxes }: PeopleState, tell = false): string =>
  boxes.length ? "Add more" : tell ? "Tell people: @handle or email" : "Add @handles or emails";
