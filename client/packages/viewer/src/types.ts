import type { MermaidConfig } from "mermaid";
import type { PagePlace } from "@cadenza/app-state";
import type { AttachmentView, FileRef, Spot } from "@cadenza/app-transport/api";

export type { AttachmentView, FileRef, PagePlace, Spot };

/** The fixed set of blocks templates are built from. */
export type BlockName =
  | "text"
  | "callout"
  | "checklist"
  | "list"
  | "image"
  | "gallery"
  | "compare"
  | "video"
  | "chart"
  | "table"
  | "metrics"
  | "code"
  | "diff"
  | "diagram"
  | "file"
  | "webpage"
  | "links"
  | "choices";

/** A markdown field as the server sends it: the source and sanitized HTML. */
export interface Markdown {
  md: string;
  html: string;
}

/** One filled slot of a template attachment. */
export interface ViewSlot {
  name: string;
  block: BlockName | string;
  label: string;
  value: unknown;
  /** In a paged view: the part's own heading; none draws no heading. `label` there is for viewers without pages. */
  heading?: string;
  /** In a paged view: only the heading shows until it is opened. */
  folded?: boolean;
}

/** A template attachment's data (internal/template/render.go View). */
export interface View {
  template: string;
  version?: number;
  slots: ViewSlot[];
  /** The page map: which slots are on which page. None draws the slots as one list. */
  pages?: unknown;
}

/** A move between pages, as the host hears it. */
export interface PageMove extends PagePlace {
  /** The page's title. */
  title: string;
  /** Which page it is, from 0, of how many. */
  index: number;
  count: number;
  /** Contents is open over the page. */
  contents: boolean;
  /** How many steps Back can undo. */
  depth: number;
  /** push: a step Back returns from; replace: the same step, elsewhere; back: a step was undone. */
  how: "push" | "replace" | "back";
}

/** A button of the bar over the pages. */
export type PageButton = "contents" | "next" | "previous";

/** Who scrolls the post, when the page itself does not (the phone's own scroll view). Pixels, in the page's own coordinates. */
export interface Scroller {
  /** Where the top of the visible part is. */
  top(): number;
  by(dy: number): void;
}

/** What a host gives to show a paged post as pages. Without it the parts show as one list. */
export interface PagesHost {
  /** The place to open on, from the address. */
  at?: PagePlace;
  /** Called on every move, to keep the address and the host's own Back in step. */
  onMove?: (move: PageMove) => void;
  /** Runs Back in the host's history; the host then calls pageBack. Default: the viewer steps back itself. */
  back?: () => void;
  /** The address of a place, for its links. Default: "#page/part". */
  href?: (place: PagePlace) => string;
  scroller?: Scroller;
  /** How much of the top of the screen the host's own bars cover, in pixels. */
  head?: () => number;
  /** Calls back whenever `head` changes, until the function it returns is called. */
  onHead?: (changed: () => void) => () => void;
  /** The host shows Contents and the arrows itself, above what scrolls; it hears of the first page too. */
  ownBar?: boolean;
  /** The words for a page the address names that is not in this post. */
  missing?: string;
}

export interface ViewerOptions {
  /** Returns a signed URL for a stored file. */
  resolveFile: (sha256: string, name?: string) => Promise<string>;
  /** Downloads text (webpages, previews); signal stops it when it takes too long. Default: fetch, UTF-8 or UTF-16. */
  fetchText?: (url: string, signal?: AbortSignal) => Promise<string>;
  /**
   * URL of the host's empty page that webpages are written into, served with the webpage policy. Needed where the
   * host's own policy blocks inline scripts; default: a srcdoc frame, which inherits the host's policy.
   */
  pageFrame?: string;
  /** Where the reader's choice between My theme and Original is kept for each web page. Default: this browser. */
  pageLook?: PageLookStore;
  /** A line to show under a webpage, given its HTML. */
  pageNote?: (html: string) => string | undefined;
  /** Opens a link or file. Default: window.open(url, "_blank", "noopener,noreferrer"). */
  openLink?: (url: string) => void;
  /** Called when a comment marker is tapped. */
  onMarkerClick?: (id: string) => void;
  /** Document to build elements in. Default: the container's document. */
  document?: Document;
  /** Shows a paged post as pages. */
  pages?: PagesHost;
}

/** A pinned comment drawn on the post. */
export interface Marker {
  id: string;
  spot: Spot;
  /** Short text on the pin, e.g. "1". */
  label: string;
}

export interface PostViewer {
  readonly element: HTMLElement;
  /** Waits for the owner to tap a spot; null when cancelled (Escape, Cancel, cancelPick). */
  pickSpot(): Promise<Spot | null>;
  cancelPick(): void;
  setMarkers(markers: Marker[]): void;
  /**
   * The empty box right after a part (a slot, or a whole attachment without one), where the app puts what belongs
   * there; the same box each time. Null when the post has no such part.
   */
  placeAfter(attachment: number, block?: string): HTMLElement | null;
  /** Scrolls attachment `index` into view. */
  show(index: number): void;
  /** Opens a page of the post, or one part on it; false when the post has no such page. */
  openPage(place: PagePlace, how?: "push" | "replace"): boolean;
  /** One step back through the pages that were opened; false when there is none. */
  pageBack(): boolean;
  /** Does what a button of the pages' bar does, for a host that shows its own. */
  pressPage(what: PageButton): void;
  /** Shows the part a comment points at: its page, with a folded part open. replace: Back has no step for it. */
  showSpot(spot: Spot, how?: "push" | "replace"): void;
  destroy(): void;
}

export interface ChartModule {
  renderChart(el: HTMLElement, spec: unknown): Promise<void>;
}
export interface DiagramModule {
  renderDiagram(el: HTMLElement, source: string, id: string, rules: MermaidConfig, clean: (drawn: ParentNode) => void): Promise<void>;
}

/** One paged attachment on screen. */
export interface PagedView {
  open(place: PagePlace, how?: "push" | "replace"): boolean;
  back(): boolean;
  press(what: PageButton): void;
  /** Says that the page asked for is not in this post. */
  missing(): void;
  destroy(): void;
}
export interface PagesArgs {
  doc: Document;
  /** The attachment's section, with every slot drawn in it. */
  section: HTMLElement;
  view: View;
  host: PagesHost;
}
export interface PagesModule {
  openPages(args: PagesArgs): PagedView;
}

/** How a web page is shown: in the reader's theme, or as its author made it. */
export type PageLookName = "theme" | "original";

/** Keeps the look the reader chose for a web page, by the page's file. */
export interface PageLookStore {
  get(sha256: string): PageLookName | undefined;
  set(sha256: string, look: PageLookName): void;
}

/** What the part that draws a web page in the page works on. */
export interface InPageArgs {
  doc: Document;
  /** The area around the page's frame, and the frame. */
  wrap: HTMLElement;
  frame: HTMLIFrameElement;
  /** The line under the page, and its Full screen button. */
  line: HTMLElement;
  full: HTMLButtonElement;
  /** The page's file. */
  sha: string;
  store?: PageLookStore;
  /** Sends to our script in the frame. */
  post(message: object): void;
  /** Who scrolls the post where the page itself does not. */
  scroller?: Scroller;
  cleanups: (() => void)[];
}

/** One web page drawn in the page. */
export interface InPage {
  /** The style the frame starts with. */
  css(): string;
  /** The frame is in the document. */
  placed(): void;
  /** What our script in the frame reported. */
  say(data: unknown): void;
  /** Full screen went on or off. */
  full(on: boolean): void;
}
export interface InPageModule {
  inPage(args: InPageArgs): InPage;
}

/** How the code for charts, diagrams, pages and web pages is loaded, only when needed. */
export interface LazyLoaders {
  chart(): Promise<ChartModule>;
  diagram(): Promise<DiagramModule>;
  /** A host that sets only the other two keeps the loader it had for pages. */
  pages?(): Promise<PagesModule>;
  /** Draws a web page in the page. Without it a web page keeps a fixed height and the browser's plain look. */
  inpage?(): Promise<InPageModule>;
}

/** What renderers share while drawing one attachment. */
export interface Ctx {
  opts: ViewerOptions;
  doc: Document;
  index: number;
  /** Run on destroy: observers, listeners. */
  cleanups: (() => void)[];
}
