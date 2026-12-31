// The files attached to words that were not sent yet, as they are kept with those words: each with the reference the
// server knows it by once it is up. attaching.ts brings them up.
import type { FileRef, ReplyView } from "@cadenza/app-transport/api";

/** As many files as one answer, comment, note or canvas can have (the server's limit). */
export const MAX_FILES = 20;

export interface KeptFile {
  /** Made on the device: two files can have one name. */
  id: string;
  name: string;
  size: number;
  type: string;
  /** Set once the server has it. */
  ref?: FileRef;
  /** When it went up. None for a file something on the server uses already. */
  at?: number;
}

/** A file of a comment that waits: what the comment says, and what the device needs to bring it up once more. */
export type QueuedFile = FileRef & { kept?: Omit<KeptFile, "ref"> };

/** The server lets go of a file a day after it went up, unless something was sent with it. The hour is for a slow send. */
const UP_FOR_MS = 23 * 60 * 60 * 1000;

/** Whether the server has a file, and still has it when it is sent now. */
export const isUp = ({ ref, at }: KeptFile): boolean => !!ref && (at === undefined || Date.now() - at < UP_FOR_MS);

/** waits: there was no connection. gone: its bytes are not here any more, it has to be picked again. */
export type FileState = "up" | "ready" | "waits" | "failed" | "gone";

export interface AttachedFile extends KeptFile {
  state: FileState;
  /** How much of it is up, from 0 to 1. */
  part: number;
  /** Why it failed, or waits. */
  why?: string;
  /** The server doesn't take it: trying again can't help. */
  refused?: boolean;
}

interface WithFiles {
  readonly files?: string | null;
}

function isFile(v: unknown): v is KeptFile {
  const f = v as Partial<KeptFile> | null;
  return (
    typeof f?.id === "string" &&
    typeof f.name === "string" &&
    typeof f.size === "number" &&
    typeof f.type === "string" &&
    (f.ref === undefined || typeof f.ref?.sha256 === "string")
  );
}

/** Reads the files kept with some words; none when there are none. */
export function keptFiles(text: string | null | undefined): KeptFile[] {
  try {
    const list: unknown = JSON.parse(text || "[]");
    return Array.isArray(list) ? list.filter(isFile) : [];
  } catch {
    return [];
  }
}

/** The files as they are kept; without any, nothing is. */
export function filesText(files: readonly KeptFile[]): string | undefined {
  return files.length ? JSON.stringify(files) : undefined;
}

/** What is sent for the files kept with some words: the ones the server has. */
export function refsOf(words: WithFiles): FileRef[] {
  return keptFiles(words.files).flatMap((f) => (f.ref ? [f.ref] : []));
}

/** The same for a comment that is to wait. */
export function queuedOf(words: WithFiles): QueuedFile[] {
  return keptFiles(words.files).flatMap(({ ref, ...kept }) => (ref ? [{ ...ref, kept }] : []));
}

/** What is sent for a file that waited. */
export function sentRef({ kept: _, ...ref }: QueuedFile): FileRef {
  return ref;
}

/** Files the server has, to keep with words again. */
export function keptOf(files: readonly QueuedFile[] | undefined): string | undefined {
  return filesText(
    (files ?? []).map((f, i) => {
      const ref = sentRef(f);
      return { ...(f.kept ?? { id: `${i}-${ref.sha256}`, name: ref.name, size: ref.size, type: ref.type }), ref };
    }),
  );
}

/** Which files some words have, however far they are up. */
export function fileIds(words: WithFiles): string {
  return keptFiles(words.files)
    .map((f) => f.id)
    .join();
}

/** What makes a sent file the one it is: its bytes and its name. */
export const fileSaid = (f: Pick<FileRef, "sha256" | "name">): string => `${f.sha256} ${f.name}`;

/** Whether a reply has the files of these words. Words without any say nothing about it: older apps didn't keep them. */
export function hasFilesOf(words: WithFiles, reply: Pick<ReplyView, "files">): boolean {
  const files = keptFiles(words.files);
  if (!files.length) return true;
  const refs = refsOf(words);
  // One that never came up was never sent.
  if (refs.length < files.length) return false;
  const said = (of: readonly FileRef[]) => JSON.stringify(of.map(fileSaid).sort());
  return said(refs) === said(reply.files ?? []);
}

/** Whether a file is a video, also one the server doesn't play. */
export function isVideoFile({ name, type }: Pick<KeptFile, "name" | "type">): boolean {
  return type.startsWith("video/") || /\.(mp4|mov|webm|m4v)$/i.test(name);
}

/** "1 file", "3 files". */
export function countFiles(n: number): string {
  return `${n} ${n === 1 ? "file" : "files"}`;
}
