/** Shows pictures and videos over the page, one at a time: larger, saved, shared, commented on. */
import { clock, fileSize } from "@cadenza/app-state";
import { PICTURES } from "@cadenza/strings";
import { h } from "../dom.ts";
import type { MediaArgs, MediaItem, MediaPlace, MediaView } from "../types.ts";
import { ActionBar } from "./media-actions.ts";
import { canCopy, canHandOver, copyPicture, fileOf, handOver, save, seeThrough } from "./media-files.ts";
import { keepFocus, quietAround, reachLong, stageKey } from "./media-keys.ts";
import { goneNote, momentChip, pinAt, windowParts, type WindowParts } from "./media-parts.ts";
import { Stage, type Area } from "./media-stage.ts";
import { injectMediaStyles } from "./media-styles.ts";

export function openMedia(args: MediaArgs): MediaView {
  injectMediaStyles(args.doc);
  return new MediaWindow(args);
}

class MediaWindow implements MediaView {
  private readonly args: MediaArgs;
  private readonly p: WindowParts;
  private readonly stage: Stage;
  private readonly acts: ActionBar;
  private readonly nav: Navigator;
  private at: number;
  /** Counts what was shown: an answer for an earlier picture is dropped. */
  private turn = 0;
  private state: "loading" | "ready" | "small" | "gone" = "loading";
  private plate: HTMLElement | undefined;
  private video: HTMLVideoElement | undefined;
  private size = { w: 0, h: 0 };
  private clear = false;
  private busy = false;
  /** Got already, and waiting for the press the browser wants. */
  private ready: File | undefined;
  /** The spot that is being marked or commented on. */
  private mark: MediaPlace | undefined;
  private writing = false;
  private gone = false;
  private readonly undo: (() => void)[] = [];
  private back: (() => Promise<void> | void) | undefined;

  constructor(args: MediaArgs) {
    const { doc, host } = args;
    this.args = args;
    this.at = args.at;
    this.nav = (doc.defaultView ?? window).navigator;
    this.acts = new ActionBar(doc, {
      download: () => void this.download(),
      send: () => void this.send(),
      copy: () => void this.copy(),
      background: () => this.turnDark(),
      comment: () => this.comment(),
    });
    this.p = windowParts(doc, this.acts.el);
    const calm = !!doc.defaultView?.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
    this.stage = new Stage(
      this.p.stage,
      {
        moved: () => this.drawZoom(),
        turn: (by) => this.go(by),
        leave: () => this.close(),
        mark: (area, done) => this.marked(area, done),
      },
      calm,
    );
    this.wire();
    this.mount(host.mount ?? doc.body);
    this.back = host.back?.(() => this.close());
    host.onOpen?.(true);
    this.show(true);
    this.p.box.focus({ preventScroll: true });
  }

  private get item(): MediaItem {
    return this.args.items[this.at] as MediaItem;
  }

  private mount(to: HTMLElement): void {
    const { over, stage } = this.p;
    if (this.args.host.mount) this.undo.push(quietAround(to));
    to.append(over);
    this.undo.push(() => over.remove());
    if (typeof ResizeObserver !== "function") return;
    const sized = new ResizeObserver(() => {
      this.stage.measure();
      this.acts.fit();
      reachLong(this.p.caption);
    });
    sized.observe(stage);
    this.undo.push(() => sized.disconnect());
  }

  private wire(): void {
    const { p, stage } = this;
    const presses: [HTMLElement, () => void][] = [
      [p.close, () => this.close()],
      [p.prev, () => this.go(-1)],
      [p.next, () => this.go(1)],
      [p.smaller, () => stage.zoomBy(1 / 1.5)],
      [p.larger, () => stage.zoomBy(1.5)],
      [p.fit, () => stage.showWhole()],
      [p.chip, () => stage.showWhole()],
      [p.barWhole, () => void this.write({})],
      [p.barCancel, () => this.stopMarking()],
    ];
    for (const [el, press] of presses) el.addEventListener("click", press);
    const leaveMenu = (e: MouseEvent) => {
      if (!this.acts.isOutside(e.target as Node)) return;
      e.stopPropagation();
      this.acts.close(true);
    };
    p.over.addEventListener("click", leaveMenu, true);
    p.over.addEventListener("click", (e) => {
      if ((e.target === p.over || e.target === p.box) && e.detail < 2 && !stage.marking) this.close();
    });
    p.over.addEventListener(
      "wheel",
      (e) => {
        if ((e.target as Element).closest(".cz-over-cap,.cz-over-menu") && !e.ctrlKey) return;
        // Neither the page below nor the browser's own zoom.
        e.preventDefault();
        stage.wheel(e);
      },
      { passive: false },
    );
    const { doc } = this.args;
    const onKey = (e: KeyboardEvent) => this.key(e);
    doc.addEventListener("keydown", onKey, true);
    this.undo.push(() => doc.removeEventListener("keydown", onKey, true));
  }

  /** Keys count while nothing is open over this window. */
  private key(e: KeyboardEvent): void {
    const { p } = this;
    const target = e.target as Element | null;
    const modals = this.args.doc.querySelectorAll('[aria-modal="true"]');
    const lost = target === this.args.doc.body && !this.writing;
    if (modals[modals.length - 1] !== p.box || (!lost && !p.over.contains(target))) return;
    if (this.acts.open) {
      e.stopPropagation();
      if (this.acts.key(e.key)) e.preventDefault();
      return;
    }
    if (e.key === "Tab") {
      keepFocus(e, p.box);
      return;
    }
    if ((e.ctrlKey || e.metaKey || e.altKey) && e.key !== "Escape") return;
    const handled = this.act(e.key, target);
    // The page's own shortcuts never see a key pressed here.
    e.stopPropagation();
    if (handled) e.preventDefault();
  }

  private act(key: string, target: Element | null): boolean {
    const { stage } = this;
    if (key === "Escape") {
      if (stage.marking) this.stopMarking();
      else this.close();
      return true;
    }
    // A video's player has these keys itself.
    if (target instanceof HTMLVideoElement) return false;
    if (key === "ArrowLeft" || key === "ArrowRight") this.go(key === "ArrowLeft" ? -1 : 1);
    // The keys that scroll are the caption's own while it is reached.
    else if (target === this.p.caption && !/^[-+=0]$/.test(key)) return false;
    else return stageKey(stage, key, !!target?.closest("button"));
    return true;
  }

  private go(by: 1 | -1): void {
    if (this.writing || !this.args.items[this.at + by]) return;
    this.leaveItem();
    this.at += by;
    this.show(false);
    this.p.spoken.textContent = this.name();
  }

  /** "Picture 2 of 5: caption". */
  private name(): string {
    const { items } = this.args;
    const { item } = this;
    const what = item.video ? PICTURES.video : PICTURES.picture;
    return `${what}${items.length > 1 ? ` ${PICTURES.nth(this.at + 1, items.length)}` : ""}: ${item.caption || item.title}`;
  }

  /** Shows the item it is at. played: it was pressed itself, so a video starts. */
  private show(played: boolean): void {
    const { p, item } = this;
    const mine = ++this.turn;
    this.stopMarking();
    this.state = "loading";
    this.clear = false;
    this.busy = false;
    this.ready = undefined;
    this.size = { w: item.file.width ?? 0, h: item.file.height ?? 0 };
    this.plate = this.video = undefined;
    p.say.replaceChildren();
    this.acts.close(true);
    if (item.video) this.p.stage.replaceChildren(h(this.args.doc, "p", { class: "cz-over-note", text: PICTURES.loading }));
    else this.lay();
    this.draw();
    this.args.resolve(item).then(
      (url) => {
        if (mine !== this.turn || this.gone) return;
        if (item.video) this.play(url, played);
        else this.load(url, mine);
      },
      () => mine === this.turn && !this.gone && this.failed(),
    );
  }

  /** Lays the picture out with what the page shows of it already, until all of it is here. */
  private lay(): void {
    const { doc } = this.args;
    const { item } = this;
    const small = item.el instanceof HTMLImageElement ? item.el : item.el?.querySelector("img");
    // On the page it may have a description of its own, for who can't see it.
    const img = h(doc, "img", { attrs: { alt: small?.alt || item.caption || item.title, draggable: "false" } });
    this.plate = h(doc, "div", { class: "cz-over-plate" }, img);
    if (!small?.naturalWidth || !small.src) {
      this.p.stage.replaceChildren(h(doc, "p", { class: "cz-over-note", text: PICTURES.loading }));
      return;
    }
    img.src = small.src;
    this.size.w ||= small.naturalWidth;
    this.size.h ||= small.naturalHeight;
    this.p.stage.replaceChildren(this.plate);
    this.stage.show(this.plate, this.size);
  }

  private load(url: string, mine: number): void {
    const { doc } = this.args;
    const all = new (doc.defaultView?.Image ?? Image)();
    all.onload = () => {
      const { plate } = this;
      const img = plate?.querySelector("img");
      if (mine !== this.turn || this.gone || !plate || !img) return;
      img.src = url;
      this.state = "ready";
      this.clear = seeThrough(doc, all, this.item.file.type);
      const size = { w: all.naturalWidth || this.size.w, h: all.naturalHeight || this.size.h };
      // The page may know another size than the picture has, so it is laid out anew only when that differs.
      const same = plate.isConnected && size.w === this.size.w && size.h === this.size.h;
      this.size = size;
      if (!plate.isConnected) this.p.stage.replaceChildren(plate);
      if (!same) this.stage.show(plate, size);
      this.p.say.replaceChildren();
      this.draw();
    };
    all.onerror = () => mine === this.turn && !this.gone && this.failed();
    all.src = url;
  }

  private play(url: string, played: boolean): void {
    const { doc } = this.args;
    const { item } = this;
    const v = h(doc, "video", { attrs: { controls: "", playsinline: "", preload: "metadata", "aria-label": item.title } });
    const from = item.el?.querySelector("video")?.currentTime ?? 0;
    v.addEventListener("loadedmetadata", () => {
      if (from) v.currentTime = from;
    });
    v.addEventListener("timeupdate", () => this.drawComment());
    v.addEventListener("seeked", () => this.drawComment());
    v.addEventListener("error", () => this.video === v && this.failed());
    v.src = url;
    this.video = v;
    this.state = "ready";
    this.p.stage.replaceChildren(v);
    this.stage.show(v, { w: 0, h: 0 }, true);
    if (played) v.play().catch(() => undefined);
    this.draw();
  }

  private failed(): void {
    const { doc, items } = this.args;
    const again = h(doc, "button", { class: "cz-button", text: PICTURES.tryAgain, attrs: { type: "button" } });
    again.addEventListener("click", () => {
      this.show(true);
      this.p.box.focus({ preventScroll: true });
    });
    this.video = undefined;
    if (this.plate?.isConnected) {
      this.state = "small";
      this.p.say.replaceChildren(PICTURES.onlySmall, " ", again);
    } else {
      this.state = "gone";
      this.p.stage.replaceChildren(goneNote(doc, this.item.video, items.length > 1, again));
    }
    this.draw();
  }

  /** Leaves the video of the page where this one was, for a comment on that moment there. */
  private leaveItem(): void {
    this.stage.stop();
    const { video } = this;
    if (!video) return;
    video.pause();
    const own = this.item.el?.querySelector("video");
    if (own && video.currentTime) own.currentTime = video.currentTime;
  }

  private draw(): void {
    const { p, item, args } = this;
    const { items } = args;
    const many = items.length > 1;
    p.box.setAttribute("aria-label", this.name());
    p.count.textContent = many ? PICTURES.nth(this.at + 1, items.length) : item.video ? PICTURES.video : PICTURES.picture;
    const more = item.video ? fileSize(item.file.size) : this.stage.tall ? `${this.size.w} × ${this.size.h}` : "";
    p.about.textContent = more ? `${item.title} · ${more}` : item.title;
    p.prev.hidden = p.next.hidden = !many;
    p.prev.disabled = this.at === 0;
    p.next.disabled = this.at === items.length - 1;
    this.drawPins();
    this.drawZoom();
    this.drawActs();
  }

  private drawActs(): void {
    const { acts, args, item, nav } = this;
    const out = !!args.host.send || canHandOver(nav, item.file);
    const disabled = this.state !== "ready";
    acts.set("download", { name: PICTURES.download(item.video), shown: true, disabled });
    acts.set("send", { name: PICTURES.share(item.video), shown: out, disabled });
    acts.set("copy", { name: PICTURES.copyPicture, shown: !out && canCopy(nav, item.file), disabled });
    acts.set("background", { name: PICTURES.background, shown: this.clear, on: !!this.plate?.classList.contains("cz-dark") });
    this.drawComment();
    acts.fit();
  }

  private drawComment(): void {
    const { video } = this;
    const name = video ? PICTURES.commentAt(clock(video.currentTime * 1000)) : PICTURES.comment;
    this.acts.set("comment", { name, shown: !!this.args.comment, on: this.stage.marking });
  }

  private drawZoom(): void {
    const { p, stage } = this;
    const { percent } = stage;
    const shown = !!this.plate?.isConnected;
    p.zoom.hidden = !shown;
    p.fit.textContent = percent ? `${percent}%` : PICTURES.fit;
    p.fit.setAttribute("aria-label", percent ? `${PICTURES.fit}, ${percent}%` : PICTURES.fit);
    p.smaller.disabled = !percent;
    p.larger.disabled = !stage.canGrow;
    p.chip.hidden = !shown || !stage.tall || !percent || stage.marking;
    p.stage.classList.toggle("cz-large", !!percent);
  }

  private drawPins(): void {
    const { doc } = this.args;
    const { item, plate, mark, p } = this;
    const pins = this.args.pins(item);
    const press = (id: string) => () => this.openPin(id);
    for (const old of plate?.querySelectorAll(".cz-pin, .cz-pin-rect") ?? []) old.remove();
    for (const pin of pins)
      if (pin.x !== undefined && pin.y !== undefined)
        plate?.append(...pinAt(doc, pin.label, { ...pin, x: pin.x, y: pin.y }, press(pin.id)));
    if (mark?.x !== undefined && mark.y !== undefined) plate?.append(...pinAt(doc, this.args.nextPin(), { ...mark, x: mark.x, y: mark.y }));
    const times = pins.filter((pin) => pin.time_ms !== undefined);
    const chips = times.map((pin) =>
      momentChip(doc, pin.label, clock(pin.time_ms ?? 0), () => {
        if (this.video) this.video.currentTime = (pin.time_ms ?? 0) / 1000;
        this.openPin(pin.id);
      }),
    );
    p.caption.replaceChildren(item.caption, ...(chips.length ? [h(doc, "div", { class: "cz-chips" }, ...chips)] : []));
    p.caption.hidden = !item.caption && !chips.length;
    reachLong(this.p.caption);
  }

  private openPin(id: string): void {
    void this.leave().then(() => this.args.openPin(id));
  }

  private turnDark(): void {
    this.plate?.classList.toggle("cz-dark");
    this.drawActs();
  }

  private comment(): void {
    if (this.writing) return;
    if (this.video) {
      this.video.pause();
      void this.write({ time_ms: Math.round(this.video.currentTime * 1000) });
    } else if (this.stage.marking) this.stopMarking();
    else if (this.plate?.isConnected) this.setMarking(true);
    else void this.write({});
  }

  private stopMarking(): void {
    // The bar goes, and the focus with it.
    if (this.p.bar.contains(this.args.doc.activeElement)) this.acts.focusComment();
    this.mark = undefined;
    this.setMarking(false);
  }

  private setMarking(on: boolean): void {
    this.stage.marking = on;
    this.p.bar.hidden = !on;
    this.p.head.toggleAttribute("inert", on);
    this.p.stage.classList.toggle("cz-marking", on);
    this.drawPins();
    this.drawZoom();
    this.drawComment();
  }

  private marked(area: Area, done: boolean): void {
    // Outside the picture: the area was given up.
    this.mark = area.x < 0 ? undefined : area;
    if (done && this.mark) void this.write(this.mark);
    else this.drawPins();
  }

  /** Has the host ask for the words. Its pin stays on the picture until they are sent or left. */
  private async write(place: MediaPlace): Promise<void> {
    if (this.writing || !this.args.comment) return;
    this.writing = true;
    const { item } = this;
    this.setMarking(false);
    this.mark = place;
    this.drawPins();
    await this.args.comment(item, place).catch(() => undefined);
    this.writing = false;
    this.mark = undefined;
    if (this.gone) return;
    this.drawPins();
    this.acts.focusComment();
  }

  /** Runs one thing that needs the file, and says how it went. */
  private async get(run: () => Promise<string>, failed: string = PICTURES.notTaken): Promise<void> {
    if (this.busy) return;
    const mine = this.turn;
    const { say } = this.p;
    this.busy = true;
    say.textContent = PICTURES.getting;
    const text = await run().catch(() => failed);
    if (mine !== this.turn || this.gone) return;
    this.busy = false;
    say.textContent = text;
  }

  private download(): Promise<void> {
    const { doc, host, resolve } = this.args;
    const { item } = this;
    const { file } = item;
    return this.get(async () => {
      if (host.save) return (await host.save(file)) === "left" ? "" : PICTURES.saved;
      // The browser shows its own downloads.
      await save(doc, await resolve(item), file);
      return "";
    });
  }

  private send(): Promise<void> {
    const { host } = this.args;
    const { item } = this;
    const { file } = item;
    const mine = this.turn;
    return this.get(async () => {
      if (host.send) {
        await host.send(file);
        return "";
      }
      const ready = this.ready ?? (await fileOf(await this.args.resolve(item), file));
      // The reader went on: nothing is handed over, and nothing kept for the picture they are at.
      if (mine !== this.turn || this.gone) return "";
      this.ready = ready;
      return (await handOver(this.nav, ready)) === "again" ? PICTURES.pressAgain : "";
    });
  }

  private copy(): Promise<void> {
    return this.get(async () => {
      const { item } = this;
      const file = this.args.resolve(item).then((url) => fileOf(url, item.file));
      await copyPicture(this.nav, this.args.doc, file);
      return PICTURES.copied;
    }, PICTURES.notCopied);
  }

  refresh(): void {
    this.drawPins();
  }

  close(): void {
    void this.leave();
  }

  /** Done once the host's own Back has forgotten it. */
  private async leave(): Promise<void> {
    if (this.gone) return;
    this.gone = true;
    this.leaveItem();
    for (const f of this.undo) f();
    this.args.host.onOpen?.(false);
    this.args.closed(this.item);
    await this.back?.();
  }
}
