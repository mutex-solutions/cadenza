// The texts a canvas editor chooses between: what a draft and a version hold, when two are the same, what a refusal
// means, and what the person is told.
import { PlainError, type ApiError } from "@cadenza/app-transport";
import type { FileRef, ThreadView } from "@cadenza/app-transport/api";
import { agentOn, type AgentRef } from "./editing.ts";
import { readersLine } from "./wording.ts";

/** What a draft holds. */
export interface DraftText {
  title: string;
  body: string;
  files: FileRef[];
}

/** What an editor knew of its draft, as plain data: kept with text that could not be saved, for when the app starts again. */
export interface HoldState {
  id?: string;
  newId: string;
  artifactId?: string;
  moved?: boolean;
  chosen?: boolean;
  unsure?: boolean;
  base?: number;
  openedTitle?: string;
  canvasTitle?: string;
  revision?: number;
  old?: boolean;
  seen?: DraftText;
  unanswered?: DraftText[];
}

/** A draft as the server has it now. */
export interface SavedDraft {
  id: string;
  /** Missing from a server before 0.3.2, which can't tell two editors apart. */
  revision?: number;
  /** The published version its text was made from, when that is known. */
  base?: number;
  text: DraftText;
}

/** A version published since the one the text was made from. */
export interface NewerVersion {
  version: number;
  by?: AgentRef & { kind: string };
  text: DraftText;
  /** The draft doesn't say which version it was made from, so this may not be newer. */
  maybe?: boolean;
}

/** The three ways out when another text is there: another editor's draft, or a newer version. */
export type DraftChoice = "both" | "mine" | "theirs";

/** The words both apps show then. */
export const draftConflictWords = {
  what: "This draft was also changed in another tab or on another device. Your text here is not saved.",
  both: "Keep both",
  mine: "Use this text",
  theirs: "Use the other text",
  kept: "Your text is a new draft. The other one is unchanged.",
} as const;

export function added({ by, version, maybe }: NewerVersion): string {
  if (maybe) return `This draft may be from before version ${version}.`;
  if (by?.kind === "agent") return `${by.agent ? agentOn(by) : "An agent"} added version ${version}.`;
  return by ? `You published version ${version} somewhere else.` : `Version ${version} was published somewhere else.`;
}

/** Another text is there, and nothing was written over it: the person chooses. The message says which text. */
export class DraftConflict extends PlainError {
  constructor(what: string = draftConflictWords.what) {
    super(what);
    this.name = "DraftConflict";
  }
}

/**
 * The draft was gone, or its canvas too, so the text was saved as a new draft. Nothing was published: the person hears
 * what publishing does now and who can read it, and presses Publish again. The editor calls told once this is on the screen.
 */
export class DraftMoved extends PlainError {
  constructor(canvas: string | undefined, readers: number | undefined) {
    const now = canvas
      ? "Your text is saved as a new draft of this note. Check the latest version, then press Publish again to add yours."
      : "Your text is saved as a new note, not published yet. Press Publish again to publish it.";
    const who = readers === undefined ? "" : ` ${readersLine(readers)}`;
    super(`What you were editing was published, discarded or deleted somewhere else. ${now}${who}`);
    this.name = "DraftMoved";
  }
}

export function hasKind(e: unknown, kind: string): boolean {
  return e instanceof Error && (e as Partial<ApiError>).kind === kind;
}

/** Whether a call failed because what it names no longer exists. */
export function isGone(e: unknown): boolean {
  return hasKind(e, "not_found");
}

/** Whether a publish was refused because the canvas has a newer version: only that refusal names the canvas. */
export function isBehind(e: unknown): boolean {
  return hasKind(e, "conflict") && !!(e as Partial<ApiError>).artifactId;
}

/** Whether a failed save may have arrived all the same: no answer, half of one, or one from something in between. */
export function mayHaveArrived(e: unknown): boolean {
  const { status = 0 } = e as Partial<ApiError>;
  return status < 400 || status >= 500;
}

/** A draft id as the server makes them. */
export function madeUpId(random: (bytes: number) => Uint8Array): string {
  return `d_${Array.from(random(26), (b) => "abcdefghijklmnopqrstuvwxyz234567"[b % 32]).join("")}`;
}

export function sameBodyAndFiles(a: DraftText, b: DraftText): boolean {
  const files = (d: DraftText) => d.files.map((f) => `${f.sha256} ${f.name}`).join("\n");
  return a.body === b.body && files(a) === files(b);
}

export function sameText(a: DraftText, b: DraftText): boolean {
  return a.title.normalize() === b.title.normalize() && sameBodyAndFiles(a, b);
}

/** @internal Exported for its tests. Only the remote title may differ from a text this editor knows. */
export function canTakeTitle(seen: DraftText, remote: DraftText, sent: string, live: string): boolean {
  return sent.normalize() === seen.title.normalize() && live.normalize() === seen.title.normalize() && sameBodyAndFiles(seen, remote);
}

export function latestOf(v: ThreadView): NewerVersion {
  const latest: (ThreadView["posts"][number] & { made_by?: NewerVersion["by"] }) | undefined = [...v.posts].sort(
    (a, b) => b.seq - a.seq,
  )[0];
  const files = (latest?.attachments ?? []).flatMap((a) => (a.file ? [a.file] : []));
  return { version: latest?.seq ?? 0, by: latest?.made_by, text: { title: v.thread.title, body: latest?.summary ?? "", files } };
}
