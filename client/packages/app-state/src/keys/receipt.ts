/**
 * What became of a request for a key, for both apps: its receipt, with Stop, and the history. How it stands is the
 * server's word and always shows. What it was about shows only once this device checked it against the computer's pin.
 */
import { ApiError, type Client } from "@cadenza/app-transport";
import type { Admin, KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { momentText } from "../exactFormat.ts";
import { hostOf } from "./address.ts";
import { keyCalls, type KeyCall } from "./calls.ts";

interface ReceiptPin {
  pub: Uint8Array;
  server: string;
  name: string;
  user: string;
  warn: Admin;
}

interface SignedRequest {
  address: string;
  fields: { label: string }[];
  asked: number;
  deadline: number;
  admin: Admin;
}

interface ReceiptPlace {
  account: string;
  machine: string;
}

type CheckedRequest =
  | { ok: true; request: SignedRequest }
  | { ok: false; why: "late"; request: SignedRequest }
  | { ok: false; why: "update" | "not-paired" | "changed" | "signature" | "malformed" };

/** @internal Exported for its tests. The part of KeyTools a receipt needs. S: where the pins are kept, which is only passed on. */
export interface ReceiptTools<S> {
  crypto: {
    checkRequest(
      body: string,
      sig: string,
      pin: ReceiptPin | undefined,
      expected: ReceiptPlace & { id: string },
      nowSeconds: number,
    ): CheckedRequest;
  };
  pins: {
    readPin(store: S, row: ReceiptPlace): Promise<ReceiptPin | undefined>;
    savePin(store: S, row: ReceiptPlace, pin: ReceiptPin, intent: "warning"): Promise<ReceiptPin | undefined>;
  };
  store: S;
}

type Strongest = (...warnings: Admin[]) => Admin;

interface Source<S> {
  client: Pick<Client, "call" | "baseUrl">;
  tools: ReceiptTools<S>;
  strongest: Strongest;
}

/** What a checked request was about, in what this device knows. */
export interface KnownRequest {
  /** The row that was checked. It is known of no other, not even of one with the same id. */
  row: KeyRequestRow;
  /** The computer, as the person named it on this device. */
  name: string;
  address: string;
  /** What the helper calls the key; empty when it could be mistaken for something else. */
  label: string;
  /** Unix seconds. */
  asked: number;
  deadline: number;
  warn: Admin;
}

/** Sentences that are not among the shared words about keys yet. */
export const receiptWords = {
  use: "Use",
  answered: "Answered",
  elsewhere: "On another device",
  asked: "Asked",
  until: "Until",
  notUsed: "Not used",
  notUsedYet: "Not used yet",
  request: "A request",
  /** Where this device can't tell which computer it was. */
  theComputer: "the computer",
  adminThere: (computer: string) => `Agents on ${computer} run as an administrator.`,
  toComputer: "Go to this computer",
  goTo: (computer: string) => `Go to ${computer}`,
  none: "No requests yet.",
  more: "Show more",
  states: { waiting: "Waiting for you", sent: "Sent", live: "In use", stopping: "Stopping" } as Record<string, string>,
  results: {
    exit: "Ended",
    deadline: "Ended: the time was over",
    stop: "Stopped",
    clock: "Ended: the computer's clock changed",
    admin: "Not opened: Cadenza couldn't check this computer",
    echo: "Ended: a reply contained the key",
    lost: "Lost on the way",
    refused: "Refused",
    expired: "The time was over",
    cancelled: "Cancelled",
    replaced: "Replaced by a newer request",
    off: "Ended: keys were switched off",
    restored: "Ended: the server was restored",
    unconfirmed: "Ended: the computer didn't answer",
  } as Record<string, string>,
  /** The same, when a key was sent and the computer never fetched it. */
  notFetched: { refused: "Stopped before it was used", expired: "Never picked up" } as Record<string, string>,
  /** Below a key that was never opened. */
  askAgain: "The agent can ask again.",
  unknownState: "Update Cadenza to see how this stands.",
} as const;

/** The shared words a receipt needs (agentKeys of @cadenza/strings). */
interface SharedWords {
  computer: string;
  key: string;
  used: (times: number) => string;
  lastReply: (status: number) => string;
  notReported: string;
  unknown: { title: (computer: string) => string };
  sentAdmin: (computer: string) => string;
  sentUnknown: (computer: string) => string;
}

const said = (words: Record<string, string>, key: string) => (Object.keys(words).includes(key) ? words[key] : undefined);

/** Reasons only a computer that was sent a key can give, and the one for a computer that had it and fell silent. */
const AFTER_SENDING = ["stop", "admin", "echo", "lost", "unconfirmed"];

/** Whether a key was sent, as far as the row shows: another device may have answered one that was then refused. */
const wasSent = (r: KeyRequestRow) =>
  r.mine || ["sent", "live", "stopping"].includes(r.state) || r.uses > 0 || r.last_report_missing || AFTER_SENDING.includes(r.result);

/** @internal Exported for its tests. How a request stands, in a few words. */
export function outcome(r: KeyRequestRow): string {
  if (r.state !== "closed") return said(receiptWords.states, r.state) ?? receiptWords.unknownState;
  return (wasSent(r) ? said(receiptWords.notFetched, r.result) : undefined) ?? said(receiptWords.results, r.result) ?? "Ended";
}

/** The computer was sent the key and didn't open it, so nobody there could take it. The next card warns. */
const neverOpened = (r: KeyRequestRow) => r.state === "closed" && r.result === "admin";

/** Stop ends it before the computer fetched the key, and while it is used. */
export const canStop = (r: KeyRequestRow): boolean => r.state === "sent" || r.state === "live";

function usage(r: KeyRequestRow, words: SharedWords): string | undefined {
  if (!wasSent(r) || r.state === "sent") return undefined;
  const last = r.last_report_missing ? words.notReported : r.status > 0 ? words.lastReply(r.status) : "";
  const all = [r.uses > 0 ? words.used(r.uses) : "", last].filter(Boolean).join(", ");
  if (!all) return r.state === "closed" ? receiptWords.notUsed : receiptWords.notUsedYet;
  return all.charAt(0).toUpperCase() + all.slice(1);
}

function warningOf(r: KeyRequestRow, known: KnownRequest | undefined, strongest: Strongest, words: SharedWords): string | undefined {
  const warn = strongest(r.warned, known?.warn ?? "no");
  const name = known?.name ?? receiptWords.theComputer;
  if (warn === "no" || neverOpened(r)) return undefined;
  if (wasSent(r)) return warn === "yes" ? words.sentAdmin(name) : words.sentUnknown(name);
  return warn === "yes" ? receiptWords.adminThere(name) : words.unknown.title(name);
}

/** What is known of this very row: a server may send another computer's under the same id. */
const knownOf = (r: KeyRequestRow, known: KnownRequest | undefined): KnownRequest | undefined =>
  known && (["id", "machine", "request", "sig"] as const).every((part) => known.row[part] === r[part]) ? known : undefined;

export interface ReceiptFace {
  title: string;
  address?: string;
  lines: { name: string; value: string }[];
  warning?: string;
  /** What to do now. */
  next?: string;
}

/** What a receipt says. checked: what this device knows of the request it checked last. */
export function receiptFace(r: KeyRequestRow, checked: KnownRequest | undefined, strongest: Strongest, words: SharedWords): ReceiptFace {
  const known = knownOf(r, checked);
  const lines: [string, string | undefined][] = [
    [words.computer, known?.name],
    [words.key, known?.label],
    [receiptWords.use, usage(r, words)],
    [receiptWords.answered, wasSent(r) && !r.mine ? receiptWords.elsewhere : undefined],
    [receiptWords.asked, known && momentText(known.asked * 1000)],
    [receiptWords.until, known && r.state !== "closed" ? momentText(known.deadline * 1000) : undefined],
  ];
  return {
    title: outcome(r),
    address: known?.address,
    lines: lines.flatMap(([name, value]) => (value ? [{ name, value }] : [])),
    warning: warningOf(r, known, strongest, words),
    next: neverOpened(r) ? receiptWords.askAgain : undefined,
  };
}

/** One row of the history. */
export function historyFace(r: KeyRequestRow, checked: KnownRequest | undefined) {
  const known = knownOf(r, checked);
  return {
    title: known?.address ?? receiptWords.request,
    about: known && `${known.name} · ${momentText(known.asked * 1000)}`,
    outcome: outcome(r),
    toComputer: receiptWords.goTo(known?.name ?? receiptWords.theComputer),
  };
}

/**
 * Checks a request against what this device keeps of its computer, and keeps a stronger warning. known is missing when no
 * pin fits it: then nothing it says may show, nor the name of another helper. error: the warning could not be kept.
 */
async function recognise<S>(
  { tools: { crypto, pins, store }, strongest }: Source<S>,
  account: string,
  row: KeyRequestRow,
): Promise<{ known?: KnownRequest; error?: unknown }> {
  const place = { account, machine: row.machine };
  const pin = await pins.readPin(store, place);
  const checked = crypto.checkRequest(row.request, row.sig, pin, { ...place, id: row.id }, Math.floor(Date.now() / 1000));
  if (!pin || !(checked.ok || checked.why === "late")) return {};
  const { request } = checked;
  const address = hostOf(request.address);
  if (!address) return {};
  const warn = strongest(request.admin, row.warned, pin.warn);
  let error: unknown;
  let kept: ReceiptPin | undefined = pin;
  if (warn !== pin.warn) {
    try {
      kept = await pins.savePin(store, place, { ...pin, warn }, "warning");
    } catch (e) {
      error = e;
    }
  }
  // Another helper was compared meanwhile, in another tab.
  if (!kept) return {};
  const label = request.fields[0]?.label ?? "";
  const known = {
    row,
    name: kept.name,
    address,
    // A letter that looks like another stands only in the agent's own words.
    label: /^[ -~]*$/.test(label) ? label : "",
    asked: request.asked,
    deadline: request.deadline,
    warn: strongest(kept.warn, warn),
  };
  return { known, error };
}

/** Something a screen follows. */
abstract class Followed<T> {
  private readonly listeners = new Set<() => void>();
  protected constructor(private state: T) {}

  readonly subscribe = (tell: () => void): (() => void) => {
    this.listeners.add(tell);
    return () => this.listeners.delete(tell);
  };
  readonly getState = (): T => this.state;

  protected set(change: Partial<T>): void {
    this.state = { ...this.state, ...change };
    for (const tell of this.listeners) tell();
  }
}

export interface ReceiptState {
  known?: KnownRequest;
  /** Stop was pressed, and the request is not read again yet. */
  busy: boolean;
  /** Why Stop failed. */
  error?: unknown;
  /** Why the request couldn't be checked, or its warning kept. */
  unchecked?: unknown;
}

/** An open request is read again this long after it was read, and after a read that gave nothing. */
const READ_AGAIN_MS = 5_000;
const TRY_AGAIN_MS = 30_000;
/** A request is over within minutes. A server that says otherwise is asked only so often. */
const MAX_READS = 200;

/** One receipt: made for one request, and shown each row of it that is read. */
export class Receipt<S> extends Followed<ReceiptState> {
  private readonly call: KeyCall;
  private account?: string;
  private row?: KeyRequestRow;
  private reload: () => void = () => undefined;
  private reads = 0;

  constructor(private readonly source: Source<S>) {
    super({ busy: false });
    this.call = keyCalls(source.client);
  }

  /** reload: reads the request again, which shows its next row. Returns how to stop. */
  show(row: KeyRequestRow, reload: () => void): () => void {
    const moved = this.row?.state !== row.state;
    this.row = row;
    this.reload = reload;
    this.set({ busy: false, ...(moved ? { error: undefined } : {}) });
    let live = true;
    void this.check(row, () => live);
    let timer: ReturnType<typeof setTimeout> | undefined;
    const readAfter = (ms: number) => {
      timer = setTimeout(() => {
        if (this.reads++ >= MAX_READS) return;
        reload();
        readAfter(TRY_AGAIN_MS);
      }, ms);
    };
    if (row.state !== "closed") readAfter(READ_AGAIN_MS);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }

  /** Works for a request this device can't check, too. */
  readonly stop = async (): Promise<void> => {
    const { row } = this;
    if (!row || !canStop(row) || this.getState().busy) return;
    this.set({ busy: true, error: undefined });
    try {
      await this.call("key-stop", { params: { id: row.id } });
    } catch (error) {
      // A conflict: it is over already, which the next row says.
      if (!(error instanceof ApiError && error.kind === "conflict")) this.set({ busy: false, error });
    }
    this.reload();
  };

  private async check(row: KeyRequestRow, live: () => boolean): Promise<void> {
    try {
      this.account ??= (await this.source.client.call("me")).owner_id;
      const { known, error } = await recognise(this.source, this.account, row);
      if (live()) this.set({ known, unchecked: error });
    } catch (unchecked) {
      if (live()) this.set({ unchecked });
    }
  }
}

export interface HistoryState {
  /** Undefined until the server answered. One of each id: those that wait stand first, then the other open ones. */
  rows?: readonly KeyRequestRow[];
  /** How many of them show: each has a signature to check. */
  shown: number;
  known: ReadonlyMap<string, KnownRequest>;
  error?: unknown;
}

const PAGE = 20;

const rank = (r: KeyRequestRow) => (r.state === "waiting" ? 0 : r.state === "closed" ? 2 : 1);

/** Every request of the account. */
export class RequestHistory<S> extends Followed<HistoryState> {
  private readonly call: KeyCall;
  private account = "";
  /** Counts what makes an older list stale. */
  private turn = 0;
  private away = false;

  constructor(private readonly source: Source<S>) {
    super({ shown: PAGE, known: new Map() });
    this.call = keyCalls(source.client);
  }

  /** Reads the list, and again while it is on show and nobody left it. Returns how to stop. */
  start(): () => void {
    let live = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const read = async (onlyNew: boolean) => {
      if (!this.away) await this.read(onlyNew);
      if (live) timer = setTimeout(() => void read(true), READ_AGAIN_MS);
    };
    void read(false);
    return () => {
      live = false;
      clearTimeout(timer);
      this.turn += 1;
    };
  }

  /** The page is hidden, or the app left the front. */
  leave(): void {
    this.away = true;
  }

  back(): void {
    this.away = false;
    void this.load();
  }

  readonly load = (): Promise<void> => this.read(false);

  /** onlyNew: what was checked before and says the same is not checked again. */
  private async read(onlyNew: boolean): Promise<void> {
    const turn = ++this.turn;
    try {
      const { requests } = await this.call("key-requests");
      if (turn !== this.turn) return;
      const sorted = [...requests].sort((a, b) => rank(a) - rank(b));
      const seen = new Set<string>();
      const rows = sorted.filter((r) => !seen.has(r.id) && seen.add(r.id));
      this.set({ rows });
      this.account ||= (await this.source.client.call("me")).owner_id;
      const { shown, known } = this.getState();
      const asBefore = (r: KeyRequestRow) => onlyNew && knownOf(r, known.get(r.id))?.row.warned === r.warned;
      const error = await this.check(
        turn,
        rows.slice(0, shown).filter((r) => !asBefore(r)),
      );
      if (turn === this.turn) this.set({ error });
    } catch (error) {
      if (turn === this.turn) this.set({ error });
    }
  }

  readonly more = (): void => {
    const { rows = [], shown } = this.getState();
    this.set({ shown: shown + PAGE });
    if (this.account) void this.check(this.turn, rows.slice(shown, shown + PAGE)).then((error) => error && this.set({ error }));
  };

  /** Gives back what failed last. */
  private async check(turn: number, rows: readonly KeyRequestRow[]): Promise<unknown> {
    let failed: unknown;
    for (const row of rows) {
      const { known, error } = await recognise(this.source, this.account, row).catch((e: unknown) => ({ known: undefined, error: e }));
      if (turn !== this.turn) return undefined;
      failed = error ?? failed;
      const all = new Map(this.getState().known);
      if (known) all.set(row.id, known);
      else all.delete(row.id);
      this.set({ known: all });
      // A signature takes a phone a while: the screen gets its turn after each.
      await new Promise((done) => setTimeout(done));
    }
    return failed;
  }
}
