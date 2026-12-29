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
  /** It may have worked: it is out of those to use until it is put back into the field, or removed and added again. */
  readonly held?: true;
}

export interface PeopleState {
  readonly boxes: readonly PersonBox[];
  readonly typed: string;
  /** What just changed, for a screen reader. */
  readonly said: string;
  /** Something is being done with the boxes: they can't be changed or removed. */
  readonly busy: boolean;
}

/** What is selected in the field, or where the cursor is. */
export interface Selected {
  readonly start: number;
  readonly end: number;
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

const usable = (b: PersonBox): boolean => !b.wrong && !b.held;
/** A box as it is while it is tried again: without the reason of the last time. */
const untried = ({ failed, ...b }: PersonBox): PersonBox => (b.held ? { ...b, failed } : b);

/** What came into the field when text replaced the selected part of before; undefined when it didn't. */
function replaced(before: string, text: string, { start, end }: Selected): string | undefined {
  const upTo = text.length - (before.length - end);
  const fits = end <= before.length && upTo >= start && text.startsWith(before.slice(0, start)) && text.endsWith(before.slice(end));
  return fits ? text.slice(start, upTo) : undefined;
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

  /**
   * The field's text as it is now. Each entry a comma ended becomes a box, and all of a list that arrived at once. A phone
   * says nothing of a paste, so there the last selections, the newest first, tell what it replaced: the newest may be the
   * cursor after the paste already.
   */
  type(text: string, selected: readonly Selected[] = []): void {
    const before = this.state.typed;
    for (const range of selected) {
      const added = replaced(before, text, range);
      if (added === undefined) continue;
      if (added.length > 1 && this.paste(added, range.start, range.end)) return;
      break;
    }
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

  /** Somebody offered was pressed: a box for them, in place of what was typed to find them. */
  choose(name: string): void {
    this.take([name]);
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
    const others = () => this.state.boxes.filter((b) => b !== box);
    if (this.state.typed.trim()) {
      this.set({ boxes: others() });
      this.add();
    }
    // Together: a field with nobody in it, even for a moment, is a new one to whoever listens.
    this.set({ boxes: others(), typed: box.name, said: `Change ${box.name}.` });
  }

  /** The people to do something with: not those that are wrong or held. */
  ready(): PersonBox[] {
    return this.state.boxes.filter(usable);
  }

  /** The names `ready` has once what is typed is boxes too. */
  next(): string[] {
    return this.fill(splitPeople(this.state.typed)).boxes.flatMap((b) => (usable(b) ? b.name : []));
  }

  /**
   * Marks every @name: on another server it can be somebody else, so each is looked at again. typedToo: also one still
   * typed, which becomes a box for it.
   */
  doubtHandles(why: string, typedToo = false): void {
    if (this.state.busy) return;
    const isHandle = (entry: string) => {
      const { name, wrong } = this.read(entry);
      return !wrong && name.startsWith("@");
    };
    if (typedToo && splitPeople(this.state.typed).some(isHandle)) this.add();
    if (!this.state.boxes.some((b) => b.name.startsWith("@"))) return;
    this.set({ boxes: this.state.boxes.map((b) => (b.name.startsWith("@") ? { ...b, wrong: why } : b)), said: why });
  }

  count(): number {
    return this.next().length;
  }

  /** While busy the boxes only change by done and failed. */
  busy(on: boolean): void {
    this.set({ busy: on, ...(on ? { boxes: this.state.boxes.map(untried) } : {}) });
  }

  /** It worked for this person: the box goes. */
  done(id: string): void {
    this.set({ boxes: this.state.boxes.filter((b) => b.id !== id) });
  }

  /** Nothing was tried for this person after all: the box stays as it was. */
  untried(id: string): void {
    const boxes = this.state.boxes.map((b) => (b.id === id ? { id, name: b.name } : b));
    this.set({ boxes, said: "" });
  }

  /** It didn't: the box stays and says why. With fresh the next try is a new one. */
  failed(id: string, why: string, fresh = false): void {
    this.say(id, why, { id: fresh ? newId() : id });
  }

  /** It may have worked for this person: the box stays and says so, and is no longer one to use. */
  hold(id: string, why: string): void {
    this.say(id, why, { held: true });
  }

  private say(id: string, why: string, change: Partial<PersonBox>): void {
    const box = this.state.boxes.find((b) => b.id === id);
    if (!box) return;
    const now = { ...box, ...change, failed: why };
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

/** Somebody in the field as they are shown: "@bao on Mutex" when they are reached through another server, `on`. */
export const nameOn = (name: string, on?: string): string => (on && name.startsWith("@") ? `${name} on ${on}` : name);

/** What the empty field says when people are told about a page. */
export const TELL_PEOPLE = "Tell people: @name or email";

/** What the empty field says; empty is for one that isn't about sending, or for a server from before @names. */
export const peoplePlaceholder = ({ boxes }: PeopleState, empty = "@name or email"): string => (boxes.length ? "Add more" : empty);
