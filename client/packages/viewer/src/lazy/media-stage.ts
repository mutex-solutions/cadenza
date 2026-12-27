/** Where an opened picture lies, how large it is, and what fingers, mouse and wheel do to it. */

interface Point {
  x: number;
  y: number;
}
/** Fractions of the picture's size. */
export interface Area extends Point {
  w?: number;
  h?: number;
}

export interface StageEvents {
  /** The picture moved or changed its size. */
  moved(): void;
  /** Swiped to the next picture (1) or the one before (-1). */
  turn(by: 1 | -1): void;
  /** Swiped down, or pressed beside the picture. */
  leave(): void;
  /** While a spot is asked for: the spot so far, and whether the finger has left. */
  mark(area: Area, done: boolean): void;
}

/** How far a finger may shake and still tap. */
const TAP_PX = 8;
const DOUBLE_TAP_MS = 300;
/** A swipe counts when it went this far, or was this fast (pixels a millisecond). */
const FAR_PX = 80;
const FAST = 0.3;
/** Sideways wins over down for anything flatter than about 55 degrees: thumbs swipe in a slant. */
const SLANT = 0.7;
/** The bottom of a video, where its player's own bar is. */
const PLAYER_BAR_PX = 80;
const MAX_SCALE = 4;

const clamp = (n: number, min: number, max: number) => Math.min(max, Math.max(min, n));
const between = (a: Point, b: Point) => ({ x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 });
const apart = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y);

/** One finger's way so far. `last` holds the newest moves, for its speed. */
interface Way {
  start: Point;
  last: (Point & { t: number })[];
  how: "" | "pan" | "turn" | "leave" | "mark" | "none";
}

export class Stage {
  /** Set while a tap means a spot. */
  marking = false;
  private readonly el: HTMLElement;
  private readonly on: StageEvents;
  private readonly calm: boolean;
  /** What lies on the stage; a video keeps the size its style gives it. */
  private plate: HTMLElement | undefined;
  private video = false;
  private size = { w: 0, h: 0 };
  private room = { w: 0, h: 0, centerY: 0 };
  private scale = 1;
  private at: Point = { x: 0, y: 0 };
  /** Whether it still lies as it was opened, or as "whole picture" put it: then it follows the screen's size. */
  private rest: "open" | "whole" | "" = "open";
  private readonly fingers = new Map<number, Point>();
  private way: Way | undefined;
  private tapped: (Point & { t: number }) | undefined;
  private dragged = false;
  /** Whether the press began on the picture. Later events don't tell: the stage holds the pointer, so they are its own. */
  private onPicture = false;
  private rolling = 0;
  /** The finger that just left has said a spot. */
  private said = false;

  constructor(el: HTMLElement, on: StageEvents, calm: boolean) {
    this.el = el;
    this.on = on;
    this.calm = calm;
    el.addEventListener("pointerdown", (e) => this.down(e));
    el.addEventListener("pointermove", (e) => this.move(e));
    el.addEventListener("pointerup", (e) => this.up(e));
    el.addEventListener("pointercancel", (e) => this.cancel(e));
    el.addEventListener("click", (e) => this.click(e));
    // Else the browser takes a swipe for a throw of its own, and the next tap only stops that. A video's bar is dragged.
    el.addEventListener("touchmove", (e) => e.cancelable && !this.video && e.preventDefault(), { passive: false });
    // The window for the words is there already: this tap's click would land beside it, and close it.
    el.addEventListener("touchend", (e) => this.said && e.preventDefault());
  }

  /** Lays a picture of w by h, or a video, on the stage. */
  show(plate: HTMLElement, size: { w: number; h: number }, video = false): void {
    this.stop();
    this.plate = plate;
    this.size = size;
    this.video = video;
    this.rest = "open";
    this.measure();
  }

  /** The picture said how large it really is, or the screen changed. */
  measure(size = this.size): void {
    this.size = size;
    const r = this.el.getBoundingClientRect();
    // Center in the window when there is room below the controls, not halfway down the remaining space.
    const box = this.el.parentElement?.getBoundingClientRect();
    const centerY = box?.height ? box.top + box.height / 2 - r.top : r.height / 2;
    this.room = { w: r.width, h: r.height, centerY };
    if (!this.known()) return;
    if (this.rest) this.lie(this.rest);
    else this.zoom(this.scale);
  }

  private known(): boolean {
    return !this.video && this.size.w > 0 && this.size.h > 0 && this.room.w > 0 && this.room.h > 0;
  }

  /** The scale at which all of it shows; never larger than it is. */
  private whole(): number {
    return Math.min(1, this.room.w / this.size.w, this.room.h / this.size.h);
  }

  /** The scale it opens at: a tall one, which would be a thin strip, as wide as the screen. */
  private opening(): number {
    const whole = this.whole();
    return whole < 1 && this.size.w * whole < this.room.w / 3 ? Math.min(1, this.room.w / this.size.w) : whole;
  }

  /** Whether it opened as wide as the screen, and more of it is below. */
  get tall(): boolean {
    return this.known() && this.opening() > this.whole() * 1.01;
  }

  /** How large it is: 0 when all of it shows, else in percent of its own size. */
  get percent(): number {
    return !this.known() || this.scale <= this.whole() * 1.01 ? 0 : Math.round(this.scale * 100);
  }

  get canGrow(): boolean {
    return this.known() && this.scale < this.most() * 0.99;
  }

  private most(): number {
    return Math.max(MAX_SCALE, this.whole() * MAX_SCALE);
  }

  private lie(how: "open" | "whole"): void {
    this.scale = how === "open" ? this.opening() : this.whole();
    this.at = { x: 0, y: 0 };
    this.rest = how;
    this.place();
  }

  showWhole(): void {
    this.stop();
    if (this.known()) this.lie("whole");
  }

  /** Larger or smaller, around a point of the stage or its middle. */
  zoomBy(factor: number, around?: Point): void {
    this.stop();
    if (this.known()) this.zoom(this.scale * factor, around);
  }

  private zoom(to: number, around: Point = { x: this.room.w / 2, y: this.room.centerY }): void {
    const scale = clamp(to, this.whole(), this.most());
    const by = scale / this.scale;
    this.at = { x: around.x - (around.x - this.at.x) * by, y: around.y - (around.y - this.at.y) * by };
    this.scale = scale;
    this.rest = scale <= this.whole() * 1.001 ? "whole" : "";
    this.place();
  }

  /** Moves a picture that is larger than the stage. */
  pan(dx: number, dy: number): void {
    if (!this.known()) return;
    this.at = { x: this.at.x + dx, y: this.at.y + dy };
    if (this.tall && this.rest === "open") this.rest = "";
    this.place();
  }

  /** Up or down by a share of the screen, for the keys. False when there is nothing more to see. */
  scroll(screens: number): boolean {
    if (!this.known() || this.size.h * this.scale <= this.room.h) return false;
    this.stop();
    this.pan(0, -screens * this.room.h);
    return true;
  }

  private place(slide = { x: 0, y: 0 }): void {
    const { plate, room, scale } = this;
    if (!plate || !this.known()) return;
    const [w, h] = [this.size.w * scale, this.size.h * scale];
    // Smaller than the stage it lies in the middle, else no edge comes loose.
    this.at = {
      x: w <= room.w ? (room.w - w) / 2 : clamp(this.at.x, room.w - w, 0),
      y: h <= room.h ? clamp(room.centerY - h / 2, 0, room.h - h) : clamp(this.at.y, room.h - h, 0),
    };
    Object.assign(plate.style, {
      boxShadow: w >= room.w - 0.5 ? "none" : "",
      width: `${w}px`,
      height: `${h}px`,
      transform: `translate(${this.at.x + slide.x}px,${this.at.y + slide.y}px)`,
    });
    this.on.moved();
  }

  /** Has what is on the stage follow a swipe. */
  private slide(x: number, y: number): void {
    if (this.known()) this.place({ x, y });
    else if (this.plate) this.plate.style.transform = x || y ? `translate(${x}px,${y}px)` : "";
  }

  private point(e: MouseEvent): Point {
    const r = this.el.getBoundingClientRect();
    return { x: e.clientX - r.left, y: e.clientY - r.top };
  }

  /** The part of the picture between two points of the stage, or one point of it. */
  private area(a: Point, b: Point): Area {
    const on = (p: Point) => ({
      x: clamp((p.x - this.at.x) / (this.size.w * this.scale), 0, 1),
      y: clamp((p.y - this.at.y) / (this.size.h * this.scale), 0, 1),
    });
    const [p, q] = [on(a), on(b)];
    if (apart(a, b) <= TAP_PX) return q;
    return { x: Math.min(p.x, q.x), y: Math.min(p.y, q.y), w: Math.abs(p.x - q.x), h: Math.abs(p.y - q.y) };
  }

  private down(e: PointerEvent): void {
    const target = e.target as Element;
    this.dragged = this.said = false;
    this.onPicture = !!this.plate?.contains(target);
    if (e.button > 0 || target.closest("button")) return;
    const p = this.point(e);
    if (target instanceof HTMLVideoElement && target.getBoundingClientRect().bottom - e.clientY < PLAYER_BAR_PX) return;
    this.stop();
    this.fingers.set(e.pointerId, p);
    if (this.fingers.size === 1) {
      this.way = { start: p, last: [{ ...p, t: e.timeStamp }], how: this.marking ? (this.onPicture ? "mark" : "none") : "" };
      if (!this.video) this.hold(e.pointerId);
    } else {
      // A second finger: they pinch, and the first one's swipe or area is off.
      if (this.way?.how === "mark") this.on.mark({ x: -1, y: -1 }, false);
      this.way = undefined;
      this.slide(0, 0);
      this.hold(e.pointerId);
    }
  }

  private hold(id: number): void {
    try {
      this.el.setPointerCapture(id);
    } catch {
      // It has left already.
    }
  }

  private move(e: PointerEvent): void {
    const from = this.fingers.get(e.pointerId);
    if (!from) return;
    const p = this.point(e);
    this.fingers.set(e.pointerId, p);
    if (this.fingers.size === 2 && this.known()) {
      const other = [...this.fingers].find(([id]) => id !== e.pointerId)?.[1] ?? p;
      const [was, is] = [between(from, other), between(p, other)];
      this.at = { x: this.at.x + is.x - was.x, y: this.at.y + is.y - was.y };
      this.zoom((this.scale * apart(p, other)) / Math.max(1, apart(from, other)), is);
      this.dragged = true;
    } else if (this.way) this.follow(this.way, p, from, e);
  }

  private follow(way: Way, p: Point, from: Point, e: PointerEvent): void {
    way.last = [...way.last.slice(-4), { ...p, t: e.timeStamp }];
    const [dx, dy] = [p.x - way.start.x, p.y - way.start.y];
    if (!this.dragged && Math.hypot(dx, dy) <= TAP_PX) return;
    if (!this.dragged) {
      this.dragged = true;
      way.how ||= this.meant(dx, dy, e.pointerType === "mouse");
      if (this.video) this.hold(e.pointerId);
      // The first few pixels were for finding out what it is.
      from = way.start;
    }
    if (way.how === "mark") this.on.mark(this.area(way.start, p), false);
    else if (way.how === "pan") this.pan(p.x - from.x, p.y - from.y);
    else if (way.how === "turn") this.slide(dx, 0);
    else if (way.how === "leave") this.slide(0, Math.max(0, dy));
  }

  /** What one finger that went this way wants. */
  private meant(dx: number, dy: number, mouse: boolean): Way["how"] {
    const wide = this.known() && this.size.w * this.scale > this.room.w + 1;
    const high = this.known() && this.size.h * this.scale > this.room.h + 1;
    if (wide) return "pan";
    const sideways = Math.abs(dx) >= Math.abs(dy) * SLANT;
    // A mouse has the arrows and the X: it only moves what is larger than the screen.
    if (mouse) return high ? "pan" : "none";
    if (sideways) return "turn";
    if (high && !(dy > 0 && this.at.y >= -1)) return "pan";
    return dy > 0 ? "leave" : "none";
  }

  private up(e: PointerEvent): void {
    if (!this.fingers.has(e.pointerId)) return;
    // A quick swipe may send no move before it ends.
    this.move(e);
    this.fingers.delete(e.pointerId);
    const p = this.point(e);
    const { way } = this;
    this.way = undefined;
    const left = [...this.fingers.values()][0];
    if (left) {
      this.way = { start: left, last: [], how: "pan" };
      return;
    }
    if (!way) return;
    const [dx, dy] = [p.x - way.start.x, p.y - way.start.y];
    const first = way.last[0] ?? { ...p, t: e.timeStamp };
    const ms = Math.max(1, e.timeStamp - first.t);
    const speed = { x: (p.x - first.x) / ms, y: (p.y - first.y) / ms };
    if (way.how === "mark") {
      this.said = true;
      this.on.mark(this.area(way.start, p), true);
    } else if (!this.dragged) this.tap(p, e);
    else if (way.how === "pan") this.roll(speed.x, speed.y);
    else {
      this.slide(0, 0);
      const went = (d: number, v: number) => Math.abs(d) > Math.min(FAR_PX, this.room.w / 4 || FAR_PX) || (Math.abs(v) > FAST && d * v > 0);
      if (way.how === "turn" && went(dx, speed.x)) this.on.turn(dx < 0 ? 1 : -1);
      else if (way.how === "leave" && dy > 0 && went(dy, speed.y)) this.on.leave();
    }
  }

  private tap(p: Point, e: PointerEvent): void {
    const { tapped } = this;
    this.tapped = undefined;
    if (!this.onPicture || !this.known()) return;
    if (!tapped || e.timeStamp - tapped.t > DOUBLE_TAP_MS || apart(tapped, p) > 30) {
      this.tapped = { ...p, t: e.timeStamp };
      return;
    }
    // Twice: larger there, or back to how it opened.
    const opened = this.opening();
    if (this.scale > opened * 1.01) this.lie("open");
    else if (this.scale < opened * 0.99) this.zoom(opened, p);
    else this.zoom(Math.max(opened * 2.5, Math.min(1, opened * MAX_SCALE)), p);
  }

  private cancel(e: PointerEvent): void {
    if (!this.fingers.delete(e.pointerId)) return;
    if (this.way?.how === "mark") this.on.mark({ x: -1, y: -1 }, false);
    this.way = undefined;
    this.slide(0, 0);
  }

  /** A press beside the picture leaves. Not before the click itself, which would land on the page below. */
  private click(e: MouseEvent): void {
    const { onPicture } = this;
    this.onPicture = false;
    // The second click of a double one belongs to the first, which may have opened the picture.
    if (this.dragged || this.marking || onPicture || e.detail > 1 || e.target !== this.el) return;
    e.stopPropagation();
    this.on.leave();
  }

  /** Ctrl and the wheel, or two fingers on a touchpad, make it larger; the wheel alone moves it. */
  wheel(e: WheelEvent): void {
    this.stop();
    const line = e.deltaMode === 1 ? 16 : 1;
    if (e.ctrlKey || e.metaKey) this.zoomBy(Math.exp(clamp(-e.deltaY * line, -100, 100) * 0.01), this.point(e));
    else this.pan(-e.deltaX * line, -e.deltaY * line);
  }

  /** Goes on for a moment after a finger let go. */
  private roll(vx: number, vy: number): void {
    if (this.calm || Math.hypot(vx, vy) < FAST) return;
    let last: number | undefined;
    const step = (now: number) => {
      const ms = Math.min(40, now - (last ?? now));
      last = now;
      const slower = Math.exp(-ms / 325);
      vx *= slower;
      vy *= slower;
      this.pan(vx * ms, vy * ms);
      this.rolling = Math.hypot(vx, vy) > 0.02 ? requestAnimationFrame(step) : 0;
    };
    this.rolling = requestAnimationFrame(step);
  }

  stop(): void {
    if (this.rolling) cancelAnimationFrame(this.rolling);
    this.rolling = 0;
  }
}
