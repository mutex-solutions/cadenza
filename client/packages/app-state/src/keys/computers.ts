/** The computers that may ask, for both apps: which buttons each has, and the only calls that allow, block or remove one. */
import { ApiError, type Client } from "@cadenza/app-transport";
import { showsLetter } from "@cadenza/app-transport/keyText";
import type { KeyHelperRow } from "@cadenza/app-transport/keysApi";
import { keyCalls, keyServer, type KeyCall } from "./calls.ts";
import { computerName, plainName } from "./known.ts";
import type { KeyParts, KeyPin, SignedPair, WhyNot } from "./parts.ts";
import { Watched } from "./watch.ts";

/** One computer as this device knows it. */
export interface KeyComputer {
  machine: string;
  /** As it stands on the screen. */
  name: string;
  /** What is kept with its words, without the quotes of the screen. */
  called: string;
  state: "new" | "allowed" | "blocked" | "nomatch";
  /** Its words were compared on this very device. */
  compared: boolean;
  /** Others were compared on this device before: its lock is another one now. */
  changed: boolean;
  /** The eight words. None when who it says it is doesn't check: all that is left then is Remove. */
  words: string[];
  why?: WhyNot;
  row: KeyHelperRow;
  pair?: SignedPair;
}

export interface KeyComputersState {
  computers?: readonly KeyComputer[];
  busy: boolean;
  /** The list couldn't be read. */
  error?: unknown;
  /** What a button couldn't do. It stays until the next one. */
  failed?: unknown;
}

const STATES: Record<string, string> = {
  new: "New · Waiting for you",
  allowed: "Allowed",
  blocked: "Blocked",
  nomatch: "Words didn’t match",
};

/** The line under its name in the list. */
export const computerState = ({ state, compared, changed }: KeyComputer): string =>
  `${STATES[state]}${changed ? " · Its words changed" : state === "allowed" && !compared ? " · Not compared here" : ""}`;

const samePin = (a: SignedPair, b: KeyPin) =>
  a.public.length === b.pub.length && a.public.every((byte, i) => byte === b.pub[i]) && a.server === b.server && a.user === b.user;

export class KeyComputers extends Watched<KeyComputersState> {
  private readonly call: KeyCall;
  private account?: string;

  constructor(
    private readonly client: Pick<Client, "call" | "baseUrl">,
    private readonly tools: KeyParts,
  ) {
    super({ busy: false });
    this.call = keyCalls(client);
  }

  protected async read(): Promise<Partial<KeyComputersState>> {
    const { helpers } = await this.call("key-helpers");
    this.account ??= (await this.client.call("me")).owner_id;
    const all: KeyComputer[] = [];
    for (const row of helpers) {
      const computer = await this.know(this.account, row);
      if (computer) all.push(computer);
    }
    return { computers: all.sort((a, b) => Number(b.state === "new") - Number(a.state === "new")) };
  }

  /** Nothing for a removed one, whose pin goes. The pin of one with another lock stays, or nobody would hear that it changed. */
  private async know(account: string, row: KeyHelperRow): Promise<KeyComputer | undefined> {
    const { crypto, pins, store } = this.tools;
    const place = { server: keyServer(this.client), account, machine: row.machine };
    if (row.state === "removed") {
      await pins.deletePin(store, place);
      return undefined;
    }
    const pin = await pins.readPin(store, place);
    const checked = crypto.checkPair(row.statement, row.sig, place);
    const pair = checked.ok ? checked.pair : undefined;
    const compared = !!pin && !!pair && samePin(pair, pin);
    const state = row.state === "allowed" || row.state === "blocked" || row.state === "nomatch" ? row.state : "new";
    const own = plainName((compared && pin?.name) || row.name);
    const called = showsLetter(own) ? own : row.machine;
    return {
      machine: row.machine,
      name: computerName(called, row.machine),
      called,
      state,
      compared,
      changed: !!pin && !!pair && !compared,
      words: pair ? pins.words(pair) : [],
      why: checked.ok ? undefined : checked.why,
      row,
      pair,
    };
  }

  /**
   * The person says that all eight words are the same. The words they saw belong to this pair, so this pair is kept, and
   * then its computer is allowed: also one that was allowed already, for a phone gets notifications only after that. A
   * blocked one stays blocked until Allow again.
   */
  readonly match = (c: KeyComputer): Promise<void> =>
    this.act(async () => {
      const { pair, words, row } = c;
      if (!pair || !this.account || words.length !== 8 || !words.every(Boolean)) return;
      const { pins, store } = this.tools;
      const pin = { pub: pair.public, server: pair.server, name: c.called, user: pair.user };
      await pins.savePin(store, { server: keyServer(this.client), account: this.account, machine: c.machine }, pin);
      if (c.state !== "blocked") await this.approve(c, row, pair, c.state === "nomatch");
    });

  readonly nomatch = (c: KeyComputer): Promise<void> =>
    this.act(async () => {
      if (!c.pair) return;
      await this.forget(c);
      await this.call("key-helper-nomatch", { params: { machine: c.machine }, body: { helper: c.pair.helper, round: c.row.round } });
    });

  readonly block = (c: KeyComputer): Promise<void> =>
    this.act(async () => {
      const helper = c.pair?.helper ?? c.row.helper_id;
      await this.call("key-helper-block", { params: { machine: c.machine }, body: { helper, round: c.row.round } });
    });

  /** Only where the words were compared; otherwise they are compared first. */
  readonly allowAgain = (c: KeyComputer): Promise<void> =>
    this.act(async () => {
      if (c.pair && c.compared) await this.approve(c, c.row, c.pair, true);
    });

  readonly remove = (c: KeyComputer): Promise<void> =>
    this.act(async () => {
      await this.call("key-helper-remove", { params: { machine: c.machine } });
      await this.forget(c);
    });

  private async approve(c: KeyComputer, { round }: KeyHelperRow, { helper }: SignedPair, unblock: boolean): Promise<void> {
    await this.call("key-helper-approve", { params: { machine: c.machine }, body: { helper, round, ...(unblock && { unblock }) } });
  }

  private async forget({ machine }: KeyComputer): Promise<void> {
    if (this.account) await this.tools.pins.deletePin(this.tools.store, { server: keyServer(this.client), account: this.account, machine });
  }

  /** One at a time, and the list is read again whatever came of it. After a conflict the person decides anew. */
  private async act(work: () => Promise<void>): Promise<void> {
    if (this.state.busy) return;
    this.set({ busy: true, failed: undefined });
    let failed: unknown;
    try {
      await work();
    } catch (e) {
      const changed = e instanceof ApiError && e.kind === "conflict";
      failed = changed ? new ApiError(e.kind, "This computer changed just now. Look at it again.", e.status) : e;
    }
    await this.load();
    this.set({ busy: false, failed });
  }
}
