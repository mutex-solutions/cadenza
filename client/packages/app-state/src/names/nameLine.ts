/**
 * The line before a first send, accept or allow: "They will see you as @mai.tran Change". The button under it makes
 * that name live, so a press before the line was there sends nothing: nobody goes out under a name they have not seen.
 * Every send says the name it goes out under. When it can't be read nothing is sent, and the send says why.
 */
import { ApiError, type Client } from "@cadenza/app-transport";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { keptName, knowsNames, letterProblem, nameRefusal, NO_REFUSAL, typedName, type NameRefusal } from "./names.ts";

export interface NameLineState extends NameRefusal {
  /** The name the line shows; "" when there is no line. */
  readonly name: string;
  /** The server it is for, when the answer says so. */
  readonly server: string;
  /** Change was pressed: the line is a field. */
  readonly open: boolean;
  readonly typed: string;
  /** Why the last press sent nothing, when the line only came or changed with it. */
  readonly look: string;
  /** A send is on its way: what is typed now would not go with it. */
  readonly busy: boolean;
  /** Whom the people field offers here: "everybody", "known", or "" when this server has no such list. */
  readonly field: string;
  /** The name kept for you was made up, like "reader.8339": the field is open and empty, and you choose one first. */
  readonly asks: boolean;
}

type Caller = Pick<Client, "call">;

/** Every line on the screen, by the server it asks: a name that goes live through one is gone from the others. */
const shown = new WeakMap<Caller, Set<NameLine>>();
/** One read of your settings on its way per server: ten requests with a line each ask once. */
const reading = new WeakMap<Caller, Promise<PeopleSettings>>();

function readPeople(client: Caller): Promise<PeopleSettings> {
  const now = reading.get(client) ?? client.call("people").finally(() => reading.delete(client));
  reading.set(client, now);
  return now;
}

/** What a server says of you: a kept name, a live one, or neither (Local, or before v0.3.8). */
interface Own {
  kept: string;
  live: string;
  server: string;
  field: string;
  madeUp?: boolean;
}

const NO_LINE: NameLineState = {
  ...NO_REFUSAL,
  name: "",
  server: "",
  open: false,
  typed: "",
  look: "",
  busy: false,
  field: "",
  asks: false,
};
const LOOK = "Check the name others will see, then press again.";
const CHOOSE = "Choose your @name, then press again.";
/** What the server says a kept name was made from when it knew nothing of you, as on a home server that became Public. */
const MADE_UP = "nothing";

export class NameLine {
  private state: NameLineState = NO_LINE;
  private readonly listeners = new Set<() => void>();
  private own: Own | undefined;
  /** Why the last read gave nothing. */
  private failed: unknown;
  private host = "";
  private reading: Promise<void> | undefined;

  constructor(private readonly client: Caller) {}

  getState = (): NameLineState => this.state;

  subscribe = (fn: () => void): (() => void) => {
    const all = shown.get(this.client) ?? new Set();
    shown.set(this.client, all.add(this));
    this.listeners.add(fn);
    return () => {
      this.listeners.delete(fn);
      if (!this.listeners.size) all.delete(this);
    };
  };

  private set(change: Partial<NameLineState>): void {
    this.state = { ...this.state, ...change };
    for (const fn of this.listeners) fn();
  }

  /** Reads who you are here, or on the source with this id. Again when another source is chosen. Never fails. */
  load(host = ""): Promise<void> {
    if (host !== this.host) {
      this.own = undefined;
      this.set(NO_LINE);
    }
    this.host = host;
    this.failed = undefined;
    const mine: Promise<void> = this.ask(host).then(
      (own) => {
        if (this.reading === mine) this.show(own);
      },
      (e: unknown) => {
        if (this.reading !== mine) return;
        // A server from before @names can't say; a send there is as it was.
        if (e instanceof ApiError && e.status === 404) this.show({ kept: "", live: "", server: "", field: "" });
        else this.failed = e;
      },
    );
    this.reading = mine;
    return mine;
  }

  private async ask(host: string): Promise<Own> {
    if (host) {
      const h = await this.client.call("share-host-handle", { params: { id: host } });
      return { kept: keptName(h), live: h.handle ?? "", server: h.server, field: "", madeUp: h.suggested_from === MADE_UP };
    }
    const p = await readPeople(this.client);
    if (!knowsNames(p)) return { kept: "", live: "", server: "", field: "" };
    return { kept: keptName(p), live: p.handle, server: "", field: p.people_field ?? "", madeUp: p.suggested_from === MADE_UP };
  }

  private show(own: Own): void {
    this.own = own;
    // What is being typed stays while the line is still there.
    const asks = !!own.kept && !!own.madeUp;
    if (asks && !this.state.open) this.set({ ...NO_REFUSAL, open: true, typed: "" });
    this.set(
      own.kept ? { name: own.kept, server: own.server, field: own.field, asks } : { ...NO_LINE, look: this.state.look, field: own.field },
    );
  }

  change(): void {
    this.set({ ...NO_REFUSAL, open: true, typed: this.state.name, look: "" });
  }

  type(text: string): void {
    this.set({ ...NO_REFUSAL, typed: text, look: "" });
  }

  /** A press on one of the offered names. */
  pick(name: string): void {
    this.type(name);
  }

  /**
   * What the send says about your name, asked at the press. Undefined: send nothing now, the line has something to say.
   * Throws when the name can't be read: the server would take a send without one for an older app's.
   */
  async ready(): Promise<{ as?: string } | undefined> {
    if (!this.own) {
      const pending = this.reading ?? this.load(this.host);
      await pending;
      // The first read failed: once more, for the name must be seen before it goes out.
      if (!this.own && pending === this.reading) await this.load(this.host);
      if (!this.own) throw this.failed;
      if (this.state.name) return void this.set({ look: this.state.asks ? CHOOSE : LOOK });
    }
    if (this.state.open) {
      if (this.state.asks && !typedName(this.state.typed)) return void this.set({ look: CHOOSE });
      const wrong = letterProblem(this.state.typed);
      if (wrong) return void this.set(wrong);
    }
    const as = this.state.open ? typedName(this.state.typed) : this.state.name || (this.own?.live ?? "");
    this.set({ ...NO_REFUSAL, look: "" });
    // A live name goes along too: when an admin took it away meanwhile, the server refuses and the next one is shown.
    return as ? { as } : {};
  }

  /**
   * Whether a send through `host` as `as` was refused for the name. Then nothing went out, and the line says why and what
   * is yours now. A line that shows another source by then has nothing to say about it.
   */
  async refused(e: unknown, host: string, as: string): Promise<boolean> {
    if (!(e instanceof ApiError) || (e.reason !== "handle_not_free" && e.reason !== "handle_changed")) return false;
    if (host !== this.host) return false;
    this.own = undefined;
    await this.load(host);
    if (host !== this.host) return false;
    const live = (this.own as Own | undefined)?.live;
    if (!this.own || live)
      this.set({ ...NO_LINE, field: this.state.field, look: live ? `You're @${live} here now. Press again.` : "Press again." });
    else if (e.reason === "handle_changed")
      this.set({ ...NO_REFUSAL, open: this.state.asks, typed: "", look: `@${as} is not yours any more. ${LOOK}` });
    else this.set({ ...nameRefusal(e, as), open: true, typed: as });
    return true;
  }

  /** It went out through `host`: the name is live there, and every line about it on this screen has done its work. */
  sent(host: string, as: string): void {
    for (const line of new Set([this, ...(shown.get(this.client) ?? [])])) if (line.host === host) line.live(as);
  }

  private live(name: string): void {
    if (this.own) this.own = { ...this.own, kept: "", live: name || this.own.live };
    this.set({ ...NO_LINE, field: this.state.field });
  }

  /** As ready, for a send through `host`, and locks the line until end. Undefined too when it shows another source by then. */
  async begin(host: string): Promise<{ as?: string } | undefined> {
    const as = await this.ready();
    // Another source was chosen meanwhile: the name is that one's, and the send is for this one.
    if (!as || host !== this.host) return undefined;
    this.set({ busy: true });
    return as;
  }

  end(): void {
    this.set({ busy: false });
  }

  /** Sends under the name the line shows. Undefined: nothing went out, and the line says why. Other errors are thrown. */
  async go<T>(send: (as: { as?: string }) => Promise<T>): Promise<{ out: T } | undefined> {
    const host = this.host;
    const as = await this.begin(host);
    if (!as) return undefined;
    try {
      const out = await send(as);
      this.sent(host, as.as ?? "");
      return { out };
    } catch (e) {
      if (await this.refused(e, host, as.as ?? "")) return undefined;
      throw e;
    } finally {
      this.end();
    }
  }
}
