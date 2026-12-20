import { endpoints, type EndpointName, type EndpointQueries, type EndpointTypes, type ErrorBody } from "./api.gen.ts";

/** Names of the `{param}` parts of a path, e.g. "/api/v1/threads/{id}" -> "id". */
type ParamNames<P extends string> = P extends `${string}{${infer Name}}${infer Rest}` ? Name | ParamNames<Rest> : never;

type PathOf<N extends EndpointName> = (typeof endpoints)[N]["path"];
export type Input<N extends EndpointName> = EndpointTypes[N]["input"];
export type Output<N extends EndpointName> = EndpointTypes[N]["output"];

type ParamsArg<N extends EndpointName> = [ParamNames<PathOf<N>>] extends [never]
  ? { params?: undefined }
  : { params: Record<ParamNames<PathOf<N>>, string> };

type BodyArg<N extends EndpointName> = [Input<N>] extends [void] ? { body?: undefined } : { body: Input<N> };

type QueryValues = Record<string, string | number | boolean | undefined>;

/** The query string an endpoint takes: its type from the spec, or plain values. */
type Query<N extends EndpointName> = N extends keyof EndpointQueries ? EndpointQueries[N] : QueryValues;

/**
 * Options for one call: path params, query string and JSON body, as the endpoint needs.
 */
type CallOptions<N extends EndpointName> = ParamsArg<N> &
  BodyArg<N> & {
    query?: Query<N>;
    signal?: AbortSignal;
  };

/** Every option is optional for endpoints with no params and no body. */
type CallArgs<N extends EndpointName> = [ParamNames<PathOf<N>>] extends [never]
  ? [Input<N>] extends [void]
    ? [opts?: CallOptions<N>]
    : [opts: CallOptions<N>]
  : [opts: CallOptions<N>];

/** An error from the server ({error: {kind, message, fix}}) or from the network. */
export class ApiError extends Error {
  readonly kind: string;
  readonly fix: string | undefined;
  /** HTTP status; 0 when the server could not be reached. */
  readonly status: number;
  /** Existing artifact a conflict is about, when the server names one. */
  readonly artifactId: string | undefined;
  /** Seconds to wait before trying again, after a rate limit (429). */
  readonly retryAfter: number | undefined;

  constructor(kind: string, message: string, status: number, fix?: string, artifactId?: string, retryAfter?: number) {
    super(message);
    this.name = "ApiError";
    this.kind = kind;
    this.status = status;
    this.fix = fix;
    this.artifactId = artifactId;
    this.retryAfter = retryAfter;
  }

  /** True when too many tries were made for now; retryAfter says how long to wait. */
  get rateLimited(): boolean {
    return this.status === 429 || this.kind === "rate_limited";
  }

  /** True when the caller is not logged in, or the login has expired. */
  get unauthorized(): boolean {
    return this.status === 401 || this.kind === "unauthorized";
  }

  /** True when the server could not be reached at all. */
  get offline(): boolean {
    return this.status === 0;
  }
}

export interface ClientOptions {
  /** Server address, e.g. "https://cadenza.example.com". Empty means the same origin (web app). */
  baseUrl?: string;
  /**
   * Bearer mode (Android): returns the login token. Leave it out for cookie
   * mode (web), where the browser sends the cadenza_session cookie.
   */
  token?: () => string | null | undefined;
  /** fetch to use; defaults to the global fetch. */
  fetch?: typeof fetch;
  /** Called after any 401, e.g. to show the login screen. */
  onUnauthorized?: () => void;
  /**
   * Cookie mode: returns the CSRF value the server set (the cadenza_csrf
   * cookie). It is sent with every change, which the server requires when
   * the session cookie signs the request.
   */
  csrf?: () => string | null | undefined;
}

/**
 * The header that carries the CSRF value.
 */
const CSRF_HEADER = "X-Cadenza-CSRF";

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
  /**
   * Calls an endpoint whose body is a raw file rather than JSON (an account
   * import's .zip), with the same credentials and CSRF value as `call`.
   */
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
    return new ApiError(e.kind || "error", e.message, res.status, e.fix || undefined, e.artifact_id || undefined, wait);
  }
  if (res.status === 429) {
    // A proxy in front of the server (Cloudflare) limits too, with its own body.
    const secs = wait ?? 60;
    return new ApiError("rate_limited", "too many attempts", 429, `try again in ${secs} s`, undefined, secs);
  }
  const version = res.headers.get("Cadenza-Server-Version");
  if (res.status === 404 && version) {
    // A Cadenza server that doesn't know the /api paths is older than this
    // app (v0.2.9 moved the API under /api): say so instead of a bare 404.
    const v = /^\d/.test(version) ? ` (v${version})` : "";
    return new ApiError("server_outdated", `this server runs an older Cadenza${v}`, 404, "update the server to use this app");
  }
  return new ApiError(res.status === 401 ? "unauthorized" : "http", `The server answered ${res.status}`, res.status);
}

/** Seconds from a Retry-After header given in seconds; undefined when missing or unreadable. */
function retryAfterHeader(h: string | null): number | undefined {
  if (!h || !/^\s*\d+\s*$/.test(h)) return undefined;
  return Number(h);
}

/**
 * Which cookies a call sends: none in Bearer mode; in cookie mode the
 * session cookie, also to an API on another origin (split mode, ADR-0020),
 * which allows the web app's origin with credentials.
 */
function credentialsFor(baseUrl: string, token?: ClientOptions["token"]): RequestCredentials {
  if (token) return "omit";
  return baseUrl ? "include" : "same-origin";
}

/**
 * Whether an error means the session is gone. A 401 from a call that needs
 * no sign-in is a wrong password, code or link: the form that sent it shows it.
 */
function lostSession(name: EndpointName, err: ApiError): boolean {
  return err.unauthorized && endpoints[name].auth !== "none";
}

/** Whether a call signs in (a sign-in call needs no session) or signs out, so the session's CSRF value changes. */
function startsOrEndsSession(name: EndpointName): boolean {
  const ep = endpoints[name];
  return name === "logout" || (ep.auth === "none" && ep.path.startsWith("/api/v1/auth/"));
}

/** What one call may pass: path params, a JSON body, a query and an abort signal. */
interface CallParts {
  params?: Record<string, string>;
  body?: unknown;
  query?: object;
  signal?: AbortSignal;
}

/** One request as sent: the body already encoded, with its content type. */
type RequestParts = Omit<CallParts, "body"> & { body?: BodyInit; contentType?: string };

export function createClient(opts: ClientOptions = {}): Client {
  const baseUrl = (opts.baseUrl ?? "").replace(/\/+$/, "");
  const doFetch = opts.fetch ?? ((input: RequestInfo | URL, init?: RequestInit) => globalThis.fetch(input, init));

  const authHeaders = (): Record<string, string> => {
    const t = opts.token?.();
    return t ? { Authorization: `Bearer ${t}` } : {};
  };

  const url = (name: EndpointName, params?: Record<string, string>, query?: object) =>
    baseUrl + fillPath(endpoints[name].path, params) + queryString(query);

  // The CSRF value /api/v1/me returned: a web app on another origin than the API
  // can't read the API's cookie, so it keeps the value in memory instead.
  let learnedCsrf: string | undefined;
  const csrfFor = async (name: EndpointName): Promise<string | undefined> => {
    if (opts.token || endpoints[name].method === "GET") return undefined;
    const fromCookie = opts.csrf?.();
    if (fromCookie) return fromCookie;
    // Only an API on another origin keeps its cookie out of reach. Calls that
    // need no sign-in are not checked; every other change is, also the ones
    // under /api/v1/auth/ (adding a passkey, signing out).
    if (baseUrl && !learnedCsrf && endpoints[name].auth !== "none") {
      try {
        await call("me");
      } catch {
        // signed out: the change itself gets the server's answer
      }
    }
    return learnedCsrf;
  };

  async function call<N extends EndpointName>(name: N, ...args: CallArgs<N>): Promise<Output<N>> {
    const o = (args[0] ?? {}) as CallParts;
    const json = endpoints[name].method !== "GET" && o.body !== undefined;
    return request(name, { ...o, body: json ? JSON.stringify(o.body) : undefined, contentType: json ? "application/json" : undefined });
  }

  async function request<N extends EndpointName>(name: N, o: RequestParts): Promise<Output<N>> {
    const ep = endpoints[name];
    const headers: Record<string, string> = { Accept: "application/json", ...authHeaders() };
    const body = o.body;
    if (o.contentType) headers["Content-Type"] = o.contentType;
    const csrf = await csrfFor(name);
    if (csrf) headers[CSRF_HEADER] = csrf;
    let res: globalThis.Response;
    try {
      res = await doFetch(url(name, o.params, o.query), {
        method: ep.method,
        headers,
        body,
        signal: o.signal,
        credentials: credentialsFor(baseUrl, opts.token),
      });
    } catch (err) {
      if (err instanceof DOMException && err.name === "AbortError") throw err;
      throw new ApiError("offline", "Can't reach the Cadenza server. Check your connection.", 0);
    }
    // Signing in or out starts a new session, with a new CSRF value.
    if (startsOrEndsSession(name)) learnedCsrf = undefined;
    if (!res.ok) {
      const err = await errorFromResponse(res);
      if (lostSession(name, err)) {
        learnedCsrf = undefined;
        opts.onUnauthorized?.();
      }
      throw err;
    }
    const text = await res.text();
    if (!text) return undefined as Output<N>;
    const out = JSON.parse(text) as Output<N>;
    if (name === "me") learnedCsrf = (out as { csrf?: string }).csrf || undefined;
    return out;
  }

  const send = <N extends EndpointName>(name: N, file: Blob, contentType: string, query?: CallOptions<N>["query"]) =>
    request<N>(name, { body: file, contentType, query });

  return { baseUrl, call, url: url as Client["url"], authHeaders, send };
}
