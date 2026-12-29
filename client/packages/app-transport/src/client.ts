import {
  endpoints,
  type Endpoint,
  type EndpointName,
  type EndpointQueries,
  type Endpoints,
  type EndpointTypes,
  type ErrorBody,
} from "./api.gen.ts";
import { ApiError, notSent, PlainError, unanswered, unreachable } from "./apiError.ts";
import { answers, isAbort, lastWord } from "./leaving.ts";
import { FILE_LIMIT_MS, withTimeLimit } from "./timeLimit.ts";
import { inTurns } from "./turns.ts";

export { ApiError };

/** Every call known here: those of the web app's first screen, and what was added. */
const known = new Map<string, Endpoint>(Object.entries(endpoints));

/** Makes these calls known to every client. The code that makes them adds them; until then no client has them. */
export function addEndpoints(more: Readonly<Record<string, Endpoint>>): void {
  for (const [name, endpoint] of Object.entries(more)) known.set(name, endpoint);
}

export const endpointOf = (name: EndpointName): Endpoint => known.get(name) as Endpoint;

/** Names of the `{param}` parts of a path, e.g. "/api/v1/threads/{id}" -> "id". */
export type ParamNames<P extends string> = P extends `${string}{${infer Name}}${infer Rest}` ? Name | ParamNames<Rest> : never;

type PathOf<N extends EndpointName> = Endpoints[N]["path"];
export type Input<N extends EndpointName> = EndpointTypes[N]["input"];
export type Output<N extends EndpointName> = EndpointTypes[N]["output"];

type ParamsArg<N extends EndpointName> = [ParamNames<PathOf<N>>] extends [never]
  ? { params?: undefined }
  : { params: Record<ParamNames<PathOf<N>>, string> };

type BodyArg<N extends EndpointName> = [Input<N>] extends [void] ? { body?: undefined } : { body: Input<N> };

type QueryValues = Record<string, string | number | boolean | undefined>;

/** The query string an endpoint takes: its type from the spec, or plain values. */
type Query<N extends EndpointName> = N extends keyof EndpointQueries ? EndpointQueries[N] : QueryValues;

/** Options for one call: path params, query string and JSON body, as the endpoint needs. */
type CallOptions<N extends EndpointName> = ParamsArg<N> &
  BodyArg<N> & {
    query?: Query<N>;
    signal?: AbortSignal;
    /** Lets the request finish after the page is gone, when it is small enough for the browser to allow it. */
    keepalive?: boolean;
    /**
     * Called in the step in which the request leaves, after all it waited for: a check of the connection, a fresh token.
     * What it returns goes into the body; what it throws is the call's error, and nothing is sent.
     */
    last?: () => Partial<Input<N>> | undefined;
  };

/** Every option is optional for endpoints with no params and no body. */
type CallArgs<N extends EndpointName> = [ParamNames<PathOf<N>>] extends [never]
  ? [Input<N>] extends [void]
    ? [opts?: CallOptions<N>]
    : [opts: CallOptions<N>]
  : [opts: CallOptions<N>];

/** Who one request is of: it goes out as the sign-in there was when it was made, or not at all. */
export interface RequestSession {
  /** last: called with nothing left to wait for; what it returns goes over init, and what it throws sends nothing. */
  fetch: (input: RequestInfo | URL, init?: RequestInit, last?: () => RequestInit) => Promise<Response>;
  /** Whether that sign-in is the current one all the same. */
  still(): boolean;
}

export interface ClientOptions {
  /** Server address, e.g. "https://cadenza.example.com". Empty means the same origin (web app). */
  baseUrl?: string;
  /** Bearer mode (Android): returns the login token; leave it out for cookie mode (web). */
  token?: () => string | null | undefined;
  fetch?: typeof fetch;
  /** Asked as each request is made, before anything is waited for: what sends it, instead of fetch. */
  session?: () => RequestSession;
  /** The phone takes a change-log position before the first screen reads, under the original session. */
  beforeRead?: () => Promise<void>;
  /** Called after any 401, e.g. to show the login screen. */
  onUnauthorized?: () => void;
  /** Cookie mode: returns the CSRF value from the cadenza_csrf cookie, which every change must carry. */
  csrf?: () => string | null | undefined;
  /** Cookie mode: a mark of the current sign-in, another for each one, for when the CSRF cookie can't be read. */
  signIn?: () => string | null;
  /**
   * The app shows who wrote what, so an artifact others wrote in opens. "always" says so with each call that asks for it;
   * "asked" only once the server refused one for it. That is for a browser with a server on another origin: one from
   * before 0.3.10 doesn't allow the header, and the browser would then make no request at all.
   */
  showsAuthors?: "always" | "asked";
  /** Other origins may not accept the header until their server supports drawings. */
  showsDrawings?: boolean;
  /**
   * Whether the device is sure that it has no way to the server. A change that fails while it is, from before it was
   * asked for until after it failed, never left. In doubt it says no: then the change may have gone through.
   */
  noWay?: () => boolean;
  /**
   * Whether the device says it is offline. A server beside it may answer all the same, so a change is sent only once
   * that server answered a read: without an answer, nothing of the change has left.
   */
  offline?: () => boolean;
}

/** Browsers refuse a keepalive request over 64 KB; a UTF-16 unit is at most 3 bytes. */
const KEEPALIVE_CHARS = 20_000;

/** How long the server has to answer a read, and a change. */
const READ_LIMIT_MS = 30_000;
const CHANGE_LIMIT_MS = 60_000;
/** The calls the server answers only after asking another server or moving files. */
const SLOW: ReadonlySet<EndpointName> = new Set<EndpointName>([
  "account-delete",
  "account-remove",
  "artifact-delete-copies",
  "artifact-export",
  "artifact-file-open",
  "copy-publish",
  "copy-remove",
  "copy-send",
  "copy-sync",
  "copy-update",
  "person-take-back",
  "publish-request-decide",
  "share-host-add",
  "share-host-remove",
]);

function limitFor(name: EndpointName): number {
  if (SLOW.has(name)) return FILE_LIMIT_MS;
  return endpointOf(name).method === "GET" ? READ_LIMIT_MS : CHANGE_LIMIT_MS;
}

/** The calls that send something and change nothing anybody sees: a file that went up belongs to nothing yet. */
const ONLY_LOOKS: ReadonlySet<EndpointName> = new Set<EndpointName>(["catalog-check", "page-preview", "upload"]);
const onlyReads = (name: EndpointName) => endpointOf(name).method === "GET" || ONLY_LOOKS.has(name);
/** Whether a call that got lost may have changed something: a read or a sign-in is just tried again. */
const changes = (name: EndpointName) => !onlyReads(name) && endpointOf(name).auth !== "none";

/** What to say when a call was sent and no answer came. */
function noAnswer(name: EndpointName): ApiError {
  return changes(name) ? unanswered() : unreachable();
}

/** Gives a call as long as it may take, and says what a missing answer means for it. */
const inTime = <T>(name: EndpointName, work: (signal: AbortSignal) => Promise<T>, signal?: AbortSignal): Promise<T> =>
  withTimeLimit(limitFor(name), work, signal, () => noAnswer(name));

/** The calls that carry what you wrote, from a form that keeps it. */
const WITH_WORDS: ReadonlySet<EndpointName> = new Set<EndpointName>(["answer", "send-answers", "add-reply"]);

/** What to say of a call that never left the device. */
export function neverLeft(name: EndpointName): ApiError {
  return changes(name) ? notSent(WITH_WORDS.has(name)) : unreachable();
}

const someoneElse = () => new PlainError("Someone else signed in, so nothing else will be sent.");

const CSRF_HEADER = "X-Cadenza-CSRF";
const SHOWS_HEADER = "Cadenza-App-Shows";
/** The calls a server refuses an app that doesn't show authors (needs_update). */
const NEEDS_AUTHORS: ReadonlySet<string> = new Set(["thread-view", "note-save"]);

/** Reads the CSRF value from a document.cookie string; either cookie name works. */
export function csrfFromCookies(cookies: string): string | undefined {
  for (const part of cookies.split(";")) {
    const [name, ...rest] = part.trim().split("=");
    if (name === "cadenza_csrf" || name === "__Host-cadenza_csrf") return rest.join("=");
  }
  return undefined;
}

export interface Client {
  readonly baseUrl: string;
  /** Calls one endpoint by name, with typed params, body and result. */
  call<N extends EndpointName>(name: N, ...args: CallArgs<N>): Promise<Output<N>>;
  /** The full URL of an endpoint, with params and query filled in. */
  url<N extends EndpointName>(name: N, params?: Record<string, string>, query?: CallOptions<N>["query"]): string;
  /** Headers that authenticate a request (Bearer mode only; empty for cookies). */
  authHeaders(): Record<string, string>;
  /** Calls an endpoint whose body is a raw file (an account import's .zip) rather than JSON. */
  send<N extends EndpointName>(name: N, file: Blob, contentType: string, query?: CallOptions<N>["query"]): Promise<Output<N>>;
}

/**
 * Fills `{name}` parts of a path; values are URL-encoded.
 * @internal Exported for its tests.
 */
export function fillPath(path: string, params: Record<string, string> = {}): string {
  return path.replace(/\{(\w+)\}/g, (_, name: string) => {
    const v = params[name];
    if (v === undefined || v === "") throw new Error(`missing path parameter "${name}" for ${path}`);
    return encodeURIComponent(v);
  });
}

function queryString(query?: object): string {
  if (!query) return "";
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) {
    if (v !== undefined) qs.set(k, String(v));
  }
  const s = qs.toString();
  return s ? `?${s}` : "";
}

/** Turns a non-2xx response into an ApiError, using the server's error body when there is one. */
export async function errorFromResponse(res: globalThis.Response): Promise<ApiError> {
  let body: { error?: ErrorBody } | undefined;
  try {
    body = (await res.json()) as { error?: ErrorBody };
  } catch {
    body = undefined;
  }
  const e = body?.error;
  const wait = e?.retry_after || retryAfterHeader(res.headers.get("Retry-After"));
  if (e && typeof e.message === "string") {
    return new ApiError(e.kind || "error", e.message, res.status, e.fix || undefined, e.artifact_id || undefined, {
      ...e,
      retryAfter: wait,
    });
  }
  if (res.status === 429) {
    // A proxy in front of the server (Cloudflare) limits too, with its own body.
    const secs = wait ?? 60;
    return new ApiError("rate_limited", "too many attempts", 429, `try again in ${secs} s`, undefined, { retryAfter: secs });
  }
  const version = res.headers.get("Cadenza-Server-Version");
  if (res.status === 404 && version) {
    // A Cadenza server that doesn't know the /api paths predates v0.2.9: say so instead of a bare 404.
    const v = /^\d/.test(version) ? ` (v${version})` : "";
    return new ApiError("server_outdated", `this server runs an older Cadenza${v}`, 404, "update the server to use this app");
  }
  return new ApiError(res.status === 401 ? "unauthorized" : "http", `Server error (${res.status})`, res.status);
}

/** What a proxy says while the server behind it is away; Traefik answers 404, Cloudflare 520 to 530. */
const isAway = (status: number) => status === 404 || (status >= 502 && status <= 504) || (status >= 520 && status <= 530);

/** Something in between answered, not Cadenza: like no answer at all, so the apps show what they kept and try again. */
const answeredByAnother = (name: EndpointName) =>
  // The proxy may have passed a change on before it gave up.
  onlyReads(name) ? new ApiError("offline", "The Cadenza server isn't responding right now", 0, "try again in a moment") : noAnswer(name);

/** Seconds from a Retry-After header given in seconds; undefined when missing or unreadable. */
function retryAfterHeader(h: string | null): number | undefined {
  if (!h || !/^\s*\d+\s*$/.test(h)) return undefined;
  return Number(h);
}

/** Bearer mode sends no cookies; cookie mode sends the session cookie, also to an API on another origin (split mode). */
function credentialsFor(baseUrl: string, token?: ClientOptions["token"]): RequestCredentials {
  if (token) return "omit";
  return baseUrl ? "include" : "same-origin";
}

/** Whether an error means the session is gone; a 401 from a call that needs no sign-in is a wrong password or code. */
function lostSession(name: EndpointName, err: ApiError): boolean {
  return err.unauthorized && endpointOf(name).auth !== "none";
}

/** Whether a call signs in (a sign-in call needs no session) or signs out, so the session's CSRF value changes. */
function startsOrEndsSession(name: EndpointName): boolean {
  const ep = endpointOf(name);
  return name === "logout" || name === "invite-link-join" || (ep.auth === "none" && ep.path.startsWith("/api/v1/auth/"));
}

/** What one call may pass: path params, a JSON body, a query and an abort signal. */
interface CallParts {
  params?: Record<string, string>;
  body?: unknown;
  query?: object;
  signal?: AbortSignal;
  keepalive?: boolean;
  last?: () => object | undefined;
}

/** One request as sent: the body already encoded, with its content type; a file takes as long as it takes. */
type RequestParts = Omit<CallParts, "body" | "last"> & {
  body?: BodyInit;
  contentType?: string;
  unlimited?: boolean;
  last?: () => RequestInit;
};

/** same: whether the session is still the one it was asked under, given whether the server took it for signed in. */
type SentParts = RequestParts & { same: (accepted: boolean) => boolean; fetch: RequestSession["fetch"] };

/**
 * The session a browser is signed in with, by its CSRF value, which each change carries; askMe calls "me", whose answer
 * is learned. The browser adds whatever session it has by then, also one another tab started for somebody else.
 */
function csrfKeeper(opts: ClientOptions, baseUrl: string, askMe: () => Promise<{ owner_id?: string }>) {
  // A web app on another origin than the API can't read its CSRF cookie, nor can one that WebKit opened by a bare IPv6
  // address, so it keeps the value /api/v1/me returned.
  let learned: string | undefined;
  /** Whose session it was when the server last said so. */
  let known: { session: string; owner: string } | undefined;
  /** Goes up with each sign-in and sign-out of this page. */
  let turn = 0;
  /** Another session than the known one is the same person's again, or nothing is sent. */
  const samePerson = async (session: string): Promise<void> => {
    if (!known || known.session === session) return;
    const was = known;
    const { owner_id } = await askMe();
    if (owner_id === was.owner && opts.csrf?.() === session) return;
    // This page is still the other person's.
    known = was;
    throw someoneElse();
  };
  const valueFor = async (name: EndpointName): Promise<string | undefined> => {
    if (opts.token || endpointOf(name).method === "GET") return undefined;
    const fromCookie = opts.csrf?.();
    if (fromCookie) {
      // Sign out means this browser, whoever is signed in by then.
      if (endpointOf(name).auth !== "none" && name !== "logout") await samePerson(fromCookie);
      return fromCookie;
    }
    // The cookie is out of reach, or there is none. Calls that need no sign-in are not checked; every other change is,
    // also the ones under /api/v1/auth/ (adding a passkey, signing out).
    if ((baseUrl || opts.csrf) && !learned && endpointOf(name).auth !== "none") {
      const was = known;
      // Signed out: the change itself gets the server's answer.
      await askMe().catch(() => undefined);
      if (was && known && known.owner !== was.owner && name !== "logout") {
        [known, learned] = [was, undefined]; // this page is still the other person's
        throw someoneElse();
      }
    }
    return learned;
  };
  const forget = () => {
    learned = undefined;
  };
  /** The server said who is signed in. */
  const heard = (me: { csrf?: string; owner_id?: string }) => {
    learned = me.csrf || undefined;
    const session = opts.csrf?.() || learned;
    if (me.owner_id) known = session ? { session, owner: me.owner_id } : undefined;
  };
  /** After a sign-in or a sign-out nobody is known until the server says who. */
  const changed = (done: boolean) => {
    learned = undefined;
    if (!done) return;
    known = undefined;
    turn++;
  };
  /** Tells later whether the session is still the one it is now, or has ended with none after it. */
  const sameSession = (): SentParts["same"] => {
    const at = turn;
    const session = opts.csrf?.();
    const mark = opts.signIn?.();
    return (accepted) => {
      const now = opts.csrf?.();
      const [was, is] = session || now ? [session, now] : [mark, opts.signIn?.()];
      // Asked without one: a server that accepts it gives the browser the value it lacked; one it refuses came since.
      return at === turn && (!is || (was ? is === was : accepted));
    };
  };
  return { valueFor, forget, heard, changed, sameSession };
}

/** What a call that worked gave back; undefined when the server had nothing to say. */
async function readOutput<N extends EndpointName>(name: N, res: globalThis.Response): Promise<Output<N>> {
  const text = await res.text().catch((err: unknown) => {
    throw isAbort(err) ? err : noAnswer(name);
  });
  if (!text) return undefined as Output<N>;
  try {
    return JSON.parse(text) as Output<N>;
  } catch {
    throw answeredByAnother(name);
  }
}

/** Looked up as it is called: a test may replace it. */
const plainFetch: typeof fetch = (input, init) => globalThis.fetch(input, init);

/** The first response from another origin can ask the app to name its author support. */
function authorCalls(opts: ClientOptions, request: <N extends EndpointName>(name: N, parts: RequestParts) => Promise<Output<N>>) {
  let saysAuthors = opts.showsAuthors === "always";

  async function call<N extends EndpointName>(name: N, ...args: CallArgs<N>): Promise<Output<N>> {
    const o = (args[0] ?? {}) as CallParts;
    const json = endpointOf(name).method !== "GET" && o.body !== undefined;
    const encoded = (more?: object) => (json ? JSON.stringify(more ? { ...(o.body as object), ...more } : o.body) : undefined);
    const last = o.last && (() => ({ body: encoded(o.last?.()) }));
    const send = () => request(name, { ...o, body: encoded(), contentType: json ? "application/json" : undefined, last });
    const said = saysAuthors;
    try {
      return await send();
    } catch (e) {
      if (said || opts.showsAuthors !== "asked" || !(e instanceof ApiError) || e.reason !== "needs_update") throw e;
      saysAuthors = true;
      return send();
    }
  }

  return { call, shows: (name: EndpointName) => saysAuthors && NEEDS_AUTHORS.has(name) };
}

function bearerHeaders(token?: string | null): Record<string, string> {
  return token ? { Authorization: `Bearer ${token}` } : {};
}

function shownFeatures(name: EndpointName, authors: boolean, drawings: boolean, templates: boolean) {
  const content = name === "thread-view" || name === "library";
  return [authors && "authors", content && drawings && "drawings", content && templates && "templates"].filter(Boolean).join(",");
}

function initOf(name: EndpointName, o: RequestParts, headers: Record<string, string>, credentials: RequestCredentials): RequestInit {
  const { body, signal } = o;
  const keepalive = o.keepalive && typeof body === "string" && body.length <= KEEPALIVE_CHARS;
  return { method: endpointOf(name).method, headers, body, signal, ...(keepalive ? { keepalive } : {}), credentials };
}

/** Whether a change asks if the server is there when the device says it is offline. A page that goes away has no time to. */
const asksFirst = (name: EndpointName, o: RequestParts) => !o.keepalive && changes(name);

/** A client for the calls known here. The web app starts with it; everything else takes the one with every call (everyCall.ts). */
export function createClient(opts: ClientOptions = {}): Client {
  const baseUrl = (opts.baseUrl ?? "").replace(/\/+$/, "");

  const url = (name: EndpointName, params?: Record<string, string>, query?: object) =>
    baseUrl + fillPath(endpointOf(name).path, params) + queryString(query);

  const csrf = csrfKeeper(opts, baseUrl, () => call("me"));

  let templates = false;
  let acceptsDrawings = opts.showsAuthors !== "asked";
  const { call, shows } = authorCalls(opts, request);
  const inTurn = inTurns();

  async function request<N extends EndpointName>(name: N, o: RequestParts): Promise<Output<N>> {
    const [session, same] = [opts.session?.(), csrf.sameSession()];
    const sent: SentParts = {
      ...o,
      fetch: session?.fetch ?? ((input, init, last) => (opts.fetch ?? plainFetch)(input, { ...init, ...last?.() })),
      same: (accepted: boolean) => same(accepted) && (session?.still() ?? true),
    };
    const headers: Record<string, string> = { Accept: "application/json", ...bearerHeaders(opts.token?.()) };
    if (o.contentType) headers["Content-Type"] = o.contentType;
    const features = shownFeatures(name, shows(name), !!opts.showsDrawings && acceptsDrawings, templates);
    if (features) headers[SHOWS_HEADER] = features;
    if (opts.beforeRead && endpointOf(name).method === "GET" && name !== "events" && name !== "version") await opts.beforeRead();
    const csrfValue = await csrf.valueFor(name);
    if (csrfValue) headers[CSRF_HEADER] = csrfValue;
    if (o.unlimited) return exchange(name, sent, headers);
    const once = () => inTime(name, (signal) => exchange(name, { ...sent, signal }, headers), o.signal);
    if (!changes(name)) return once();
    const may = () => {
      if (!sent.same(true)) throw someoneElse();
    };
    return inTurn(o.params?.id ?? name, once, may, o.signal);
  }

  /** Sends one request and reads its answer. */
  async function exchange<N extends EndpointName>(name: N, o: SentParts, headers: Record<string, string>): Promise<Output<N>> {
    const cut = !!opts.noWay?.();
    const credentials = credentialsFor(baseUrl, opts.token);
    if (!cut && asksFirst(name, o) && opts.offline?.() && !(await answers(o, url("version"), credentials))) throw neverLeft(name);
    const last = lastWord(o.last);
    let res: globalThis.Response;
    try {
      res = await o.fetch(url(name, o.params, o.query), initOf(name, o, headers, credentials), last.say);
    } catch (err) {
      last.rethrow();
      if (isAbort(err)) throw err;
      throw cut && opts.noWay?.() ? neverLeft(name) : noAnswer(name);
    }
    if (startsOrEndsSession(name)) csrf.changed(res.ok);
    if (!res.ok) {
      const err = await errorFromResponse(res);
      // What an earlier session is told says nothing about the one that is signed in now.
      if (lostSession(name, err)) {
        err.earlier = !o.same(false);
        if (!err.earlier) {
          csrf.forget();
          opts.onUnauthorized?.();
        }
      }
      throw err.kind === "http" && isAway(err.status) ? answeredByAnother(name) : err;
    }
    const out = await readOutput(name, res);
    if (name === "version" && opts.showsDrawings) templates = !!(out as Output<"version">)?.features?.includes("templates");
    if (name === "version" && opts.showsAuthors === "asked") acceptsDrawings = !!(out as Output<"version">)?.features?.includes("drawings");
    if (name === "me" && out && o.same(true)) csrf.heard(out as { csrf?: string; owner_id?: string });
    return out;
  }

  const send = <N extends EndpointName>(name: N, file: Blob, contentType: string, query?: CallOptions<N>["query"]) =>
    request<N>(name, { body: file, contentType, query, unlimited: true });

  return { baseUrl, call, url: url as Client["url"], authHeaders: () => bearerHeaders(opts.token?.()), send };
}
