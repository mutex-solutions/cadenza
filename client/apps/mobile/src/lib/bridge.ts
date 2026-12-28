// The message bridge between the viewer WebView and the app. It is the only
// channel between them, and it carries only these few message shapes. Agent
// webpages never reach it: they run in a sandboxed iframe inside the viewer.
import { drawingNotice } from "@cadenza/app-state/drawingNotice";
import type { PostView, Spot } from "@cadenza/app-transport/api";
import { KEPT_SCHEME } from "./kept/scheme";
import { QUESTION_ACTS, type QuestionAct } from "./hostQuestions";

/** Messages from the WebView to the app. */
export type BridgeMessage =
  | { type: "ready" }
  | { type: "resolve"; id: number; sha256: string }
  | { type: "open"; url: string }
  /** A file the phone kept, offered by the viewer as a cadenza-kept: link: it opens from the phone. */
  | { type: "openKept"; sha256: string }
  /** The text of a kept file, for the viewer's preview of notes or a table. */
  | { type: "read"; id: number; sha256: string }
  /** Saves an opened picture or video on the phone, or hands it to another app; answered once that is over. */
  | { type: "saveFile" | "sendFile"; id: number; sha256: string }
  /** A part of the viewer it loads when needed, e.g. "chart". */
  | { type: "part"; name: string }
  | { type: "spot"; postId: string; spot: Spot | null }
  | { type: "mention"; handle: string }
  | { type: "marker"; id: string }
  /** The comment button of a part was tapped, or of a heading of the text, which has no spot. */
  | { type: "comment"; postId: string; label: string; spot?: Spot }
  | { type: "height"; px: number }
  /** A tap on a question drawn in the page. */
  | { type: "question"; id: string; act: QuestionAct; choice?: number }
  /** The questions whose part the page doesn't have: the app shows them itself. */
  | { type: "unplaced"; postId: string; ids: string[] }
  /** How far down the page a question is, asked for to scroll there. */
  | { type: "where"; id: string; px: number }
  /** Where the questions on the page shown are, from its top, again when that changes. */
  | { type: "places"; list: { id: string; top: number; bottom: number }[] }
  /** The reader opened a web page in full screen or a picture, or left it. */
  | { type: "fullscreen"; on: boolean }
  /** A paged post moved to a page; depth is how many steps Back can undo there, contents whether Contents is open. */
  | { type: "page"; postId: string; page: string; part?: string; depth: number; contents: boolean }
  /** A paged post asks the screen to scroll, to put a part or the place the reader left at the top. */
  | { type: "scrollBy"; px: number }
  | { type: "error"; message: string };

/**
 * Largest message the app accepts, in characters.
 * @internal Exported for its tests.
 */
export const MAX_MESSAGE = 64 * 1024;

const SHA = /^[0-9a-f]{64}$/;
const KEPT = new RegExp(`^${KEPT_SCHEME}[0-9a-f]{64}$`);
const ID = /^[A-Za-z0-9_\-:.]{1,128}$/;
// As app-state's parsePlace: this file runs in tests that can't load a workspace package.
const PAGE = /^[a-z][a-z0-9_-]{0,39}$/;
const PART = /^[a-z][a-z0-9_]{0,39}$/;

function isObj(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

function isInt(v: unknown, min = 0): v is number {
  return typeof v === "number" && Number.isInteger(v) && v >= min;
}

function isFraction(v: unknown): v is number {
  return typeof v === "number" && Number.isFinite(v) && v >= 0 && v <= 1;
}

/**
 * Checks a spot from the viewer; returns a clean copy or null.
 * @internal Exported for its tests.
 */
export function parseSpot(v: unknown): Spot | null {
  if (!isObj(v) || !isInt(v.attachment) || v.attachment > 1000) return null;
  const s: Spot = { attachment: v.attachment };
  if (v.block !== undefined) {
    if (typeof v.block !== "string" || v.block.length > 100) return null;
    s.block = v.block;
  }
  if (v.line !== undefined) {
    if (!isInt(v.line, 1)) return null;
    s.line = v.line;
  }
  if (v.side !== undefined) {
    if (v.side !== "old" && v.side !== "new") return null;
    s.side = v.side;
  }
  for (const k of ["x", "y", "w", "h"] as const) {
    if (v[k] !== undefined) {
      if (!isFraction(v[k])) return null;
      s[k] = v[k];
    }
  }
  if (v.time_ms !== undefined) {
    if (!isInt(v.time_ms)) return null;
    s.time_ms = v.time_ms;
  }
  if (v.quote !== undefined) {
    if (typeof v.quote !== "string") return null;
    s.quote = v.quote.slice(0, 1000);
  }
  return s;
}

/** A message from the host page's own script, which carries key; null for anything else, such as an agent page's frame. */
export function fromHost(raw: string, key: string): BridgeMessage | null {
  // Most of what isn't ours is dropped without reading it.
  if (typeof raw !== "string" || !key || !raw.includes(key)) return null;
  const v = readMessage(raw);
  return v?.k === key ? parseMessage(v) : null;
}

/** One raw message as an object, when it isn't too long. */
function readMessage(raw: string): Record<string, unknown> | null {
  if (typeof raw !== "string" || raw.length > MAX_MESSAGE) return null;
  try {
    const v: unknown = JSON.parse(raw);
    return isObj(v) ? v : null;
  } catch {
    return null;
  }
}

/** Where the questions on the page shown are. */
function parsePlaces(v: Record<string, unknown>): BridgeMessage | null {
  if (!Array.isArray(v.list) || v.list.length > 1000) return null;
  const list = v.list.flatMap((c: unknown) =>
    isObj(c) && typeof c.id === "string" && ID.test(c.id) && isInt(c.top) && isInt(c.bottom)
      ? [{ id: c.id, top: c.top, bottom: c.bottom }]
      : [],
  );
  return { type: "places", list };
}

/** The comment button that was tapped. */
function parseComment(v: Record<string, unknown>): BridgeMessage | null {
  if (typeof v.postId !== "string" || !ID.test(v.postId) || typeof v.label !== "string") return null;
  const said = { type: "comment" as const, postId: v.postId, label: v.label.slice(0, 300) };
  if (v.spot === undefined) return said;
  const spot = parseSpot(v.spot);
  return spot && { ...said, spot };
}

/** The page of a post the reader is on. */
function parsePage(v: Record<string, unknown>): BridgeMessage | null {
  if (typeof v.postId !== "string" || !ID.test(v.postId) || !isInt(v.depth) || v.depth > 10_000) return null;
  if (typeof v.page !== "string" || !PAGE.test(v.page)) return null;
  const part = v.part || undefined;
  if (part !== undefined && (typeof part !== "string" || !PART.test(part))) return null;
  return { type: "page", postId: v.postId, page: v.page, ...(part ? { part } : {}), depth: v.depth, contents: v.contents === true };
}

/**
 * Parses and validates one raw message; anything unexpected gives null.
 * @internal Exported for its tests.
 */
export function parseBridgeMessage(raw: string): BridgeMessage | null {
  const v = readMessage(raw);
  return v && parseMessage(v);
}

function parseMessage(v: Record<string, unknown>): BridgeMessage | null {
  switch (v.type) {
    case "ready":
      return { type: "ready" };
    case "resolve":
    case "read":
    case "saveFile":
    case "sendFile":
      if (!isInt(v.id) || typeof v.sha256 !== "string" || !SHA.test(v.sha256)) return null;
      return { type: v.type, id: v.id, sha256: v.sha256 };
    case "open":
      if (typeof v.url === "string" && KEPT.test(v.url)) return { type: "openKept", sha256: v.url.slice(KEPT_SCHEME.length) };
      if (typeof v.url !== "string" || v.url.length > 4096 || !/^(https?:\/\/|mailto:)/i.test(v.url)) return null;
      return { type: "open", url: v.url };
    case "part":
      if (typeof v.name !== "string" || !/^[a-z][a-z0-9-]{0,30}$/.test(v.name)) return null;
      return { type: "part", name: v.name };
    case "spot": {
      if (typeof v.postId !== "string" || !ID.test(v.postId)) return null;
      if (v.spot === null) return { type: "spot", postId: v.postId, spot: null };
      const spot = parseSpot(v.spot);
      return spot ? { type: "spot", postId: v.postId, spot } : null;
    }
    case "mention":
      return typeof v.handle === "string" && /^[a-z0-9][a-z0-9_.-]{1,31}$/.test(v.handle) ? { type: "mention", handle: v.handle } : null;
    case "marker":
      if (typeof v.id !== "string" || !ID.test(v.id)) return null;
      return { type: "marker", id: v.id };
    case "comment":
      return parseComment(v);
    case "height":
      // The page's height, so the app can size the viewer inside its own scroll.
      if (!isInt(v.px) || v.px > 2_000_000) return null;
      return { type: "height", px: v.px };
    case "question": {
      const act = QUESTION_ACTS.find((a) => a === v.act);
      if (typeof v.id !== "string" || !ID.test(v.id) || !act) return null;
      if (act !== "choose" && act !== "to") return { type: "question", id: v.id, act };
      return isInt(v.choice) && v.choice < 1000 ? { type: "question", id: v.id, act, choice: v.choice } : null;
    }
    case "unplaced": {
      if (typeof v.postId !== "string" || !ID.test(v.postId) || !Array.isArray(v.ids) || v.ids.length > 1000) return null;
      const ids = v.ids.filter((id): id is string => typeof id === "string" && ID.test(id));
      return { type: "unplaced", postId: v.postId, ids };
    }
    case "where":
      if (typeof v.id !== "string" || !ID.test(v.id) || !isInt(v.px) || v.px > 2_000_000) return null;
      return { type: "where", id: v.id, px: v.px };
    case "places":
      return parsePlaces(v);
    case "fullscreen":
      if (typeof v.on !== "boolean") return null;
      return { type: "fullscreen", on: v.on };
    case "page":
      return parsePage(v);
    case "scrollBy":
      if (typeof v.px !== "number" || !Number.isFinite(v.px) || Math.abs(v.px) > 2_000_000) return null;
      return { type: "scrollBy", px: Math.round(v.px) };
    case "error":
      if (typeof v.message !== "string") return null;
      return { type: "error", message: v.message.slice(0, 500) };
    default:
      return null;
  }
}

/**
 * JSON that is safe to place inside JavaScript source: no "<" (so no
 * "</script"), and no U+2028/U+2029, which end lines in older JS engines.
 */
export function safeJson(v: unknown): string {
  return JSON.stringify(v ?? null)
    .replace(/</g, "\\u003c")
    .replace(/>/g, "\\u003e")
    .replace(/&/g, "\\u0026")
    .replace(/\u2028/g, "\\u2028")
    .replace(/\u2029/g, "\\u2029");
}

/** JSON as a literal: there a plain "__proto__" key, such as a heading's words, would set the prototype and be lost. */
const asLiteral = (v: unknown) => safeJson(v).replace(/"__proto__":/g, '["__proto__"]:');

/** Builds a call to one of the host page's window.__cz functions, for injectJavaScript. */
export function jsCall(
  fn:
    | "render"
    | "resolved"
    | "part"
    | "pick"
    | "cancelPick"
    | "mentions"
    | "markers"
    | "comments"
    | "screen"
    | "leaveFullScreen"
    | "commented"
    | "scrolled"
    | "openPage"
    | "pageBack"
    | "pressPage"
    | "questions"
    | "where"
    | "look",
  ...args: unknown[]
): string {
  return `window.__cz&&window.__cz.${fn}(${args.map(asLiteral).join(",")});true;`;
}

/** What the host page needs to draw one post. */
export type HostPost = Pick<PostView, "id" | "title" | "lang" | "summary_html" | "attachments"> & {
  seq?: number;
  staticBlocks?: boolean;
  drawing?: boolean;
  summary?: string;
  notice?: string;
};

/** Only the displayed version crosses the bridge. Copies never name a maker. */
export function hostPosts(
  post?: (HostPost & Pick<PostView, "made_by" | "summary">) | null,
  kind?: string,
  canEdit?: boolean,
  staticBlocks = false,
): HostPost[] {
  if (!post) return [];
  const { id, title, lang, summary_html, attachments } = post;
  if (kind !== "drawing")
    return [{ id, title, lang, summary_html, attachments, ...(staticBlocks && attachments.length ? { staticBlocks } : {}) }];
  const first = attachments[0]?.file;
  if (first?.type.startsWith("image/")) {
    return [
      {
        id,
        title,
        lang,
        seq: post.seq,
        attachments,
        summary: post.summary,
        drawing: true,
        notice: canEdit ? "Edit on the web" : undefined,
      },
    ];
  }
  const notice = drawingNotice(canEdit === undefined ? undefined : post.made_by?.agent);
  return [{ id, title, lang, attachments: [], summary_html, summary: post.summary, notice }];
}

/** A comment marker drawn on a post. */
export interface HostMarker {
  id: string;
  spot: Spot;
  label: string;
}
