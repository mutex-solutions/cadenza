// Tells the server that words written on an artifact here wait to be sent, never the words: no agent archives it
// meanwhile. An older server doesn't know the call, and nothing changes for the person.
import type { Client } from "@cadenza/app-transport";
import type { ThreadView } from "@cadenza/app-transport/api";
import { holdsWords, wordsKey, type Words } from "./unsent.ts";

interface Mark {
  keys: string[];
  /** What the server knows; "?" makes it hear again. */
  told: boolean | "?";
  busy: boolean;
}

/** The marks of one server's artifacts. They follow the words also after the artifact's page is closed. */
export class UnsentMarks {
  private readonly marks = new Map<string, Mark>();
  private readonly client: Pick<Client, "call">;
  private readonly read: (key: string) => Words;
  private readonly unsubscribe: () => void;
  private readonly gone: (id: string) => void;

  /** gone hears of an artifact whose words here went, for the other tabs: the server knows the browser, not its tabs. */
  constructor(
    client: Pick<Client, "call">,
    read: (key: string) => Words,
    subscribe: (f: () => void) => () => void,
    gone: (id: string) => void = () => undefined,
  ) {
    this.client = client;
    this.read = read;
    this.gone = gone;
    this.unsubscribe = subscribe(() => {
      for (const id of this.marks.keys()) void this.tell(id);
    });
  }

  /** This source's session ended, including any call that may still answer. */
  stop(): void {
    this.unsubscribe();
    this.marks.clear();
  }

  /** The artifact is on screen: again is true when it was just opened, which renews the mark. */
  shown(view: ThreadView, again: boolean): void {
    const id = view.thread.id;
    const mark = this.marks.get(id) ?? { keys: [], told: false, busy: false };
    this.marks.set(id, mark);
    mark.keys = [
      ...view.posts.flatMap((p) => [wordsKey.comment(p.id), wordsKey.comments(p.id), wordsKey.spots(p.id)]),
      ...view.questions.flatMap((q) => [wordsKey.answer(q.id), wordsKey.changes(q.id), wordsKey.again(q.id)]),
    ];
    if (again && mark.told) mark.told = "?";
    void this.tell(id);
  }

  /** Another tab of this browser said that no words wait for the artifact; if some do here, the server hears it again. */
  goneElsewhere(id: string): void {
    const mark = this.marks.get(id);
    if (!mark || !this.unsent(mark)) return;
    mark.told = "?";
    void this.tell(id);
  }

  private unsent(mark: Mark): boolean {
    return mark.keys.some((key) => holdsWords(this.read(key)));
  }

  private async tell(id: string): Promise<void> {
    const mark = this.marks.get(id);
    if (!mark || mark.busy) return;
    mark.busy = true;
    // One call at a time: the last one the server gets is what is true now.
    for (;;) {
      const unsent = this.unsent(mark);
      const before = mark.told;
      if (unsent === before) break;
      // Set first, so that a "?" from meanwhile stays and the server hears it once more.
      mark.told = unsent;
      try {
        await this.client.call("artifact-unsent", { params: { id }, body: { unsent } });
      } catch {
        mark.told = before;
        break; // the next change, or opening it again, tries again
      }
      if (this.marks.get(id) !== mark) return;
      if (!unsent) this.gone(id);
    }
    mark.busy = false;
  }
}
