import type { MermaidConfig } from "mermaid";
import type { CommentPlace, PagePlace } from "@cadenza/app-state";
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

/** What a host gives to have a comment button on every part of a post. */
export interface CommentsHost {
  /** The button of a part, or of a heading of the text, was pressed. */
  open: (place: CommentPlace) => void;
  /** The person can only read comments: only parts that have some show a button. Asked again at every count. */
  readOnly?: () => boolean;
  /** What the headings of the post's own text are called (HeadingButtons): those of a text among its parts get other names. */
  taken?: readonly string[];
}

export interface ViewerOptions {
  /** In a copy a custom block shows its filled HTML but runs no author scripts. */
  staticBlocks?: boolean;
  /** How high a custom block may get before it scrolls inside its place, in pixels. */
  blockHeight?: number;
  /** A note can name attached blocks in its text instead of below it. */
  blockRoot?: HTMLElement | null;
  /** When the host offers conversion, the original stays where it is. */
  editDiagram?: (source: string) => HTMLElement;
  /** Returns a signed URL for a stored file; again: a new one, as what was there didn't load. */
  resolveFile: (sha256: string, name?: string, again?: boolean) => Promise<string>;
  /** Whether the server is known to be out of reach: a file that didn't load then waits for loadMissed. */
  away?: () => boolean;
  /** The bytes of a file the host has and no server gives out yet: one just chosen for a page that is not made. */
  localFile?: (sha256: string) => Blob | undefined;
  /** Downloads text (webpages, previews); signal stops it when it takes too long. Default: fetch, UTF-8 or UTF-16. */
  fetchText?: (url: string, signal?: AbortSignal) => Promise<string>;
  /**
   * URL of the host's empty page that webpages are written into, served with the webpage policy. Needed where the
   * host's own policy blocks inline scripts; default: a srcdoc frame, which inherits the host's policy.
   */
  pageFrame?: string;
  /** Unsaved pages of a preview, by file hash. */
  inlineHtml?: Record<string, string>;
  /** Draws charts and diagrams again when the look of the page changes. A host that does so itself leaves it out. */
  followsLook?: boolean;
  /** A line to show under a webpage, given its HTML. */
  pageNote?: (html: string) => string | undefined;
  /** Opens a link or file. Default: window.open(url, "_blank", "noopener,noreferrer"). */
  openLink?: (url: string) => void;
  /** Called when a comment marker is tapped. */
  onMarkerClick?: (id: string) => void;
  /** Puts a comment button on every part. Without it there is none, as on a public page. */
  comments?: CommentsHost;
  /** Document to build elements in. Default: the container's document. */
  document?: Document;
  /** Shows a paged post as pages. */
  pages?: PagesHost;
  /** Opens pictures and videos over the page. Without it a tap on a picture opens its link: an app from before it. */
  media?: MediaHost;
}

/** What a host gives so that pictures and videos open over the page. */
export interface MediaHost {
  /** What the viewer is added to. Default: the page's body. */
  mount?: HTMLElement;
  /** It opened, or is gone. */
  onOpen?: (open: boolean) => void;
  /** Has the host's own Back call close; gives what to call when it closed another way. */
  back?: (close: () => void) => () => Promise<void> | void;
  /** Saves a file, where the page can't do it itself; "left" when the reader went back on it. */
  save?: (file: FileRef) => Promise<unknown>;
  /** Hands a file to other apps, where the page can't do it itself. */
  send?: (file: FileRef) => Promise<unknown>;
  /** Writes a comment on a spot; settles once it was sent or left. Without it there is no Comment button. */
  comment?: (spot: Spot) => Promise<unknown>;
}

/** A file that opens over the page though the viewer didn't draw it: a picture in a text, or a file of an answer. */
export interface LooseFile {
  file: FileRef;
  /** The element on the page it opened from, which gets the focus back. */
  el?: HTMLElement;
  caption?: string;
  /** Which attachment it is; without one it takes no comments. */
  attachment?: number;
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
  /** Shows how many comments each heading has, by its label, in a post whose only part is a text. */
  countHeadings(counts: Readonly<Record<string, number>>): void;
  /** Open questions beside each page in Contents. */
  countQuestions(counts: Record<string, number>): void;
  /** One box per anchor: before a page's first block or HTML file, otherwise after the block or file. */
  placeAfter(attachment: number, block?: string, page?: string): HTMLElement | null;
  /**
   * Opens files over the page, starting with files[at]. Does nothing without ViewerOptions.media. without runs when the
   * code for it can't be loaded; by default the file's link opens.
   */
  openFiles(files: LooseFile[], at: number, without?: () => void): void;
  /** Scrolls attachment `index` into view. */
  show(index: number): void;
  /** Opens a page of the post, or one part on it; false when the post has no such page. */
  openPage(place: PagePlace, how?: "push" | "replace"): boolean;
  /** One step back through the pages that were opened; false when there is none. */
  pageBack(): boolean;
  /** Does what a button of the pages' bar does, for a host that shows its own. */
  pressPage(what: PageButton): void;
  /** Shows the part a comment points at: its page, with a folded part open. replace: Back has no step for it. */
  showSpot(spot: Spot & { page?: string }, how?: "push" | "replace"): void;
  destroy(): void;
}

export interface ChartModule {
  renderChart(el: HTMLElement, spec: unknown, look?: () => Record<string, unknown>, signal?: AbortSignal): Promise<void>;
}
/** What reads a diagram's source as mermaid does. */
export interface DiagramReader {
  getDiagramFromText(source: string): Promise<{ db: unknown }>;
}
/** Makes a finished diagram fit to be shown. An older diagram file on a phone gives no reader and doesn't wait. */
export type CleanDiagram = (drawn: ParentNode, reader?: DiagramReader) => void | Promise<void>;
export interface DiagramModule {
  renderDiagram(el: HTMLElement, source: string, id: string, rules: MermaidConfig, clean: CleanDiagram): Promise<void>;
}

/** One paged attachment on screen. */
export interface PagedView {
  countQuestions(counts: Record<string, number>): void;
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

/** What the part that draws a web page in the page works on. */
export interface InPageArgs {
  maxHeight?: number;
  /** A filled block: it takes the font of the page around it and, unless it keeps its own white paper, its colours. */
  block?: { paper: boolean };
  doc: Document;
  /** The area around the page's frame, and the frame. */
  wrap: HTMLElement;
  frame: HTMLIFrameElement;
  /** The line under the page, with its Full screen button. */
  line: HTMLElement;
  full: HTMLButtonElement;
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

/** One picture or video that can be opened. */
export interface MediaItem {
  file: FileRef;
  video: boolean;
  /** What it belongs to: the name of its block, or its file. */
  title: string;
  caption: string;
  /** The picture or player on the page, when there is one. */
  el?: HTMLElement;
}

/** A place on a picture, in fractions of its size, or a moment of a video. */
export type MediaPlace = Pick<Spot, "x" | "y" | "w" | "h" | "time_ms">;

/** What the part that shows one picture at a time works on. */
export interface MediaArgs {
  doc: Document;
  items: MediaItem[];
  at: number;
  host: MediaHost;
  /** The link of an item's file. */
  resolve(item: MediaItem): Promise<string>;
  /** The comments that point at an item. */
  pins(item: MediaItem): (MediaPlace & { id: string; label: string })[];
  /** What the next comment's pin will say. */
  nextPin(): string;
  /** Comments on a place, or on the whole item. Undefined where nobody would get it. */
  comment?: (item: MediaItem, place: MediaPlace) => Promise<unknown>;
  openPin(id: string): void;
  /** Called once, with what was shown last. */
  closed(last: MediaItem): void;
}
export interface MediaView {
  /** The comments changed. */
  refresh(): void;
  close(): void;
}
export interface MediaModule {
  openMedia(args: MediaArgs): MediaView;
}

/** How the code for charts, diagrams, pages, web pages and opened pictures is loaded, only when needed. */
export interface LazyLoaders {
  chart(): Promise<ChartModule>;
  diagram(): Promise<DiagramModule>;
  /** A host that sets only the other two keeps the loader it had for pages. */
  pages?(): Promise<PagesModule>;
  /** Draws a web page in the page. Without it a web page keeps a fixed height and the browser's plain look. */
  inpage?(): Promise<InPageModule>;
  /** Shows a picture or video over the page. Without it a picture opens its link and a video plays where it is. */
  media?(): Promise<MediaModule>;
}

/** How a block says that a picture or video of it can be opened. */
export interface Opener {
  /** Makes box, which shows file, one that can be opened. */
  add(box: HTMLElement, file: FileRef): void;
  /** Opens what box shows; `without` runs when the code for it can't be loaded. */
  open(box: HTMLElement, without: () => void): void;
  /** Gets the code while there is time, so that a tap opens at once, also after the connection is gone. */
  prepare(): void;
}

/** What renderers share while drawing one attachment. */
export interface Ctx {
  opts: ViewerOptions;
  doc: Document;
  index: number;
  /** Opens pictures and videos over the page, where the host wants that. */
  opener?: Opener;
  /** Run on destroy: observers, listeners. */
  cleanups: (() => void)[];
}
