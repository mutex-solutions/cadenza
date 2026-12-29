// Moving a canvas that was never published to another source while it is being written: the text and its files are
// saved there first, and only then is the draft here dropped, so there is never a moment without a copy.
import { fetchFile, uploadFiles, type Client, type UploadItem, PlainError } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { DRAFT_REQUEST_WAIT_MS, DraftHold } from "./drafts.ts";
import type { DraftText } from "./draftTexts.ts";
import { fileFrom } from "../sources/linkPlaces.ts";

interface MoveDraft {
  /** The editor's hold on the draft here. */
  hold: DraftHold;
  /** The text as it is now: asked again after each save, so nothing typed meanwhile is left out. */
  text: () => DraftText;
  /** Waits for the saves on their way here: before the move, and again before the draft here is dropped. */
  settle?: () => Promise<unknown>;
  from: Client;
  to: Client;
  random?: (bytes: number) => Uint8Array;
  fetch?: typeof fetch;
  /** Ends the move when the editor closes; ignored once the text is there. */
  signal?: AbortSignal;
  /** The text is in the other source: the editor must not save it here again. */
  onArrived: () => void;
}

interface Moved {
  /** The draft there; none when nothing was written yet. */
  id?: string;
  /** The draft here could not be dropped, or holds a text from another editor. */
  left: boolean;
}

export async function moveDraft(m: MoveDraft): Promise<Moved> {
  if (m.settle) await answered(m.settle(), m.signal);
  const there = new DraftHold(m.to, undefined, m.random);
  const carried = new Map<string, FileRef>();
  if (!isEmpty(m.text())) await saveThere(m, there, carried);
  m.onArrived();
  return { id: there.id, left: !(await dropped(m)) };
}

const closed = () => new PlainError("The editor was closed.");

function isEmpty(t: DraftText): boolean {
  return !t.title.trim() && !t.body.trim() && t.files.length === 0;
}

async function saveThere(m: MoveDraft, there: DraftHold, carried: Map<string, FileRef>): Promise<void> {
  let sent: DraftText;
  let saving: Promise<void> | undefined;
  try {
    do {
      sent = m.text();
      const files: FileRef[] = [];
      // One at a time: the phone holds each whole file in memory.
      for (const f of sent.files) {
        const ref = carried.get(f.sha256) ?? (await carry(m, f));
        carried.set(f.sha256, ref);
        files.push({ ...ref, name: f.name });
      }
      if (m.signal?.aborted) throw closed();
      saving = there.save({ ...sent, files });
      await answered(saving, m.signal);
    } while (m.text() !== sent);
  } catch (e) {
    // A save may arrive all the same, and the text stays here: take back what got there.
    void saving
      ?.catch(() => undefined)
      .then(() => there.discard(undefined, true))
      .catch(() => undefined);
    throw e;
  }
}

const NO_ANSWER = "The server didn't respond. Your text is still here.";

/** Waits for an answer no longer than the editor waits for Publish (or ms; 0 is no limit), nor after the editor has closed. */
async function answered<T>(work: Promise<T>, signal?: AbortSignal, ms = DRAFT_REQUEST_WAIT_MS, late = NO_ANSWER): Promise<T> {
  let stop = () => {};
  const given = new Promise<never>((_, reject) => {
    const timer = ms ? setTimeout(() => reject(new PlainError(late)), ms) : undefined;
    const abort = () => reject(closed());
    signal?.addEventListener("abort", abort);
    stop = () => {
      clearTimeout(timer);
      signal?.removeEventListener("abort", abort);
    };
  });
  try {
    return await Promise.race([work, given]);
  } finally {
    stop();
  }
}

/** The slowest connection a file is read over, in bytes a millisecond. */
const COPY_SPEED = 50;

/**
 * Copies one attached file. Reading it takes no longer than its size needs: the editor can't be typed in meanwhile.
 * Sending it goes on while bytes move (uploadFiles).
 */
async function carry(m: MoveDraft, f: FileRef): Promise<FileRef> {
  if (m.signal?.aborted) throw closed();
  const ctl = new AbortController();
  const wait = DRAFT_REQUEST_WAIT_MS + f.size / COPY_SPEED;
  try {
    const item = await answered(read(m, f, ctl.signal), m.signal, wait, `Copying ${f.name} took too long. Try again.`);
    return await answered(send(m, f, item, ctl.signal), m.signal, 0);
  } finally {
    ctl.abort();
  }
}

/**
 * Whether a file of the source may be read at link (fileFrom). A source reached over https has its files on https too,
 * unless they are on its own host, as behind a proxy it doesn't know of, or it says that they are there.
 */
async function isFileLink(client: Client, link: string): Promise<boolean> {
  const how = await fileFrom(client, link);
  if (how !== "likely") return !!how;
  const [at, source] = [new URL(link), new URL(client.baseUrl)];
  return at.protocol === "https:" || source.protocol === "http:" || at.hostname === source.hostname;
}

async function read(m: MoveDraft, f: FileRef, signal: AbortSignal): Promise<UploadItem> {
  const doFetch: typeof fetch = (input, init) => (m.fetch ?? globalThis.fetch)(input, { ...init, signal });
  const one = async (sha256: string): Promise<Blob> => {
    const { url } = await m.from.call("file-url", { params: { sha256 }, signal });
    const res = await fetchFile(url, (at) => isFileLink(m.from, at), {}, doFetch).catch((cause: unknown) => {
      throw new PlainError(`Couldn't read ${f.name}. Try again.`, { cause });
    });
    return res.blob();
  };
  const data = await one(f.sha256);
  const preview = f.preview_sha256 ? await one(f.preview_sha256) : undefined;
  return { data, name: f.name, type: f.type, preview, width: f.width, height: f.height };
}

/** The file and its preview go as they are, checked: the text may name them by their hash. */
async function send(m: MoveDraft, f: FileRef, item: UploadItem, signal: AbortSignal): Promise<FileRef> {
  const [ref] = await uploadFiles(m.to, [item], { signal, fetch: m.fetch });
  // Half a file can come with a good answer.
  if (ref?.sha256 !== f.sha256 || (ref.preview_sha256 ?? "") !== (f.preview_sha256 ?? ""))
    throw new PlainError(`${f.name} didn't arrive whole. Try again.`);
  return ref;
}

/** Whether no draft is left here. */
async function dropped(m: MoveDraft): Promise<boolean> {
  const ctl = new AbortController();
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    // The app may have gone to the background during the move and saved here then.
    if (m.settle) await answered(m.settle());
    timer = setTimeout(() => ctl.abort(), DRAFT_REQUEST_WAIT_MS);
    await m.hold.discard(ctl.signal, true);
    return true;
  } catch {
    return false;
  } finally {
    clearTimeout(timer);
  }
}
