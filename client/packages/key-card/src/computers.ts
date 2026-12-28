/** The computers with a helper, for both apps: which buttons each has, and the only calls that allow, block or remove one. */
import { ApiError, PlainError } from "@cadenza/app-transport";
import type { Admin, Approve, KeyEndpointTypes, KeyHelperRow, KeyStateWarned } from "@cadenza/app-transport/keysApi";
import { strongest } from "./strongest.ts";
import type { CheckedPair, KeyPair, KeyTools, Pin } from "./types.ts";

/** One computer as this device knows it. */
export interface Computer {
  /** This device's own sign-in, which the statement was checked against. */
  account: string;
  row: KeyHelperRow;
  /** Who its helper says it is; missing when that doesn't check, and why says so. */
  pair?: KeyPair;
  why?: Extract<CheckedPair, { ok: false }>["why"];
  /** What this device keeps of it, also of a helper it had before. */
  pin?: Pin;
  /** The person compared the words of this very helper on this device. */
  fits: boolean;
  /** As the person called it; until then as the server does. */
  name: string;
  warn: Admin;
}

export type ComputerButton = "compare" | "allow" | "allowAgain" | "block" | "remove";

/**
 * The buttons of one computer; none for one that isn't listed. A statement that doesn't check has no words to compare and
 * no helper to block: all it leaves is Remove.
 */
export function computerButtons({ row, pair, fits }: Pick<Computer, "row" | "pair" | "fits">): ComputerButton[] {
  if (!["pending", "approved", "blocked"].includes(row.state)) return [];
  if (!pair) return ["remove"];
  if (row.state === "blocked") return ["allowAgain", "remove"];
  if (row.state === "approved") return fits ? ["block", "remove"] : ["compare", "block", "remove"];
  return [fits ? "allow" : "compare", "remove"];
}

/** What a button says; most name the computer. */
export function buttonWord(
  words: Record<ComputerButton, string | ((computer: string) => string)>,
  button: ComputerButton,
  computer: string,
) {
  const word = words[button];
  return typeof word === "string" ? word : word(computer);
}

/** The same helper, for the same server and user. Its name and its warning may differ. */
export const samePin = (a: Pick<Pin, "pub" | "server" | "user">, b: Pick<Pin, "pub" | "server" | "user">): boolean =>
  a.pub.length === b.pub.length && a.pub.every((byte, i) => byte === b.pub[i]) && a.server === b.server && a.user === b.user;

/** Letters that don't show or change how the rest shows, as in what an agent says of itself (keywire's limits.go). */
const UNSEEN = [
  [0, 0x1f],
  [0x7f, 0x9f],
  [0xad, 0xad],
  [0x61c, 0x61c],
  [0x180e, 0x180e],
  [0x200b, 0x200f],
  [0x2028, 0x202e],
  [0x2060, 0x206f],
  [0xd800, 0xf8ff],
  [0xfeff, 0xfeff],
  [0xfff9, 0xfffb],
  [0xe0000, 0x10ffff],
] as const;

const NAME_LETTERS = 60;

/** A computer's name as it may stand on a screen that asks for trust: a server or an agent may have made it up. */
export function computerName(name: string): string {
  const seen = Array.from(name).filter((letter) => {
    const code = letter.codePointAt(0) ?? 0;
    return !UNSEEN.some(([from, to]) => code >= from && code <= to);
  });
  const plain = seen.join("").trim().replace(/\s+/g, " ");
  return Array.from(plain).slice(0, NAME_LETTERS).join("").trim();
}

/** Checks what the server says of one computer against what this device keeps. */
async function readComputer({ crypto, pins, store }: KeyTools, account: string, row: KeyHelperRow): Promise<Computer> {
  const mine = { account, machine: row.machine };
  const checked = crypto.checkPair(row.statement, row.sig, mine);
  const pin = await pins.readPin(store, mine);
  const pair = checked.ok ? checked.pair : undefined;
  const fits = !!pair && !!pin && samePin({ ...pair, pub: pair.public }, pin);
  return {
    account,
    row,
    pair,
    why: checked.ok ? undefined : checked.why,
    pin,
    fits,
    name: pin?.name ?? (computerName(row.name) || row.machine),
    warn: strongest(row.warned, fits && pin ? pin.warn : "no"),
  };
}

/** The calls about computers, and the account this device is signed in to. */
export interface ComputerCalls {
  account(): Promise<string>;
  list(): Promise<KeyHelperRow[]>;
  approve(machine: string, body: Approve): Promise<KeyStateWarned>;
  block(machine: string, helper: string): Promise<unknown>;
  remove(machine: string): Promise<unknown>;
}

type Call<Name extends keyof KeyEndpointTypes, Options extends object[]> = (
  name: Name,
  ...options: Options
) => Promise<KeyEndpointTypes[Name]["output"]>;
interface At {
  params: { machine: string };
}

/** Those calls, through an app's way to call about keys (keyCalls of app-state). */
export function callsOf(
  account: () => Promise<string>,
  call: Call<"key-helpers", []> &
    Call<"key-helper-approve", [At & { body: Approve }]> &
    Call<"key-helper-block", [At & { body: { helper: string } }]> &
    Call<"key-helper-remove", [At]>,
): ComputerCalls {
  return {
    account,
    list: async () => (await call("key-helpers")).helpers,
    approve: (machine, body) => call("key-helper-approve", { params: { machine }, body }),
    block: (machine, helper) => call("key-helper-block", { params: { machine }, body: { helper } }),
    remove: (machine) => call("key-helper-remove", { params: { machine } }),
  };
}

export interface ComputersState {
  /** Undefined until the server answered. */
  computers?: readonly Computer[];
  /** The computer that is open in the list. */
  open?: string;
  /** The computer whose words are on show, as it was when they were opened: what the person compares is what is kept. */
  comparing?: { computer: Computer; words: string[] };
  busy: boolean;
  error?: unknown;
}

/** The list of computers. Every approval carries the round of the row the person acted on, and none is sent twice by itself. */
export class Computers {
  private state: ComputersState = { busy: false };
  private readonly listeners = new Set<() => void>();
  /** Counts what makes an older list stale. */
  private turn = 0;
  /** Counts what ends the wait of a computer that was opened: another one, closing it, leaving the screen. */
  private opened = 0;
  private running: Promise<void> = Promise.resolve();

  constructor(
    private readonly tools: KeyTools,
    private readonly server: ComputerCalls,
  ) {}

  readonly subscribe = (tell: () => void): (() => void) => {
    this.listeners.add(tell);
    return () => this.listeners.delete(tell);
  };
  readonly getState = (): ComputersState => this.state;

  private set(change: Partial<ComputersState>): void {
    this.state = { ...this.state, ...change };
    for (const tell of this.listeners) tell();
  }

  /** Reads the list and opens it at one computer. Returns how to stop. */
  start(machine?: string): () => void {
    let on = true;
    void this.load().then(() => (on && machine ? this.open(machine) : undefined));
    return () => {
      on = false;
      this.turn += 1;
      this.opened += 1;
    };
  }

  readonly load = async (): Promise<void> => {
    const turn = ++this.turn;
    try {
      const [account, rows] = await Promise.all([this.server.account(), this.server.list()]);
      const all = await Promise.all(rows.map((row) => readComputer(this.tools, account, row)));
      if (turn === this.turn) this.set({ computers: all.filter((c) => computerButtons(c).length > 0), error: undefined });
    } catch (error) {
      if (turn === this.turn) this.set({ error });
    }
  };

  readonly toggle = async (machine: string): Promise<void> => {
    if (this.state.open !== machine) return this.open(machine);
    this.opened += 1;
    this.set({ open: undefined });
  };

  /**
   * Opens a computer. One that is allowed already is allowed once more: this sign-in gets its pushes then. That waits for
   * a call that still runs, goes by the row as it is afterwards, and leaves what that call said on the screen.
   */
  private async open(machine: string): Promise<void> {
    const find = () => this.state.computers?.find((one) => one.row.machine === machine);
    if (!find() || this.state.open === machine) return;
    const mine = ++this.opened;
    this.set({ open: machine });
    let said: unknown;
    while (this.state.busy) {
      await this.running;
      said = this.state.error;
    }
    const c = find();
    if (mine === this.opened && c?.fits && c.row.state === "approved") await this.act(() => this.approve(c), said);
  }

  /** A button of a computer, as the screen shows it. Remove is asked about before. */
  readonly press = async (button: ComputerButton, c: Computer): Promise<void> => {
    if (!computerButtons(c).includes(button)) return;
    const { machine } = c.row;
    await this.act(async () => {
      if (button === "remove") {
        await this.server.remove(machine);
        this.set({
          computers: this.state.computers?.filter((one) => one.row.machine !== machine),
          open: this.state.open === machine ? undefined : this.state.open,
        });
      } else if (!c.pair) return;
      else if (button === "block") {
        await this.server.block(machine, c.pair.helper);
        await this.load(); // blocking counts the row's round up
      } else if (c.fits) await this.approve(c);
      else this.set({ comparing: { computer: c, words: this.tools.pins.words(c.pair) } });
    });
  };

  readonly stopComparing = (): void => {
    if (!this.state.busy) this.set({ comparing: undefined, error: undefined });
  };

  /** The person says that the words are the same. oneLogin: they had to read them where an agent runs too. */
  readonly same = async (typed: string, oneLogin: boolean): Promise<void> => {
    const { computer: c, words } = this.state.comparing ?? {};
    if (!c?.pair || words?.length !== 8 || !words.every(Boolean)) return;
    const { account, row, pair } = c;
    await this.act(async () => {
      const name = computerName(typed);
      if (!name) throw new PlainError(pairingWords.nameFirst);
      const warn = strongest(row.warned, oneLogin ? "unknown" : "no");
      const { pins, store } = this.tools;
      const mine = { account, machine: row.machine };
      const pin = await pins.savePin(store, mine, { pub: pair.public, server: pair.server, name, user: pair.user, warn }, "compared");
      if (!pin) throw new Error("a comparison keeps a pin");
      const compared: Computer = { ...c, pin, fits: true, name, warn: strongest(row.warned, pin.warn) };
      this.replace(compared);
      await this.approve(compared);
      this.set({ comparing: undefined });
    });
  };

  private replace(c: Computer): void {
    this.set({ computers: this.state.computers?.map((one) => (one.row.machine === c.row.machine ? c : one)) });
  }

  /** Only a computer that is blocked on the row the person saw is asked to be unblocked. */
  private async approve(c: Computer): Promise<void> {
    if (!c.pair || !c.pin || !c.fits) return;
    const body: Approve = { helper: c.pair.helper, round: c.row.round, warn: c.pin.warn };
    if (c.row.state === "blocked") body.unblock = true;
    const { state, warned } = await this.server.approve(c.row.machine, body);
    this.replace({ ...c, row: { ...c.row, state, warned }, warn: strongest(c.warn, warned) });
  }

  /** One action at a time. After a conflict the list is read again and the person decides anew. */
  private async act(work: () => Promise<void>, said?: unknown): Promise<void> {
    if (this.state.busy) return;
    this.running = this.run(work, said);
    await this.running;
  }

  private async run(work: () => Promise<void>, said: unknown): Promise<void> {
    this.turn += 1;
    this.set({ busy: true, error: said });
    try {
      await work();
    } catch (error) {
      if (error instanceof ApiError && (error.kind === "conflict" || error.kind === "not_found")) {
        await this.load();
        this.set({ comparing: undefined });
      }
      this.set({ error });
    } finally {
      this.set({ busy: false });
    }
  }
}

/** Sentences the shared words about keys don't have yet. They belong there. */
export const pairingWords = {
  command: "cadenza-keyhelper words",
  where: (computer: string) =>
    `On ${computer}, run this in a login where no agent runs: at its login screen, or over SSH from another device. Don't use su, sudo or ssh in the agent's account: an agent can change what they show.`,
  belongs: (user: string, server: string) => `This helper serves the user ${user} at ${server}.`,
  compare: "Compare all eight words. If one is different, don't allow this computer: remove it.",
  oneLogin: "I read the words where an agent runs too",
  oneLoginHint: "Choose this when the computer has no other login. Cadenza then warns you on every request.",
  newHelper: (computer: string) => `${computer} has a new helper. Compare its words before you allow it.`,
  update: "Update Cadenza to use this computer.",
  unchecked: "Cadenza could not check this computer's helper. Remove it, then pair it again.",
  none: "No computer has a key helper yet. Install it on one, then run cadenza key pair there.",
  removing: "Its open requests end. It can ask again only after you pair it again.",
  nameFirst: "Type a name first.",
  again: "Try again",
  cancel: "Cancel",
} as const;
