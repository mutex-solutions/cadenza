// Sends what notifications show, as chosen in this browser. A choice goes out at once, and the request outlasts the page.
// One to show less is kept here until the server confirms it, and until then this browser's notifications say nothing of
// what they are about (public/sw.js). One to show more stays only in this page. Each goes with the number of
// the choice it was made on, so the server refuses to show more when somebody chose since, in whatever order they arrive.
import { showsMore, showsNow, type Shows } from "@cadenza/app-state";
import { ApiError, type Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { accountOf, read, write } from "./kept.ts";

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
  busy?: boolean;
  /** What didn't get through: the last choice to show more, or the one to show less that is kept. */
  unsaved?: "more" | "less";
}

function parse(text: string | null): Kept | undefined {
  try {
    return (JSON.parse(text ?? "null") as Kept | null) ?? undefined;
  } catch {
    return undefined;
  }
}

/** The settings as they are, when the server refused a choice as too late. */
const refusal = (e: unknown) => (e instanceof ApiError ? e.notifications : undefined);

/** Leaving can cut off the first answer. Don't undo the same choice we just handed to the browser. */
const shouldUndo = (e: unknown, handedOff: boolean) =>
  e instanceof ApiError && !e.neverSent && ((!handedOff && e.status === 0) || e.status >= 500);

export class ShowsSending {
  private state: State = {};
  private readonly heard = new Set<() => void>();
  /** Goes up with each choice: only the last one says how it went. */
  private turn = 0;
  /** Only a confirmed choice can give the next click a new number. Refusals return none. */
  private flight?: Promise<NotificationSettings | void>;
  private marking: Promise<unknown> = Promise.resolve();
  /** What the browser had no room to keep. */
  private unwritten?: Kept;

  constructor(private readonly client: Client) {}

  readonly getState = () => this.state;
  readonly subscribe = (f: () => void) => {
    this.heard.add(f);
    return () => void this.heard.delete(f);
  };

  /** What this browser holds to until the server confirms it. */
  kept(): Kept | undefined {
    const k = this.unwritten ?? parse(read(KEPT));
    return k?.account === accountOf(this.client) ? k : undefined;
  }

  /** The newer of what the page read and what a choice was answered. */
  newest(server: NotificationSettings): NotificationSettings {
    const { said } = this.state;
    return said && (said.shows_rev ?? 0) > (server.shows_rev ?? 0) ? said : server;
  }

  /** Sends a choice made on what the server said last. True once the server has it and nothing else was chosen since. */
  async choose(server: NotificationSettings, shows: Shows): Promise<boolean> {
    const turn = ++this.turn;
    const more = showsMore(shows, this.state.trying ?? this.kept()?.shows ?? showsNow(server));
    this.set({ trying: undefined, unsaved: undefined });
    if (!more) await this.less(shows, server.shows_rev);
    else {
      // Only step past our own choice, never one made elsewhere while the page was behind.
      let confirmed = this.flight && (await this.flight);
      if (turn === this.turn && this.kept()) confirmed = await this.resend();
      const base = confirmed && confirmed.shows_rev === (server.shows_rev ?? 0) + 1 ? confirmed : server;
      if (turn !== this.turn) return false;
      if (this.kept()) this.set({ unsaved: "more" });
      else await this.fly(this.more(base, shows, turn));
    }
    return turn === this.turn && !this.state.unsaved;
  }

  /** Sends again what is kept, unless something is on its way. */
  async resend(): Promise<NotificationSettings | void> {
    write("cadenza.notify-more", null); // Discard any choice left by an earlier version.
    const k = this.kept();
    if (this.flight) return this.flight;
    if (k) return this.less(k.shows, k.rev);
    await this.mark();
  }

  /** Somebody else uses this browser now. */
  forget(): void {
    this.turn++;
    this.state = {};
    this.keep(undefined);
  }

  private set(change: State) {
    this.state = { ...this.state, ...change, said: change.said ? this.newest(change.said) : this.state.said };
    this.heard.forEach((f) => f());
  }

  private fly(work: Promise<NotificationSettings | void>) {
    const flight = work.finally(() => {
      if (this.flight !== flight) return;
      this.flight = undefined;
      this.set({ busy: false });
    });
    this.flight = flight;
    this.set({ busy: true });
    return flight;
  }

  private send(shows: Shows, rev: number | undefined, noWait: boolean) {
    return this.client.call("notification-settings-change", { body: { shows, shows_rev: rev }, keepalive: true, noWait });
  }

  private async more(server: NotificationSettings, shows: Shows, turn: number) {
    const account = accountOf(this.client);
    // Navigation can interrupt even a keepalive request. Hand off the same request once, only while leaving.
    let handedOff = false;
    const leaving = () => {
      if (turn !== this.turn || account !== accountOf(this.client) || this.kept()) return;
      handedOff = true;
      void this.send(shows, server.shows_rev, true).then(
        (said) => this.set({ said }),
        (e: unknown) => this.set({ said: refusal(e) }),
      );
    };
    window.addEventListener("pagehide", leaving, { once: true });
    this.set({ trying: shows });
    let confirmed: NotificationSettings | undefined;
    try {
      confirmed = await this.send(shows, server.shows_rev, true);
      this.set({ said: confirmed });
    } catch (e) {
      if (turn !== this.turn) return;
      this.set({ unsaved: "more", said: refusal(e), trying: undefined });
      // A newer answer already makes this request too late. Otherwise undo only an increase.
      const before = showsNow(server);
      if (shouldUndo(e, handedOff) && this.newest(server) === server && showsMore(shows, before)) await this.less(before, server.shows_rev);
    } finally {
      window.removeEventListener("pagehide", leaving);
    }
    if (turn === this.turn) this.set({ trying: undefined });
    return confirmed;
  }

  private less(shows: Shows, rev = 0) {
    const k = { account: accountOf(this.client), shows, rev };
    this.keep(k);
    const settled = (said: NotificationSettings) => {
      if (JSON.stringify(this.kept()) === JSON.stringify(k)) this.keep(undefined);
      this.set({ said, unsaved: this.state.unsaved === "less" ? undefined : this.state.unsaved });
      return said;
    };
    return this.fly(
      this.send(shows, rev, false).then(settled, (e: unknown) => {
        // Refused: somebody chose since, and that shows even less.
        const now = refusal(e);
        if (now) settled(now);
        else this.set({ unsaved: this.state.unsaved ?? "less" });
      }),
    );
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

const all = new WeakMap<Client, ShowsSending>();

export function showsSending(client: Client): ShowsSending {
  const sending = all.get(client) ?? new ShowsSending(client);
  all.set(client, sending);
  return sending;
}

/** Sends what is kept when the app opens, comes back or has a connection again. Returns how to stop. */
export function sendKeptShows(client: Client): () => void {
  const send = () => void showsSending(client).resend();
  send();
  window.addEventListener("online", send);
  window.addEventListener("focus", send);
  return () => {
    window.removeEventListener("online", send);
    window.removeEventListener("focus", send);
  };
}
