// Sends what notifications show, as chosen in this browser. A choice goes out at once, and the request outlasts the page.
// One to show less is kept here until the server confirms it, and until then this browser's notifications say nothing of
// what they are about (public/sw.js). One to show more stays only in this page. Each goes with the number of
// the choice it was made on, so the server refuses to show more when somebody chose since, in whatever order they arrive.
import { choosing, showsMore, showsNow, type Shows } from "@cadenza/app-state";
import { ApiError, type Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { accountOf, read, SIGNED_IN, write } from "./kept.ts";

const KEPT = "cadenza.notify-shows";
/** A cache by this name tells the service worker that a choice to show less waits. The same name is in public/sw.js. */
const MARK = "cadenza-shows-less";
/** The saved copy of the app, also named there. */
const SHELL = "cadenza-shell-v2";

/** A choice that the server hasn't confirmed; rev: the shows_rev it was made on. */
interface Kept {
  account: string;
  shows: Shows;
  rev: number;
}

interface State {
  /** The last answer about what shows. */
  said?: NotificationSettings;
  /** A choice to show more that is on its way. */
  trying?: Shows;
  /** One that waits until what was chosen before it is answered. It shows already. */
  next?: Shows;
  /** The answers to what was chosen on this page, each with its number. */
  own?: NotificationSettings[];
  busy?: boolean;
  /** What didn't get through: the last choice to show more, or the one to show less that is kept. */
  unsaved?: "more" | "less";
}

const idle: State = { busy: false };

function parse(text: string | null): Kept | undefined {
  try {
    return (JSON.parse(text ?? "null") as Kept | null) ?? undefined;
  } catch {
    return undefined;
  }
}

/** The settings as they are, when the server refused a choice as too late. */
const refusal = (e: unknown) => (e instanceof ApiError ? e.notifications : undefined);

export class ShowsSending {
  private state: State = idle;
  private ownsState?: () => boolean;
  private readonly heard = new Set<() => void>();
  /** Goes up with each choice: only the last one says how it went. */
  private turn = 0;
  private stopWaiting?: () => void;
  /** The newest request. */
  private flight?: Promise<void>;
  /** Ends once every request of this page is answered, also those a newer one has overtaken. */
  private underWay?: Promise<void>;
  private marking: Promise<unknown> = Promise.resolve();
  /** What the browser had no room to keep. */
  private unwritten?: Kept;

  constructor(private readonly client: Client) {}

  // The same account can sign back in while its old request is still on the way. Only kept reductions carry over.
  readonly getState = () => (this.ownsState?.() ? this.state : idle);
  readonly subscribe = (f: () => void) => {
    this.heard.add(f);
    return () => void this.heard.delete(f);
  };

  /** What this browser holds to until the server confirms it. */
  kept(): Kept | undefined {
    const k = this.unwritten ?? parse(read(KEPT));
    return k?.account === accountOf(this.client) ? k : undefined;
  }

  /** Whether a choice still waits here: one to show less until the server has it, one to show more until it goes out. */
  waits(): boolean {
    return !!this.getState().next || !!this.kept();
  }

  /** The newer of what the page read and what a choice was answered. */
  newest(server: NotificationSettings): NotificationSettings {
    const { said } = this.getState();
    return said && (said.shows_rev ?? 0) > (server.shows_rev ?? 0) ? said : server;
  }

  private sameSignIn() {
    const account = accountOf(this.client);
    const signedIn = read(SIGNED_IN);
    return () => account === accountOf(this.client) && signedIn === read(SIGNED_IN);
  }

  /** What server became through this page's own choices alone, never past one made elsewhere while the page was behind. */
  private past(server: NotificationSettings): NotificationSettings {
    const next = this.getState().own?.find((s) => s.shows_rev === (server.shows_rev ?? 0) + 1);
    return next ? this.past(next) : server;
  }

  /**
   * Sends a choice made on what the server said last. One to show more waits for those before it, and doesn't go when a
   * newer one is made meanwhile. True once the server has it and nothing else was chosen since.
   */
  async choose(server: NotificationSettings, shows: Shows): Promise<boolean> {
    const turn = ++this.turn;
    const same = this.sameSignIn();
    const current = () => turn === this.turn && same();
    this.stopWaiting?.();
    const more = showsMore(shows, this.getState().trying ?? this.kept()?.shows ?? showsNow(server));
    this.set({ trying: undefined, unsaved: undefined, next: more ? shows : undefined });
    if (!more) await this.less(shows, server.shows_rev);
    else {
      while (this.underWay && current()) await this.underWay;
      if (current() && this.kept()) await this.resend();
      if (!current()) return false;
      if (this.kept()) this.set({ unsaved: "more", next: undefined });
      else await this.fly(this.more(this.past(server), shows, current));
    }
    return current() && !this.getState().unsaved;
  }

  /** Sends again what is kept, unless something is on its way. */
  async resend(): Promise<void> {
    write("cadenza.notify-more", null); // Discard any choice left by an earlier version.
    const k = this.kept();
    if (this.flight) return this.flight;
    if (k) return this.less(k.shows, k.rev);
    await this.mark();
  }

  /** Somebody else uses this browser now. */
  forget(): void {
    this.turn++;
    this.stopWaiting?.();
    this.flight = this.underWay = undefined;
    this.state = idle;
    this.keep(undefined);
  }

  private set(change: State) {
    const state = this.getState();
    this.state = { ...state, ...change, said: change.said ? this.newest(change.said) : state.said };
    this.ownsState = this.sameSignIn();
    this.heard.forEach((f) => f());
  }

  private fly(work: Promise<void>) {
    const flight = work.finally(() => {
      if (this.flight !== flight) return;
      this.flight = undefined;
      this.set({ busy: false });
    });
    this.flight = flight;
    const all = Promise.allSettled([this.underWay, flight]).then(() => {
      if (this.underWay === all) this.underWay = undefined;
    });
    this.underWay = all;
    this.set({ busy: true });
    return flight;
  }

  private send(shows: Shows, rev: number | undefined, noWait: boolean, current: () => boolean) {
    const same = this.sameSignIn();
    const body = { shows, shows_rev: rev };
    const saving = this.client.call("notification-settings-change", { body, keepalive: true, noWait }).then((said) => {
      if (same()) this.set({ own: [...(this.getState().own ?? []), said] });
      return said;
    });
    return choosing(this.client, saving, current, () => ["shows"]);
  }

  /** A navigation can cut off the answer shortly before pagehide. */
  private waitForExit(deadline: number) {
    const remaining = deadline - performance.now();
    if (remaining <= 0) return;
    return new Promise<void>((resolve) => {
      const stop = () => {
        clearTimeout(timer);
        this.stopWaiting = undefined;
        resolve();
      };
      const timer = setTimeout(stop, Math.min(1000, remaining));
      this.stopWaiting = stop;
    });
  }

  private async more(server: NotificationSettings, shows: Shows, current: () => boolean) {
    const send = () => this.send(shows, server.shows_rev, true, current);
    const before = showsNow(server);
    let undo = false;
    let handedOff = false;
    let confirmed = false;
    const saved = (said: NotificationSettings) => {
      confirmed = true;
      if (current()) this.set({ said, unsaved: undefined });
    };
    const leaving = () => {
      if (!current() || this.kept()) return;
      handedOff = true;
      this.stopWaiting?.();
      void send().then(saved, (e: unknown) => {
        if (current()) this.set({ said: refusal(e) });
      });
    };
    window.addEventListener("pagehide", leaving, { once: true });
    this.set({ trying: shows, next: undefined });
    // Leave room for pagehide only within the transport’s change limit.
    const deadline = performance.now() + 60_000;
    try {
      saved(await send());
    } catch (e) {
      if (!current()) return;
      if (!handedOff && e instanceof ApiError && !e.neverSent && (e.status === 0 || e.status >= 500)) {
        undo = this.newest(server) === server && showsMore(shows, before);
        if (undo && e.status === 0) await this.waitForExit(deadline);
      }
      if (!current()) return;
      this.set({ unsaved: confirmed ? undefined : "more", said: refusal(e), trying: undefined });
    } finally {
      window.removeEventListener("pagehide", leaving);
      if (current()) this.set({ trying: undefined });
    }
    // After handoff even a late server failure says nothing about the other send.
    if (undo && !handedOff && current() && this.newest(server) === server) await this.less(before, server.shows_rev);
  }

  private less(shows: Shows, rev = 0) {
    const k = { account: accountOf(this.client), shows, rev };
    this.keep(k);
    // A waiting increase advances the turn but still needs this answer. Forgetting clears the flight.
    const same = this.sameSignIn();
    const current = (): boolean => this.flight === flight && same();
    const settled = (said: NotificationSettings) => {
      if (!current()) return;
      if (JSON.stringify(this.kept()) === JSON.stringify(k)) this.keep(undefined);
      const { unsaved } = this.getState();
      this.set({ said, unsaved: unsaved === "less" ? undefined : unsaved });
    };
    const flight = this.fly(
      this.send(shows, rev, false, current).then(settled, (e: unknown) => {
        // Refused: somebody chose since, and that shows even less.
        const now = refusal(e);
        const { next, unsaved } = this.getState();
        if (now) settled(now);
        // A newer choice says itself how it went.
        else if (current() && !next) this.set({ unsaved: unsaved ?? "less" });
      }),
    );
    return flight;
  }

  private keep(k: Kept | undefined) {
    const text = k ? JSON.stringify(k) : null;
    write(KEPT, null); // makes room for the next
    write(KEPT, text);
    this.unwritten = read(KEPT) === text ? undefined : k;
    void this.mark();
  }

  /** Brings the mark for the service worker in line with what is kept, one after the other. */
  private mark(): Promise<unknown> {
    const work = async () => {
      if (!this.kept() && (await caches.has(MARK))) await caches.delete(MARK);
      // Asked again: another tab may have kept a choice meanwhile. Without room the saved copy of the app goes.
      if (this.kept()) await caches.open(MARK).catch(() => caches.delete(SHELL).then(() => caches.open(MARK)));
    };
    return (this.marking = this.marking.then(work).catch(() => undefined));
  }
}

/** Whether a choice to show more isn't saved yet: it waits for an earlier one, or its own request has no answer. */
export const savesMore = ({ next, trying }: State): boolean => !!(next ?? trying);

const all = new WeakMap<Client, ShowsSending>();

export function showsSending(client: Client): ShowsSending {
  const sending = all.get(client) ?? new ShowsSending(client);
  all.set(client, sending);
  return sending;
}

/** How long after a failure what is kept goes out again: twice as long each time. */
const [FIRST_WAIT, LONGEST_WAIT] = [5_000, 300_000];

/**
 * Sends what is kept when the app opens, comes back or has a connection again, and by itself after a while. Returns how
 * to stop.
 */
export function sendKeptShows(client: Client): () => void {
  const sending = showsSending(client);
  let wait = FIRST_WAIT;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const send = () => void sending.resend();
  const later = () => {
    clearTimeout(timer);
    if (!sending.kept()) wait = FIRST_WAIT;
    else if (!sending.getState().busy) {
      timer = setTimeout(send, wait);
      wait = Math.min(2 * wait, LONGEST_WAIT);
    }
  };
  const unsubscribe = sending.subscribe(later);
  send();
  window.addEventListener("online", send);
  window.addEventListener("focus", send);
  return () => {
    clearTimeout(timer);
    unsubscribe();
    window.removeEventListener("online", send);
    window.removeEventListener("focus", send);
  };
}
