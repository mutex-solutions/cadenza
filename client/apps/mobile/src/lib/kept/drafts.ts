// The drafts of new canvases as the source last listed them, so the library shows their rows at once, also when the
// source can't be reached. Only names and times: the text stays on the source.
import type { Client } from "@cadenza/app-transport";
import type { DraftSummary } from "@cadenza/app-transport/api";
import type { Disk } from "./disk";

/** One row. */
export type KeptDraft = Pick<DraftSummary, "id" | "title" | "first_line" | "updated_at">;

const FILE = "drafts.json";

const isDraft = (d: Partial<KeptDraft> | null): d is KeptDraft =>
  typeof d?.id === "string" && typeof d.title === "string" && typeof d.updated_at === "number";

export class KeptDrafts {
  /** Published, discarded or moved here: an answer on its way may still name it. */
  private readonly left = new Set<string>();
  private asked = 0;
  /** The question the list below answers: an older one's answer that comes after it says less. */
  private answered = 0;
  private list: KeptDraft[] = [];
  /** One write at a time, so the newest list is the one that stays. */
  private writing: Promise<void> = Promise.resolve();

  constructor(private readonly o: { client: Client; disk: Disk }) {}

  /** Those kept on the phone; none when nothing can be read. */
  async kept(): Promise<KeptDraft[]> {
    try {
      const saved = JSON.parse((await this.o.disk.read(FILE)) ?? "[]") as unknown;
      return Array.isArray(saved) ? this.still(saved.filter(isDraft)) : [];
    } catch {
      return [];
    }
  }

  /** Asks the source and keeps what it says; a draft of a published canvas opens from the canvas. */
  async load(): Promise<KeptDraft[]> {
    const turn = ++this.asked;
    const { drafts } = await this.o.client.call("drafts");
    if (turn > this.answered) {
      this.answered = turn;
      this.list = drafts
        .filter((d) => !d.artifact_id)
        .map(({ id, title, first_line, updated_at }) => ({
          id,
          title,
          ...(first_line && { first_line }),
          updated_at,
        }));
      const { list } = this;
      await this.write(async () => list);
    }
    return this.still(this.list);
  }

  /** The draft is no draft any more. */
  async gone(id: string): Promise<void> {
    this.left.add(id);
    await this.write(() => this.kept());
  }

  private still(list: KeptDraft[]): KeptDraft[] {
    return list.filter((d) => !this.left.has(d.id));
  }

  /** A phone that can't write shows them after the source answered. */
  private write(list: () => Promise<KeptDraft[]>): Promise<void> {
    this.writing = this.writing.then(async () => this.o.disk.write(FILE, JSON.stringify(this.still(await list())))).catch(() => undefined);
    return this.writing;
  }
}
