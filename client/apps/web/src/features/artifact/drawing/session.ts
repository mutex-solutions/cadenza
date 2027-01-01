// A send owns a snapshot. A later stroke is never marked saved by an earlier answer. A send without an answer goes out
// again as it was, before anything newer: the server then knows it, and it is neither a second drawing nor a conflict.
import { editorId as retry } from "../note/noteStart.ts";
import { saveInline } from "./inline.ts";
import { errorLine, ApiError } from "@cadenza/app-transport";
import { agentLabel, onlyYouAudience, retryDelay, versionOnScreen } from "@cadenza/app-state";
import type { FileRef } from "@cadenza/app-transport/api";
import type { Services } from "../../../app/services.tsx";
import { HOME } from "../../../app/unsentWords.ts";
import { S } from "@cadenza/strings";
import { mayTry } from "@cadenza/app-state/web";
import { keepPage } from "../../../app/staleChunks.ts";
import { device, hold, laterRow, storedAs, underWay, type Draft, type Sent } from "./unsavedDrawings.ts";
import { readScene, sceneFile, storeScene, unsaveable, type Scene, type Resolve } from "./scene.ts";
import { loadDrawing } from "./loadDrawing.ts";
import { mend } from "./shapes.ts";

export interface Start {
  id?: string;
  version?: number;
  title: string;
  file?: FileRef | File;
  initial?: Scene;
  inline?: string;
  /** A drawing being inserted goes to the open note only on Done. */
  insert?: (file: File) => Promise<void>;
  diagram?: { source: string; post: string };
  /** What the server has now, which editing begins from: the page may still show this browser's copy. */
  fresh?: () => Promise<{ version: number; file: FileRef } | undefined>;
  /** A new drawing that waits on this device, by the name it is kept under. */
  kept?: string;
  resolve: Resolve;
}

/** The board changes its shapes in place. */
const snapshot = ({ id, title, version, retry, scene, from }: Draft): Sent => ({
  id,
  from,
  title,
  version,
  retry,
  scene: { elements: structuredClone(scene.elements), files: { ...scene.files } },
});

/** The server's own no: nothing was stored. After any other error it may have been. */
const refused = (e: unknown): boolean => e instanceof ApiError && e.status >= 400 && e.status < 500 && ![401, 408, 429].includes(e.status);

/** After this long a person is told that a save takes its time, and may go. */
const SLOW_MS = 5_000;

export class Session {
  draft: Draft;
  dirty = false;
  resume = false;
  lost = false;
  offline = false;
  /** The last save got no answer. It goes out again by itself. */
  again = false;
  /** Why the last save has to go out again. */
  failed?: ApiError;
  error = "";
  busy = false;
  /** The save has no answer for some seconds, and this device has the drawing. */
  slow = false;
  /** The editor was closed. A save may still be answered. */
  left = false;
  /** What this one has was kept in its place at some time. */
  private wasKept = false;
  blocked = false;
  /** The shape to delete before this can be saved: selected on the board each time it is refused. */
  refused?: { id: string };
  /** The newest version when one was saved meanwhile; post: what its address names it by. */
  conflict?: { version: number; post?: string; name?: string };
  store: ReturnType<typeof device>;
  private timer?: ReturnType<typeof setTimeout>;
  private idle?: ReturnType<typeof setTimeout>;
  /** Apart from idle, which each stroke starts anew. */
  private resend?: ReturnType<typeof setTimeout>;
  /** The saves without an answer since one was stored. */
  private tries = 0;
  private sending?: Promise<boolean>;
  constructor(
    readonly app: Services,
    readonly start: Start,
    readonly notify: () => void,
  ) {
    this.store = device(
      app.source?.id ?? HOME,
      start.inline
        ? start.id
          ? `${start.id}/${start.inline}`
          : start.inline
        : (start.kept ??
            start.id ??
            (start.diagram ? `copy/${start.diagram.post}` : start.file && "sha256" in start.file ? `copy/${start.file.sha256}` : "new")),
    );
    this.draft = {
      scene: start.initial ?? { elements: [], files: {} },
      title: start.title,
      id: start.id,
      version: start.version ?? 0,
      retry: retry(),
    };
  }
  async open(left?: AbortSignal) {
    const { id, inline } = this.start;
    const own = this.store.read();
    this.wasKept = !!own;
    const kept = own ?? (id && !inline ? laterRow(this.app.source?.id ?? HOME, id) : undefined);
    if (kept) {
      const mended = (scene: Scene): Scene => ({ ...scene, elements: mend(scene.elements) });
      const { sent } = kept;
      this.draft = { ...kept, scene: mended(kept.scene), sent: sent && { ...sent, scene: sent.scene && mended(sent.scene) } };
      this.resume = this.dirty = true;
      return;
    }
    if (this.start.diagram) this.draft.scene = await (await loadDrawing(left)).convert(this.start.diagram.source);
    // Out of reach: the remembered version is all there is, and Save asks if there is a newer one.
    const fresh = await this.start.fresh?.().catch(() => undefined);
    if (fresh) this.draft.version = fresh.version;
    const file = fresh?.file ?? this.start.file;
    if (file) this.draft.scene = await readScene(file, this.start.resolve);
    if (this.start.inline && file && "sha256" in file) this.draft.from = file.sha256;
    if (!this.start.id && (this.start.file || this.start.initial || this.start.diagram)) this.change(this.draft.scene);
  }
  /** The drawing this one became, when its save was answered between the press on its row and this editor's opening. */
  get became(): string | undefined {
    return this.start.kept && !this.draft.id && !this.store.read() ? storedAs.get(this.store.name) : undefined;
  }
  change(scene: Scene, title = this.draft.title) {
    if (this.blocked || this.lost || this.resume) return;
    this.draft = { ...this.draft, scene, title, changed: Date.now(), retry: retry(), waits: undefined };
    this.dirty = true;
    this.error = "";
    this.refused = undefined;
    // Strokes are no typing, but a reload must wait for the person just the same.
    keepPage();
    clearTimeout(this.idle);
    this.timer ??= setTimeout(() => this.keep(), 1000);
    if (!this.start.insert) this.idle = setTimeout(() => void this.save(), 300000);
    this.notify();
  }
  keep() {
    clearTimeout(this.timer);
    this.timer = undefined;
    // What a row offers stays there until the person chooses.
    if (this.resume && this.row?.read()?.retry === this.draft.retry && !this.store.read()) return;
    if (!this.dirty || this.blocked || this.takenOver) return;
    if (this.store.keep(this.draft)) this.wasKept = true;
    else if (!this.safe) {
      this.error = S.drawing.full;
      this.notify();
    }
  }
  /** Whether this device has the drawing as it is now. */
  get safe(): boolean {
    return [this.store, this.row].some((place) => place?.read()?.retry === this.draft.retry);
  }
  /** The row the strokes were offered from. */
  private get row() {
    return this.draft.row && device(this.app.source?.id ?? HOME, this.draft.row.name);
  }
  /** Nothing waits here any more, nor in the row it was offered from, unless more was drawn there since. */
  private forget() {
    this.store.clear();
    if (this.row?.read()?.retry === this.draft.row?.retry) this.row?.clear();
    this.draft = { ...this.draft, row: undefined };
  }
  discard() {
    this.dirty = false;
    this.forget();
  }
  private async newest(id: string): Promise<NonNullable<Session["conflict"]>> {
    const { posts } = await this.app.client.call("thread-view", { params: { id } });
    const post = posts.at(-1);
    return {
      version: versionOnScreen(posts),
      post: post?.id,
      name: post?.author?.name || (post?.made_by?.agent ? agentLabel(post.made_by.agent) : undefined),
    };
  }
  /** Whether the version the person chose over this drawing is still the newest. Else they are asked about the newer one. */
  async mayUse(): Promise<boolean> {
    const { conflict, draft } = this;
    const now = conflict && draft.id ? await this.newest(draft.id).catch(() => undefined) : undefined;
    // Chosen otherwise, or lost, while this was asked.
    if (this.conflict !== conflict || this.lost) return false;
    if (!now || now.version === conflict?.version) return true;
    this.conflict = now;
    this.notify();
    return false;
  }
  /** Whether closing the editor now would lose strokes: not saved, and this device can't keep them. Tries to first. */
  loses(): boolean {
    if (!this.dirty || this.blocked || !this.store.current() || this.takenOver) return false;
    this.keep();
    return !this.safe;
  }
  /** Somebody went on from the kept drawing after this editor closed: what is kept is theirs. Without tab locks also what they ended. */
  private get takenOver(): boolean {
    if (!this.left) return false;
    const kept = this.store.read();
    return kept ? kept.retry !== this.draft.retry : this.wasKept && !navigator.locks;
  }
  stop() {
    clearTimeout(this.idle);
    clearTimeout(this.resend);
    this.keep();
  }
  private mayTry(explicit = false): boolean {
    return mayTry(navigator.onLine, explicit, this.app.client.baseUrl, typeof location === "undefined" ? "" : location.href);
  }
  /** Sends the save again after a pause that grows, unless the editor is closed or the person has to choose first. */
  private later(e: ApiError) {
    this.failed = e;
    clearTimeout(this.resend);
    if (this.left) return;
    this.resend = setTimeout(() => void (this.resume || this.save()), retryDelay(this.tries++, e));
  }
  /** Nobody knows whether the save arrived. One for a note goes in on Done, and not by itself. */
  private unanswered(e: ApiError) {
    const { insert } = this.start;
    this.offline = !!insert || !navigator.onLine;
    this.again = !this.offline;
    if (!insert && this.mayTry()) this.later(e);
  }
  save(explicit = false): Promise<boolean> {
    if (!this.dirty) return Promise.resolve(true);
    if (this.sending) return this.sending.then((ok) => ok && this.save(explicit));
    if (!this.store.current() || this.lost || this.blocked || this.conflict) return Promise.resolve(false);
    this.resume = false;
    this.draft = { ...this.draft, waits: undefined };
    this.keep();
    this.refused = undefined;
    const bad = unsaveable(this.draft.scene);
    if (bad) {
      this.refused = { id: bad.id };
      this.error = bad.words;
      this.notify();
      return Promise.resolve(false);
    }
    if (!this.mayTry(explicit)) {
      this.offline = true;
      this.again = false;
      this.notify();
      return Promise.resolve(false);
    }
    clearTimeout(this.resend);
    this.busy = true;
    if (explicit) this.again = false;
    this.error = "";
    this.notify();
    const wait = setTimeout(() => {
      this.keep();
      this.slow = this.safe;
      this.notify();
    }, SLOW_MS);
    this.sending = this.sendAll().finally(() => {
      clearTimeout(wait);
      this.slow = false;
      this.sending = undefined;
      this.busy = false;
      this.notify();
    });
    return this.sending;
  }
  /** Sends a save without an answer as it was. It may have arrived and been undone since: over a newer version it asks. */
  async settle(): Promise<boolean> {
    const { sent, scene } = this.draft;
    return !sent || this.send({ ...sent, from: undefined, scene: sent.scene ?? scene });
  }
  private async sendAll() {
    // What goes into an open note is only here yet: the newest is all of it.
    if (!this.draft.sent || this.start.insert) return this.send(snapshot(this.draft));
    if (!(await this.settle())) return false;
    return !this.dirty || this.send(snapshot(this.draft));
  }
  private async saveDrawing(d: Sent, sending: () => void) {
    const { client, upload } = this.app;
    // The scene first: over a limit, nothing is drawn or sent for nothing.
    const scene = await storeScene(d.scene, upload);
    const image = await (await loadDrawing()).pictures(d.scene);
    const data = { ...scene, ...(await image.upload(upload)) };
    if (!this.store.current() || this.lost || this.blocked) throw Error(S.drawing.lost);
    sending();
    const out = d.id
      ? await client.call("drawing-save", { params: { id: d.id }, body: { ...data, base_version: d.version, save_id: d.retry } })
      : await client.call("drawing-new", {
          body: {
            ...data,
            title: d.title.trim() || S.drawing.untitled,
            retry_id: d.retry,
            ...onlyYouAudience,
          },
        });
    return out;
  }
  /** The title of a new drawing goes with its first save. One changed since then goes by itself. */
  private async rename(id: string, sent: string) {
    const title = this.draft.title.trim();
    if (!title || title === sent.trim()) return;
    try {
      await this.app.client.call("artifact-rename", { params: { id }, body: { title } });
    } catch (e) {
      this.draft = { ...this.draft, title: sent };
      this.app.toaster.show(errorLine(e, S.drawing.lost));
    }
  }
  /** After a save was stored: what is kept goes, or stays for the strokes since, those of a new drawing in the stored one's place. */
  private async settlePlace(place: string, id: string, isNew: boolean) {
    // Without tab locks nobody can tell whether the stored drawing is open elsewhere: its place is left alone. An open
    // editor goes on in a row of its own then, as the next new drawing is kept where this one was.
    const to = navigator.locks ? id : this.left ? undefined : `copy/${id}`;
    const own = isNew && to ? device(this.app.source?.id ?? HOME, to) : undefined;
    const free = own && (await hold(own.name));
    try {
      if (!this.blocked && !this.takenOver && this.store.current()) {
        // The person may have gone on from the stored drawing meanwhile. Its place is theirs then, and this one stays apart.
        if (own && free && !own.read()) {
          this.store.clear();
          this.store = own;
        }
        if (this.dirty) this.keep();
        else this.forget();
        storedAs.set(place, id);
      }
    } finally {
      free?.();
    }
  }
  private async send(d: Sent): Promise<boolean> {
    const { client, library } = this.app;
    const place = this.store.name;
    underWay.add(place);
    let asked = false;
    const sending = () => {
      asked = true;
      this.draft = { ...this.draft, sent: d };
      // Before the request: this page may be gone when the answer comes.
      this.keep();
    };
    try {
      if (this.start.insert) {
        const source = sceneFile({ ...d.scene, files: {} });
        await this.start.insert(source);
        this.dirty = false;
        this.store.clear();
        return true;
      }
      const out: { artifact_id: string; version: number; from?: string } =
        this.start.inline && d.id ? await saveInline(this.app, d, this.start.inline, sending) : await this.saveDrawing(d, sending);
      this.dirty = this.draft.retry !== d.retry;
      this.draft = { ...this.draft, id: out.artifact_id, version: out.version, from: out.from, sent: undefined };
      this.offline = this.again = false;
      this.tries = 0;
      await this.settlePlace(place, out.artifact_id, !d.id);
      if (!d.id) await this.rename(out.artifact_id, d.title);
      library.changed(out.artifact_id);
      // A copy of a post's diagram is kept under the post's id, one of a file under its hash.
      const from = this.start.diagram?.post ?? /^copy\/(?!.{64}$)(.+)$/.exec(this.start.kept ?? "")?.[1];
      if (!d.id && from)
        await client
          .call("add-reply", {
            body: { kind: "note", post_id: from, text: S.drawing.comment, artifacts: [out.artifact_id] },
          })
          .catch(() => this.app.toaster.show(S.drawing.commentFailed));
      return true;
    } catch (e) {
      if (asked && refused(e)) {
        this.draft = { ...this.draft, sent: undefined };
        this.keep();
      }
      this.offline = this.again = false;
      this.failed = undefined;
      if (e instanceof ApiError && (e.status === 403 || e.status === 404)) this.lost = true;
      else if (e instanceof ApiError && e.reason === "stale" && d.id) {
        try {
          this.conflict = await this.newest(d.id);
        } catch {
          this.error = S.drawing.lost;
        }
      } else if (e instanceof ApiError && e.reason === "writing") {
        this.draft = { ...this.draft, waits: true };
        this.keep();
      } else if (e instanceof ApiError && e.offline) this.unanswered(e);
      else {
        this.error = errorLine(e, S.drawing.lost);
        if (e instanceof ApiError && e.rateLimited) this.later(e);
      }
      return false;
    } finally {
      underWay.delete(place);
    }
  }
}
