/**
 * iOS moves one screen at a time. A sheet that opens while another still slides in or out is dropped, and when that other
 * one is taken away in the same moment it stays: empty, invisible and over the whole app. React Native hears of neither.
 * So every sheet and every screen of the system takes its turn here, and nothing starts to move before what moved last is
 * still.
 */

/** @internal How long iOS may take to say that a sheet opened or went, in ms; then it was dropped. */
export const LOST_MS = 2500;
/** @internal A sheet that leaves React's tree while open says no more, nor does a screen of the system: iOS needs about 500 ms. */
export const SLIDE_MS = 600;
/** How often a dropped sheet is opened again. */
const TRIES = 2;

interface Sheet {
  /** The sheet it is drawn in. */
  above?: Turn;
  /** Tells iOS to show or to hide it. */
  show: (open: boolean) => void;
  /** iOS never said that it went: its view is taken away, for it may lie over the app. */
  lost: () => void;
  /** It never came, however often it was opened. */
  gaveUp: () => void;
}

type Phase = "away" | "opening" | "open" | "closing";

export interface Turn {
  readonly sheet: Sheet;
  want: (open: boolean) => void;
  /** iOS says that it is there. */
  shown: () => void;
  /** iOS says that it has gone. */
  gone: () => void;
  /** It leaves React's tree. */
  leave: () => void;
}

interface Entry extends Turn {
  wanted: boolean;
  phase: Phase;
  tries: number;
  timer?: ReturnType<typeof setTimeout>;
}

/** @internal Exported for its tests: the app has one, modalTurns. */
export class ModalTurns {
  private readonly sheets: Entry[] = [];
  /** What moves without saying when it is done. */
  private sliding = 0;
  /** Screens of the system that are open. */
  private screens = 0;
  private screenTimer?: ReturnType<typeof setTimeout>;
  private readonly waiting: (() => void)[] = [];

  /** A sheet's place in the turns. It counts from when it is first wanted until it leaves. */
  join(sheet: Sheet): Turn {
    const e: Entry = {
      sheet,
      wanted: false,
      phase: "away",
      tries: 0,
      want: (open) => {
        e.wanted = open;
        if (!this.sheets.includes(e)) {
          if (!open) return;
          this.sheets.push(e);
        }
        // React may tell of the sheet that opens before the one that closes: both count first.
        queueMicrotask(() => this.next());
      },
      shown: () => e.phase === "opening" && this.settle(e, "open"),
      gone: () => e.phase === "closing" && this.settle(e, "away"),
      leave: () => this.leave(e),
    };
    return e;
  }

  /** Opens a screen of the system, such as its files or its share sheet, once nothing moves; no sheet moves while it is open. */
  async system<T>(open: () => Promise<T>): Promise<T> {
    // What was pressed may close its sheet only after this call.
    await new Promise((r) => setTimeout(r, 0));
    await new Promise<void>((go) => {
      this.waiting.push(go);
      this.next();
    });
    this.screens++;
    try {
      return await open();
    } finally {
      this.slide();
      this.endScreens(Math.max(0, this.screens - 1));
    }
  }

  private above(e: Entry): Entry | undefined {
    return this.sheets.find((x) => x === e.sheet.above);
  }

  /** A sheet goes with the one it is drawn in. */
  private wants(e: Entry): boolean {
    const above = this.above(e);
    return e.wanted && (!above || this.wants(above));
  }

  private slide() {
    this.sliding++;
    setTimeout(() => {
      this.sliding--;
      this.next();
    }, SLIDE_MS);
  }

  private move(e: Entry, phase: "opening" | "closing") {
    e.phase = phase;
    e.timer = setTimeout(() => (phase === "opening" ? this.dropped(e) : this.settle(e, "away", true)), LOST_MS);
    e.sheet.show(phase === "opening");
  }

  private settle(e: Entry, phase: "away" | "open", lost = false) {
    clearTimeout(e.timer);
    e.phase = phase;
    if (lost) e.sheet.lost();
    if (phase === "open") e.tries = 0;
    this.next();
  }

  private dropped(e: Entry) {
    if (++e.tries >= TRIES) {
      e.tries = 0;
      e.wanted = false;
      e.sheet.gaveUp();
    }
    this.move(e, "closing");
  }

  private leave(e: Entry) {
    clearTimeout(e.timer);
    if (this.sheets.includes(e)) this.sheets.splice(this.sheets.indexOf(e), 1);
    if (e.phase !== "away") this.slide();
    e.phase = "away";
    this.next();
  }

  private endScreens(left: number) {
    clearTimeout(this.screenTimer);
    this.screenTimer = undefined;
    this.screens = left;
    this.next();
  }

  private next() {
    const { sheets } = this;
    if (this.sliding || sheets.some((e) => e.phase === "opening" || e.phase === "closing")) return;
    const holds = (e: Entry) => sheets.some((x) => this.above(x) === e && x.phase !== "away");
    const closes = sheets.find((e) => e.phase === "open" && !this.wants(e) && !holds(e));
    const e = closes ?? sheets.find((x) => x.phase === "away" && this.wants(x) && (this.above(x)?.phase ?? "open") === "open");
    if (this.screens) {
      // A screen of the system may never say that it closed: whoever asks for a sheet then doesn't wait for ever.
      if (e) this.screenTimer ??= setTimeout(() => this.endScreens(0), LOST_MS);
    } else if (e) this.move(e, closes ? "closing" : "opening");
    else this.waiting.splice(0).forEach((go) => go());
  }
}

export const modalTurns = new ModalTurns();
