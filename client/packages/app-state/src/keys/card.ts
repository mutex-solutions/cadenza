/**
 * The card about one request for a key, for both apps: what it may show, when there is a field, and Send. What was typed
 * stands in one place, the view's `typed`; every way out of an open field empties it. When in doubt there is no field.
 */
import { ApiError, PlainError, type Client } from "@cadenza/app-transport";
import type { Admin, KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { hostOf } from "./address.ts";
import { keyCalls, type KeyCall } from "./calls.ts";

/** What this device keeps of the computer. The card is handed how to read and check it (@cadenza/key-card). */
interface CardPin {
  pub: Uint8Array;
  server: string;
  name: string;
  user: string;
  warn: Admin;
}

interface CardRequest {
  address: string;
  fields: { label: string }[];
  deadline: number;
  admin: Admin;
  saysAgent: string;
  saysTask: string;
  saysWhy: string;
}

interface CardPlace {
  account: string;
  machine: string;
}

/** @internal Exported for its tests. The part of KeyTools a card needs. S: where the pins are kept, which the card only passes on. */
export interface CardTools<S> {
  crypto: {
    checkRequest(
      body: string,
      sig: string,
      pin: CardPin | undefined,
      expected: CardPlace & { id: string },
      nowSeconds: number,
    ): { ok: true; request: CardRequest } | { ok: false; why: WhyNot };
    checkPair(
      body: string,
      sig: string,
      expected: CardPlace,
    ): { ok: true; pair: { server: string; user: string; helper: string; public: Uint8Array } } | { ok: false; why: WhyNot };
    sealAnswer(body: string, values: string[]): Promise<string>;
  };
  pins: {
    readPin(store: S, row: CardPlace): Promise<CardPin | undefined>;
    savePin(store: S, row: CardPlace, pin: CardPin, intent: "warning"): Promise<CardPin | undefined>;
  };
  store: S;
}

/** The phone itself. A card without one is the web's. */
export interface CardPhone {
  unlock(reason: string): Promise<"unlocked" | "cancelled" | "unavailable">;
  hideScreen(): Promise<(() => void) | undefined>;
  /** False: this app takes no key at all, so nobody is sent to compare words for one. */
  takesKeys?: false;
}

type WhyNot = "update" | "not-paired" | "changed" | "signature" | "malformed" | "late";
/** Why there is no field. failed: something went wrong, and the person may try again. over: the request waits no more. */
export type CardStop =
  WhyNot | "pending" | "blocked" | "removed" | "conflict" | "still-locked" | "cannot-hide" | "cannot-unlock" | "failed" | "over";

/** Stops after which the request may have ended: one waits only while its computer is approved. */
const ENDED: readonly CardStop[] = ["over", "conflict", "changed", "pending", "blocked", "removed"];

/** What a checked request says, in what this device knows. */
export interface CardFace {
  /** The computer, as the person named it on this device. */
  name: string;
  address: string;
  /** A time of day. */
  until: string;
  warn: Admin;
  /** What the helper calls the key; empty when it could be mistaken for something else. */
  label: string;
  says: string[];
}

export interface CardView {
  /** Only "open" has a field to type in. "locked": the app left the front, and the phone asks for its unlock again. */
  step: "checking" | "locked" | "unlocking" | "open" | "sending" | "stopped";
  /** There only for a request that passed every check; also where only the phone itself stands in the way of the field. */
  face?: CardFace;
  typed: string;
  stop?: CardStop;
  /** This device's name for the computer, when it stopped. */
  name?: string;
  error?: unknown;
}

export const firstCardView: CardView = { step: "checking", typed: "" };

/** Sentences that are not among the shared words about keys yet. */
export const cardWords = {
  asks: (computer: string) => `${computer} asks to use a key`,
  toComputer: "Go to this computer",
  unlock: "Unlock to type a key",
  badKey: "This can't be a key: it is too long, or has a line break in it.",
  notSealed: "The key couldn't be locked for the computer, so nothing was sent. Try again.",
  stopped: {
    update: () => "Update Cadenza to answer this.",
    "not-paired": () => "Compare this computer's words on this device first.",
    changed: (computer) => `${computer} has a new helper. Compare its words again.`,
    signature: () => "This request doesn't come from the computer's helper. Nothing can be sent for it.",
    malformed: () => "This request can't be read. Nothing can be sent for it.",
    late: () => "The time for this request is over, or the computer's clock is wrong.",
    pending: (computer) => `${computer} isn't allowed to ask for keys yet.`,
    blocked: (computer) => `Requests from ${computer} are blocked.`,
    removed: (computer) => `${computer} was removed.`,
    conflict: (computer) => `${computer} was changed on another device just now.`,
    "still-locked": () => "Unlock the phone to type a key.",
    "cannot-hide": () => "This app can't take a key. Answer on a computer.",
    "cannot-unlock": () => "This phone can't ask for its unlock. Answer on a computer.",
    failed: () => "",
    over: () => "This request doesn't wait any more.",
  } satisfies Record<CardStop, (computer: string) => string>,
};

/** The line that stands in the place of the field. */
export const stopLine = (stop: CardStop, name = "This computer"): string => cardWords.stopped[stop](name);

/** 1 to 512 bytes, and no control character: what the helper takes. */
export const usableKey = (typed: string): boolean =>
  typed !== "" && new TextEncoder().encode(typed).length <= 512 && ![...typed].some((c) => c < " ");

class Stopped extends Error {
  constructor(
    readonly stop: CardStop,
    readonly computer?: string,
    readonly face?: CardFace,
  ) {
    super(stop);
  }
}

const timeOfDay = (seconds: number): string => {
  const at = new Date(seconds * 1000);
  return [at.getHours(), at.getMinutes()].map((n) => String(n).padStart(2, "0")).join(":");
};

const nowSeconds = () => Math.floor(Date.now() / 1000);
const sameBytes = (a: Uint8Array, b: Uint8Array) => a.length === b.length && a.every((byte, i) => byte === b[i]);

interface CardOptions<S> {
  client: Pick<Client, "call" | "baseUrl">;
  row: KeyRequestRow;
  tools: CardTools<S>;
  strongest: (...warnings: Admin[]) => Admin;
  phone?: CardPhone;
  /** Reads the request again for who shows the card: it waits no more, or isn't there. */
  reload: () => void;
  tell: (view: CardView) => void;
}

/** One card: made for one request, closed for good with close(). */
export class RequestCard<S> {
  private view = firstCardView;
  private readonly call: KeyCall;
  private row: KeyRequestRow;
  private account?: string;
  /** Whether this device's approval went through, so that the request may get a field. */
  private allowed = false;
  private unlocked = false;
  private away = false;
  private uncover?: () => void;
  private closed = false;
  /** Each action takes a turn. What an earlier one still waits for changes nothing any more. */
  private turn = 0;
  private timer?: ReturnType<typeof setTimeout>;

  constructor(private readonly o: CardOptions<S>) {
    this.call = keyCalls(o.client);
    this.row = o.row;
  }

  /** Opens the card, or starts over after something went wrong. */
  async open(): Promise<void> {
    if (this.closed) return;
    const live = this.next({ step: "checking", typed: "" });
    try {
      await this.prepare(live);
    } catch (e) {
      this.stopWith(live, e);
    }
  }

  type(typed: string): void {
    if (this.view.step === "open") this.set({ ...this.view, typed });
  }

  async send(): Promise<void> {
    const { step, face, typed } = this.view;
    if (step !== "open" || !face || !usableKey(typed)) return;
    const row = this.row;
    const live = this.next({ step: "sending", face, typed: "" });
    try {
      const sealed = await this.seal(row.request, typed);
      const now = await this.look(row);
      if (!live()) return;
      // The person agreed to another warning, or to another name: they see this one first.
      if (now.face.warn !== face.warn || now.face.name !== face.name) {
        this.stopAt(now.deadline);
        return await this.showField(live, now.face);
      }
      await this.call("key-answer", { params: { id: row.id }, body: { sealed, seen_warn: face.warn } });
      this.stopWith(live, new Stopped("over"));
    } catch (e) {
      await this.recover(live, e);
    }
  }

  async refuse(): Promise<void> {
    if (this.closed || this.view.step === "sending" || this.view.stop === "over") return;
    const live = this.next({ step: "sending", face: this.view.face, typed: "" });
    try {
      await this.call("key-refuse", { params: { id: this.row.id } });
      this.stopWith(live, new Stopped("over"));
    } catch (e) {
      await this.recover(live, e);
    }
  }

  /** The page is hidden, or the app left the front, which the phone's own question for the unlock takes too. */
  leave(): void {
    this.away = true;
    this.unlocked = false;
    if (this.view.step === "open") this.set({ ...this.view, step: this.o.phone ? "locked" : "open", typed: "" });
  }

  back(): void {
    this.away = false;
    // What this phone can't answer may be answered elsewhere meanwhile.
    if (this.view.step === "locked" || this.view.stop === "cannot-hide") void this.open();
  }

  close(): void {
    if (this.closed) return;
    this.next(firstCardView);
    this.closed = true;
    clearTimeout(this.timer);
    this.uncover?.();
  }

  private set(view: CardView): void {
    this.view = view;
    this.o.tell(view);
  }

  private async seal(body: string, typed: string): Promise<string> {
    try {
      return await this.o.tools.crypto.sealAnswer(body, [typed]);
    } catch {
      // Without the library's own error as its cause: that one could hold what was typed, and causes go to the log.
      throw new PlainError(cardWords.notSealed);
    }
  }

  /** Begins an action. Gives back whether it is still the last one. */
  private next(view: CardView): () => boolean {
    const mine = ++this.turn;
    if (!this.closed) this.set(view);
    return () => mine === this.turn && !this.closed;
  }

  /** Ends in an open field, or throws. */
  private async prepare(live: () => boolean, error?: unknown): Promise<void> {
    if (!this.allowed) {
      const { pin } = await this.look(this.row);
      if (!live()) return;
      if (!(await this.allow(pin, live))) return;
    }
    const row = await this.call("key-request", { params: { id: this.row.id } });
    if (row.id !== this.row.id || row.machine !== this.row.machine) throw new Stopped("changed", this.view.face?.name);
    if (row.state !== "waiting") throw new Stopped("over");
    const { face, deadline } = await this.look(row);
    if (!live()) return;
    this.row = row;
    this.stopAt(deadline);
    await this.showField(live, face, error);
  }

  /** Checks a request against what this device knows now, and keeps a stronger warning. */
  private async look(row: KeyRequestRow): Promise<{ pin: CardPin; face: CardFace; deadline: number }> {
    const { crypto, pins, store } = this.o.tools;
    this.account ??= (await this.o.client.call("me")).owner_id;
    const place = { account: this.account, machine: row.machine };
    const pin = await pins.readPin(store, place);
    const checked = crypto.checkRequest(row.request, row.sig, pin, { ...place, id: row.id }, nowSeconds());
    if (!checked.ok && checked.why === "not-paired" && this.o.phone?.takesKeys === false) throw new Stopped("cannot-hide");
    if (!checked.ok) throw new Stopped(checked.why, pin?.name);
    if (!pin) throw new Stopped("not-paired");
    const { request } = checked;
    const address = hostOf(request.address);
    if (!address) throw new Stopped("malformed");
    const warn = this.o.strongest(request.admin, row.warned, pin.warn);
    const kept = warn === pin.warn ? pin : await pins.savePin(store, place, { ...pin, warn }, "warning");
    // Another helper was compared meanwhile, in another tab.
    if (!kept) throw new Stopped("changed", pin.name);
    const label = request.fields[0]?.label ?? "";
    const face = {
      name: kept.name,
      address,
      until: timeOfDay(request.deadline),
      warn: this.o.strongest(kept.warn, warn),
      // A letter that looks like another stands only in the agent's own words.
      label: /^[ -~]*$/.test(label) ? label : "",
      says: [request.saysAgent, request.saysTask, request.saysWhy].filter((words) => words !== ""),
    };
    return { pin: kept, face, deadline: request.deadline };
  }

  /** Repeats this device's approval of an approved computer, and of no other. False: the card moved on. */
  private async allow(pin: CardPin, live: () => boolean): Promise<boolean> {
    const { machine } = this.row;
    const { helpers } = await this.call("key-helpers");
    const helper = helpers.find((h) => h.machine === machine);
    // The server keeps a removed computer in its list.
    if (!helper || helper.state === "removed") throw new Stopped("removed", pin.name);
    const place = { account: this.account ?? "", machine };
    const checked = this.o.tools.crypto.checkPair(helper.statement, helper.sig, place);
    if (!checked.ok && checked.why === "update") throw new Stopped("update", pin.name);
    const fits =
      checked.ok && sameBytes(checked.pair.public, pin.pub) && checked.pair.server === pin.server && checked.pair.user === pin.user;
    if (!fits) throw new Stopped("changed", pin.name);
    if (helper.state !== "approved") throw new Stopped(helper.state === "blocked" ? "blocked" : "pending", pin.name);
    if (!live()) return false;
    const body = { helper: checked.pair.helper, round: helper.round, warn: pin.warn };
    const { state } = await this.call("key-helper-approve", { params: { machine }, body }).catch((e: unknown) => {
      throw e instanceof ApiError && e.kind === "conflict" ? new Stopped("conflict", pin.name) : e;
    });
    if (state !== "approved") throw new Stopped("pending", pin.name);
    this.allowed = live();
    return this.allowed;
  }

  /** On the phone only once its screen is hidden and it was unlocked. */
  private async showField(live: () => boolean, face: CardFace, error?: unknown): Promise<void> {
    const { phone } = this.o;
    if (phone) {
      await this.cover(phone, face);
      if (!live()) return;
      if (!this.unlocked && this.away) return this.set({ step: "locked", face, typed: "" });
      if (!this.unlocked) {
        this.set({ step: "unlocking", face, typed: "" });
        const answer = await phone.unlock(cardWords.unlock);
        if (!live()) return;
        if (answer === "unavailable") throw new Stopped("cannot-unlock", face.name, face);
        if (answer !== "unlocked") throw new Stopped("still-locked");
        this.unlocked = true;
      }
    }
    this.set({ step: "open", face, typed: "", error });
  }

  private async cover(phone: CardPhone, face: CardFace): Promise<void> {
    if (this.uncover) return;
    const uncover = await phone.hideScreen();
    if (!uncover) throw new Stopped("cannot-hide", face.name, face);
    // Closed, or covered by a later turn, while the phone was asked.
    if (this.closed || this.uncover) uncover();
    else this.uncover = uncover;
  }

  /** The field goes when the request's time is over, whatever the card waits for. */
  private stopAt(deadline: number): void {
    clearTimeout(this.timer);
    this.timer = setTimeout(
      () => {
        // A key that is on its way is the server's to refuse, and if it comes back the request is looked at again.
        if (this.view.step !== "sending") this.stopWith(this.next(this.view), new Stopped("late"));
      },
      Math.max(0, deadline * 1000 - Date.now()),
    );
  }

  /** Something failed on the way: nothing is sent again by itself. The request is read, and the field starts empty. */
  private async recover(live: () => boolean, error: unknown): Promise<void> {
    if (!live()) return;
    if (error instanceof Stopped) return this.stopWith(live, error);
    try {
      await this.prepare(live, error);
    } catch (e) {
      this.stopWith(live, e, error);
    }
  }

  /** before: what had failed already, so that a stop doesn't hide it. */
  private stopWith(live: () => boolean, e: unknown, before?: unknown): void {
    if (!live()) return;
    const gone = e instanceof ApiError && e.status === 404;
    const stop = e instanceof Stopped ? e.stop : gone ? "over" : "failed";
    clearTimeout(this.timer);
    this.next({
      step: "stopped",
      stop,
      name: e instanceof Stopped ? e.computer : undefined,
      face: e instanceof Stopped ? e.face : undefined,
      typed: "",
      error: stop === "failed" ? e : stop === "over" ? undefined : before,
    });
    this.allowed = false;
    if (ENDED.includes(stop)) this.o.reload();
  }
}
