// Lines that another person's took the place of, on the web and the phone. Who saves over a newer version is told while
// the page is open; when it isn't any more, and for whoever wrote the other lines, the note says so when it opens next.
// Nothing is kept for that but the version these words were begun on, which the version itself says. The versions somebody
// was told about are remembered on the device.
import type { PostView, ThreadView } from "@cadenza/app-transport/api";
import { isAnothers, writersOf } from "./authors.ts";
import { latestOf } from "./draftTexts.ts";
import { fileSaid } from "./keptFiles.ts";
import { sameHold, type NoteOwner } from "./memberNote.ts";
import { mergeStrip, replacedStrip, type NoteStrip } from "./noteWords.ts";

/** As much of it as a device keeps for one note: the newest. From then on nothing is told of older ones than these. */
const MOST_TOLD = 50;

/** What to store of it beside the text. */
export interface ToldState {
  /** The versions this device told about. */
  told?: number[];
  /** The newest version when this device first read the note, 0 when it was begun here: what was replaced up to it is not told. */
  since?: number;
  /** The version these words were begun on, when a newer one came in while they were in no version. */
  begunOn?: number;
  /** Lines of both were changed since, and these stayed. */
  clashed?: boolean;
}

/** Where another version met words that are in none yet. */
export interface Begun {
  /** The version they were made from; nothing when all are in one. */
  begunOn?: number;
  /** A version has what went out before them, and they were begun on that. */
  kept: boolean;
}

const words = (post?: PostView) => (post?.summary ?? "").split("\n").filter((line) => line.trim());

/** Whether everything of version a is in b: its lines, its files and its title. only: of what this version has, too. */
function hasAll(b?: PostView, a?: PostView, only?: PostView): boolean {
  const parts = (p?: PostView) => [
    `# ${p?.title}`,
    ...words(p),
    ...(p?.attachments ?? []).flatMap(({ file }) => (file ? fileSaid(file) : [])),
  ];
  const there = new Set(parts(b));
  const asked = only && new Set(parts(only));
  return parts(a).every((part) => there.has(part) || asked?.has(part) === false);
}

const byAgent = (p: PostView) => p.made_by?.kind === "agent" || !!p.author?.agent;

/** Whether whoever reads this wrote it: not an agent of theirs. */
const isMine = (post: PostView, member?: NoteOwner) => !byAgent(post) && (post.author ? !!post.author.you : !member);

/** Whether p is an earlier save of the same words. Of one person's two devices only that person is told. */
const ownEarlier = (p: PostView, by: PostView, member?: NoteOwner) =>
  isMine(by, member)
    ? sameHold(p, by)
    : !byAgent(p) && !byAgent(by) && p.author?.id === by.author?.id && p.author?.handle === by.author?.handle;

/** @internal Exported for its tests. The newest version whose lines were replaced by somebody who began before it, and that `told` doesn't have. */
export function replacedIn(view: ThreadView, told: readonly number[], member?: NoteOwner, since = 0): NoteStrip | undefined {
  const at = new Map(view.posts.map((p) => [p.seq, p]));
  const latest = latestOf(view).version;
  const now = new Set(words(at.get(latest)));
  const who = writersOf(view, member);
  const oldest = told.length < MOST_TOLD ? 0 : Math.min(...told);
  let wroteSince = false;
  for (const by of [...view.posts].sort((a, b) => b.seq - a.seq)) {
    if (by.seq <= since) break;
    const from = by.base_version ?? 0;
    if (from && from < by.seq - 1 && by.made_by?.kind !== "agent") {
      const kept = new Set(words(by));
      const gone = words(at.get(by.seq - 1)).filter((line) => !kept.has(line));
      const added = (seq: number) => {
        const before = new Set(words(at.get(seq - 1)));
        const own = new Set(words(at.get(seq)));
        return gone.filter((line) => own.has(line) && !before.has(line));
      };
      const between = view.posts
        .filter((p) => p.seq > from && p.seq < by.seq)
        .sort((a, b) => +isMine(b, member) - +isMine(a, member) || b.seq - a.seq);
      const lost = between.filter((p) => added(p.seq).length);
      // No line of theirs is missing: one of them took something out, or it is about a file. Else nothing is gone, whatever is said.
      const tookOut = (p: PostView) => !hasAll(p, at.get(p.seq - 1), at.get(from));
      const other = lost.length
        ? lost.filter((p) => added(p.seq).some((line) => !now.has(line)))
        : by.seq === latest && !hasAll(at.get(by.seq - 1), at.get(from))
          ? between.filter(tookOut).slice(0, 1)
          : [];
      for (const p of other) {
        if (ownEarlier(p, by, member)) continue;
        // A strip that named a later version of these spoke of all before it.
        if (p.seq <= oldest || told.includes(p.seq) || (isMine(by, member) && told.some((v) => v > p.seq && v < by.seq))) continue;
        if (isMine(by, member)) return mergeStrip(isMine(p, member) ? undefined : p.made_by, p.seq, who(p));
        // Between two others: who wrote in the note since has seen it.
        if (isMine(p, member) || !wroteSince) return replacedStrip(who(by), p.seq, isMine(p, member) ? undefined : p.made_by, who(p));
      }
    }
    wroteSince ||= isMine(by, member);
  }
  return undefined;
}

/** What one editor knows of it. */
export class NoteTold {
  /** What the note has to say, as of the last time it was read. */
  notice: NoteStrip | undefined;

  constructor(private state: ToldState = {}) {}

  snapshot(): ToldState {
    const { told, since, begunOn, clashed } = this.state;
    return {
      ...(told?.length && { told }),
      ...(since !== undefined && { since }),
      ...(begunOn && { begunOn, ...(clashed && { clashed }) }),
    };
  }

  /** The versions told about, with those this device remembers from before. */
  add(...versions: (number | undefined)[]): number[] {
    const told = [...new Set([...(this.state.told ?? []), ...versions.flatMap((v) => v || [])])].sort((a, b) => a - b).slice(-MOST_TOLD);
    this.state = { ...this.state, told };
    if (this.notice?.version && told.includes(this.notice.version)) this.notice = undefined;
    return told;
  }

  /** What this device remembers of the note from before. */
  know({ told = [], since }: ToldState): void {
    if (since !== undefined) this.state = { ...this.state, since };
    this.add(...told);
  }

  /** The note was read. */
  read<T extends { view: ThreadView }>(now: T, member?: NoteOwner): T {
    const { told = [], since = latestOf(now.view).version } = this.state;
    this.state = { ...this.state, since };
    this.notice = replacedIn(now.view, told, member, since);
    return now;
  }

  /** Another version came in. */
  met({ begunOn, kept }: Begun): void {
    if (!begunOn || kept) this.inVersion();
    if (begunOn) this.state = { ...this.state, begunOn: this.state.begunOn ?? begunOn };
  }

  clash(): void {
    if (this.state.begunOn) this.state = { ...this.state, clashed: true };
  }

  /** What to say when these lines came into the editor: strip, when some met there, else what the note has to say. */
  say(strip?: NoteStrip): NoteStrip | undefined {
    if (strip) this.clash();
    return strip ?? this.notice;
  }

  /** What a version made of these words says. */
  get writtenOn(): { written_on?: number } {
    const { begunOn, clashed } = this.state;
    return clashed ? { written_on: begunOn } : {};
  }

  /** The words are a version. */
  inVersion(): void {
    this.state = { told: this.state.told, since: this.state.since };
  }
}

/** Whether somebody else made this version. */
export const othersWrote = (p: PostView, who: ReturnType<typeof writersOf>): boolean => byAgent(p) || isAnothers(who(p));
