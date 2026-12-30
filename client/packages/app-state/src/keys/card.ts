/**
 * One request for a key on a screen, for both apps: from the moment it is opened until nothing about it changes any
 * more. What was typed stands in one place of this card, never in the view, whose earlier states a screen may hold; and
 * every way out empties it. When in doubt there is no field, and nothing is sent.
 */
import { ApiError, type Client } from "@cadenza/app-transport";
import type { KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { keyCalls, keyServer, type KeyCall } from "./calls.ts";
import { fieldNote, isReady, oneLine, type FieldNote } from "./fields.ts";
import { knowRow, type KnownRow } from "./known.ts";
import { isPasskey } from "./plan.ts";
import { nowSeconds, type Duration, type KeyParts, type SignedRequest } from "./parts.ts";

/** The phone itself. The web has none. */
export interface CardPhone {
  /** Asks the person to unlock the phone. "unavailable": this app can't ask, and the field opens without it. */
  unlock(reason: string): Promise<"unlocked" | "cancelled" | "unavailable">;
  /** Keeps the screen out of screenshots until what it gives back is called. Undefined: this app can't. */
  hideScreen(): Promise<(() => void) | undefined>;
}

/**
 * loading: not read yet. gone: it isn't there. open: the only step with fields. locked, unlocking: only on a phone that
 * asks. unsure: an answer left this device, and nobody said yet whether it arrived. closed: no fields, whatever the row
 * says: a receipt, a request that can't be checked, or one whose time is over.
 */
type CardStep = "loading" | "gone" | "locked" | "unlocking" | "open" | "sending" | "unsure" | "closed";

/**
 * Why the fields are empty again. left: the person left the page for too long. notArrived, notSealed: nothing was given.
 * notSaid: that they signed in themselves didn't arrive.
 */
export type CardNote = "left" | "notArrived" | "notSealed" | "notSaid" | "changed";

export interface CardView {
  step: CardStep;
  known?: KnownRow;
  /** When this was read, in seconds. */
  now: number;
  /** One for each field of the request, in its order. */
  filled: readonly boolean[];
  /** How often all of them were emptied, also when nothing stood in them any more. */
  emptied: number;
  notes: readonly (FieldNote | undefined)[];
  /** Every field has something that can be given; for a passkey there is none. */
  ready: boolean;
  pick: Duration;
  note?: CardNote;
  /** A call that isn't about the fields is on its way: Refuse or Stop. */
  busy: boolean;
  error?: unknown;
}

export const firstCardView: CardView = { step: "loading", now: 0, filled: [], emptied: 0, notes: [], ready: false, pick: 0, busy: false };

const CHOICES: readonly Duration[] = [0, 900, 3600, 86400];
/** The times a person may choose from; one that was asked for once has no choice. */
export const choicesFor = (request: SignedRequest): readonly Duration[] =>
  request.duration ? CHOICES.filter((duration) => duration <= request.duration) : [];

const READ_AGAIN_MS = 5_000;
/** While its computer fetches or uses it, what is on the screen changes every moment. */
const READ_SOON_MS = 2_000;
/** How long what was typed stays while the person looks for the rest elsewhere, as in their password manager. */
const KEEP_MS = 60_000;

/** Whether a call that failed may have reached the server all the same. */
const mayHaveArrived = (e: unknown) => !(e instanceof ApiError && (e.neverSent || (e.status >= 400 && e.status < 500)));
const isGone = (e: unknown) => e instanceof ApiError && e.status === 404;
const isSignedOut = (e: unknown) => e instanceof ApiError && e.status === 401;

const lost = ({ request }: KnownRow): CardNote => (request && isPasskey(request) ? "notSaid" : "notArrived");

interface CardOptions {
  client: Pick<Client, "call" | "baseUrl">;
  id: string;
  tools: KeyParts;
  phone?: CardPhone;
  /** What the phone says when it asks for its unlock. */
  reason?: string;
  tell: (view: CardView) => void;
}

/** Made for one request, closed for good with close(). */
export class RequestCard {
  private view = firstCardView;
  private readonly call: KeyCall;
  private typed: string[] = [];
  private account?: string;
  private closed = false;
  private away = false;
  /** When the person left, in milliseconds, for as long as what was typed is kept. */
  private left?: number;
  private keeps?: ReturnType<typeof setTimeout>;
  private unlocked = false;
  /** This phone asked for its unlock and got it, so it asks again after the app was left. */
  private asks = false;
  private uncover?: () => void;
  /** Each action takes a turn. What an earlier one still waits for changes nothing any more. */
  private turn = 0;
  private again?: ReturnType<typeof setTimeout>;
  private ends?: ReturnType<typeof setTimeout>;

  constructor(private readonly o: CardOptions) {
    this.call = keyCalls(o.client);
  }

  /** Reads the request and shows it. Also Try again after something went wrong. */
  async open(): Promise<void> {
    if (!this.closed) await this.look();
  }

  /** What stands in a field now, for a phone's fields, which are drawn from it. */
  text(index: number): string {
    return this.typed[index] ?? "";
  }

  type(index: number, text: string): void {
    const { step, known } = this.view;
    const field = known?.request?.fields[index];
    if (step !== "open" || !field) return;
    const line = oneLine(text);
    this.typed[index] = line ?? "";
    const notes = this.view.notes.map((old, i) => (i === index ? (line === undefined ? "lines" : fieldNote(field, line)) : old));
    this.set({ filled: this.typed.map(Boolean), notes, note: undefined, error: undefined });
    if (this.away && this.left === undefined) this.keep();
  }

  pick(duration: Duration): void {
    const request = this.view.known?.request;
    if (this.view.step === "open" && request && choicesFor(request).includes(duration)) this.set({ pick: duration });
  }

  /** Give, or for a passkey "I signed in": everything is checked once more, against the server's row and this device's pin as they are now. */
  async send(): Promise<void> {
    const { step, known, ready, pick } = this.view;
    if (step !== "open" || !ready || !known?.request) return;
    const values = this.typed;
    const live = this.next({ step: "sending", ...this.empty(known.request), note: undefined, error: undefined });
    let leaves = false;
    try {
      const now = await this.read();
      if (!live()) return;
      const same = now.row.request === known.row.request && now.row.sig === known.row.sig && now.computer === known.computer;
      if (!this.mayAnswer(now) || !same) return this.show(now, same ? undefined : "changed");
      const passkey = isPasskey(known.request);
      const sealed = passkey ? "" : await this.o.tools.crypto.sealAnswer(now.row.request, values, pick).catch(() => undefined);
      values.fill("");
      if (!live()) return;
      // Without the library's error: nobody has to wonder what it holds.
      if (sealed === undefined) return this.show(now, "notSealed");
      if (nowSeconds() >= (now.request?.deadline ?? 0)) return this.show({ ...now, late: true });
      leaves = true;
      const params = { id: this.o.id };
      if (passkey) await this.call("key-done", { params });
      else await this.call("key-answer", { params, body: { sealed, duration: pick } });
      if (live()) await this.settle(live);
    } catch (error) {
      if (!live()) return;
      if (!leaves) return this.show(known, undefined, error);
      if (mayHaveArrived(error)) await this.settle(live);
      else await this.settle(live, error);
    } finally {
      values.fill("");
    }
  }

  refuse = (): Promise<void> => this.press("key-refuse");
  stop = (): Promise<void> => this.press("key-stop");

  /**
   * The page is hidden or the app is in the background. What was typed stays for a minute, so that the person can copy
   * the next thing. Meanwhile the request is still read: when it ends, the fields go at once.
   */
  leave(): void {
    if (this.away) return;
    this.away = true;
    if (this.view.step === "open") this.keep();
    else this.forget();
  }

  /** The page is left for good, or for too long: what was typed goes. The fields stay unless the phone asks again. */
  forget(): void {
    this.away = true;
    this.left = undefined;
    this.unlocked = false;
    clearTimeout(this.again);
    clearTimeout(this.keeps);
    const { step, known, filled } = this.view;
    if (step !== "open" || !known?.request) return;
    const note = filled.some(Boolean) ? "left" : this.view.note;
    this.set({ ...this.empty(known.request), step: this.asks ? "locked" : "open", note });
  }

  /** What a password manager filled meanwhile stays. */
  back(): void {
    // A phone stops the clock of an app that is away, so the time is looked at here too.
    const gone = this.left === undefined ? 0 : Date.now() - this.left;
    if (gone < 0 || gone >= KEEP_MS) this.forget();
    this.away = false;
    this.left = undefined;
    clearTimeout(this.keeps);
    if (this.closed) return;
    if (this.view.step === "locked") void this.unlock();
    void this.look();
  }

  private keep(): void {
    this.left = Date.now();
    clearTimeout(this.keeps);
    this.keeps = setTimeout(() => this.forget(), KEEP_MS);
  }

  /** Asks for the phone's unlock again, after it was cancelled. */
  async unlock(): Promise<void> {
    const { known, step } = this.view;
    if (step === "locked" && known) await this.openFields(known);
  }

  close(): void {
    if (this.closed) return;
    this.next({ ...firstCardView, ...this.empty(undefined) });
    this.closed = true;
    clearTimeout(this.again);
    clearTimeout(this.ends);
    clearTimeout(this.keeps);
    this.uncover?.();
  }

  private set(change: Partial<CardView>): void {
    if (this.closed) return;
    const view = { ...this.view, ...change };
    const { request } = view.known ?? {};
    this.view = { ...view, ready: view.step === "open" && !!request && isReady(request, this.typed) };
    this.o.tell(this.view);
  }

  /** Forgets what was typed. Gives back how the fields stand from now on. */
  private empty(request: SignedRequest | undefined): Pick<CardView, "filled" | "emptied" | "notes"> {
    const fields = request?.fields ?? [];
    this.typed = fields.map(() => "");
    return { filled: fields.map(() => false), emptied: this.view.emptied + 1, notes: fields.map(() => undefined) };
  }

  /** Begins an action. Gives back whether it is still the last one. */
  private next(change: Partial<CardView>): () => boolean {
    const mine = ++this.turn;
    this.set(change);
    return () => mine === this.turn && !this.closed;
  }

  private async read(): Promise<KnownRow> {
    const row = await this.call("key-request", { params: { id: this.o.id } });
    if (row.id !== this.o.id) throw new Error("another request than the one that was asked for");
    this.account ??= (await this.o.client.call("me")).owner_id;
    return knowRow(this.o.tools, keyServer(this.o.client), this.account, row, nowSeconds());
  }

  private mayAnswer({ row, request, late }: KnownRow): boolean {
    return row.state === "waiting" && !!request && !late;
  }

  /** Reads the request again. Fields that are open stay as they are while it is the same request. */
  private async look(): Promise<void> {
    clearTimeout(this.again);
    const mine = this.turn;
    const live = () => mine === this.turn && !this.closed;
    // Give reads the request itself, and nothing may open the fields again meanwhile.
    if (this.view.step === "sending") return this.readLater();
    try {
      const known = await this.read();
      if (live()) this.show(known);
    } catch (error) {
      if (live()) this.failed(error);
    }
    this.readLater();
  }

  private readLater(): void {
    clearTimeout(this.again);
    if (this.closed || (this.away && this.left === undefined) || this.view.step === "gone") return;
    const row = this.view.known?.row;
    const soon = row && (row.state === "sent" || row.runs.some((run) => run.result === "running"));
    const since = Date.now();
    this.again = setTimeout(
      () => {
        // The computer slept with the page open, and whoever woke it may be somebody else.
        if (!this.away && Date.now() - since >= KEEP_MS) {
          this.forget();
          this.away = false;
        }
        void this.look();
      },
      soon ? READ_SOON_MS : READ_AGAIN_MS,
    );
  }

  /** No answer says nothing about the request: what is on the screen stays, and the next reading may work. */
  private failed(error: unknown): void {
    if (isGone(error)) this.set({ step: "gone", known: undefined, ...this.empty(undefined), error: undefined });
    // Signed out, here or in another tab: nothing that was typed stays.
    else if (isSignedOut(error)) this.set({ ...this.empty(this.view.known?.request), error });
    else if (this.view.step === "loading" || this.view.step === "closed") this.set({ error });
  }

  private show(known: KnownRow, note?: CardNote, error?: unknown): void {
    const { step, known: before } = this.view;
    const now = nowSeconds();
    clearTimeout(this.ends);
    if (!this.mayAnswer(known)) {
      this.uncover?.();
      this.uncover = undefined;
      this.set({ step: "closed", known, now, ...this.empty(known.request), note, error });
      return;
    }
    const left = (known.request?.deadline ?? 0) - now;
    this.ends = setTimeout(() => this.show({ ...known, late: true }), left * 1000);
    const same = before?.row.request === known.row.request && before.row.sig === known.row.sig && before.computer === known.computer;
    if (same && (step === "open" || step === "locked" || step === "unlocking")) return this.set({ known, now });
    const because = step === "unsure" ? lost(known) : before?.request && !same ? "changed" : undefined;
    const pick = same ? this.view.pick : (known.request?.duration ?? 0);
    this.set({ known, now, pick, ...this.empty(known.request), error, note: note ?? because });
    void this.openFields(known);
  }

  /** What the phone can protect is protected; what it can't doesn't stand in the way. */
  private async openFields(known: KnownRow): Promise<void> {
    const { phone, reason = "" } = this.o;
    // Without a field there is nothing to protect.
    if (!phone || (known.request && isPasskey(known.request))) return this.set({ step: "open" });
    const live = this.next({ step: "unlocking" });
    if (!this.uncover) {
      const uncover = await phone.hideScreen().catch(() => undefined);
      if (this.closed || !live()) return uncover?.();
      this.uncover = uncover;
    }
    if (!this.unlocked) {
      const answer = await phone.unlock(reason).catch(() => "unavailable" as const);
      if (!live()) return;
      if (answer === "cancelled") return this.set({ step: "locked" });
      this.asks = answer === "unlocked";
      this.unlocked = this.asks;
    }
    if (this.mayAnswer(this.view.known ?? known)) this.set({ step: "open" });
  }

  /** After an answer left: only the request itself says whether it arrived. */
  private async settle(live: () => boolean, error?: unknown): Promise<void> {
    try {
      const known = await this.read();
      if (live()) this.show(known, known.row.state === "waiting" ? lost(known) : undefined, error);
    } catch (e) {
      if (live() && isGone(e)) this.failed(e);
      else if (live()) this.set({ step: "unsure", error });
    }
    if (live()) this.readLater();
  }

  /** Refuse and Stop also work where the words were not compared: they give nothing away. */
  private async press(name: "key-refuse" | "key-stop"): Promise<void> {
    const { step, busy, known } = this.view;
    if (this.closed || busy || step === "sending" || !known) return;
    const live = this.next({ busy: true, error: undefined, ...(name === "key-refuse" && this.empty(known.request)) });
    try {
      const { state } = await this.call(name, { params: { id: this.o.id } });
      if (!live()) return;
      // When it closed is the server's to say, with the next reading.
      const row: KeyRequestRow = { ...known.row, state, ...(name === "key-refuse" && { result: "refused" }) };
      this.set({ busy: false });
      if (name === "key-refuse") this.show({ ...known, row });
    } catch (error) {
      if (live()) this.set({ busy: false, error });
    }
    if (live()) await this.look();
  }
}
