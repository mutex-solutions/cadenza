/**
 * Reading what a computer's helper signed. A message is written again by hand and has to come out the same, byte for
 * byte: this order of keys, no spaces, and tabs and line feeds escaped. So nobody can hide a second meaning in it.
 */
import { hashes, verify } from "@noble/ed25519";
import { sha256, sha512 } from "@noble/hashes/sha2.js";
import { bytesToHex } from "@noble/hashes/utils.js";
import { canonicalIPv6, readFields, validPlan } from "./fields.ts";
import { fromBase64, isArgument, isPathText, isPlain, isWords, toBase64, utf8 } from "./text.ts";
import type { Checked, CheckedPair, Expected, KeyCrypto, KeyPair, KeyRequest, Pin, Row } from "./types.ts";

hashes.sha512 = sha512;

const suite = "xwing-hkdf256-chacha20poly1305";
const maxBody = 16384;
const maxSays = 200;

const maxSeconds = 600;
/** How far a computer's clock may be ahead of this device's, in seconds. */
const maxAhead = 120;
const requestKeySize = 1216;
const publicKeySize = 32;

/** What a message is refused for before anybody looks at who signed it. */
type Refusal = "update" | "malformed";
type Raw = Record<string, unknown>;

/** A message as it came, if it says of itself what this version knows. Its length comes first: nothing works on a long one. */
function look(body: string, says: Raw): Raw | Refusal {
  if (body.length > maxBody || utf8(body).length > maxBody) return "malformed";
  let raw: unknown;
  try {
    raw = JSON.parse(body);
  } catch {
    return "malformed";
  }
  if (typeof raw !== "object" || raw === null || Array.isArray(raw)) return "malformed";
  const message = raw as Raw;
  return Object.entries(says).every(([key, value]) => message[key] === value) ? message : "update";
}

// Each gives the value back or throws; whoever calls them refuses the whole message then.
function must(ok: boolean): asserts ok {
  if (!ok) throw new Error("malformed");
}

function plain(value: unknown): string {
  must(typeof value === "string" && isPlain(value));
  return value;
}

function readable(value: unknown, limit: number): string {
  must(typeof value === "string" && isPathText(value, limit));
  return value;
}

function words(value: unknown): string {
  must(typeof value === "string" && isWords(value, maxSays));
  return value;
}

function argument(value: unknown): string {
  must(typeof value === "string" && isArgument(value, 8192));
  return value;
}

function yesNo(value: unknown): boolean {
  must(typeof value === "boolean");
  return value;
}

function count(value: unknown): number {
  must(typeof value === "number" && Number.isSafeInteger(value) && value >= 0);
  return value;
}

function bytes(value: unknown, size: number): Uint8Array {
  const read = typeof value === "string" ? fromBase64(value) : undefined;
  must(read?.length === size);
  return read;
}

function list(value: unknown): unknown[] {
  must(Array.isArray(value));
  return value;
}

const quoted = (value: string) => JSON.stringify(value);
const writeRequest = (r: KeyRequest) => JSON.stringify({ ...r, key: toBase64(r.key) });

const writePair = (p: KeyPair) =>
  `{"v":2,"op":"pair","server":${quoted(p.server)},"account":${quoted(p.account)},"machine":${quoted(p.machine)}` +
  `,"user":${quoted(p.user)},"helper":${quoted(p.helper)},"public":${quoted(toBase64(p.public))},"os":${quoted(p.os)},"at":${p.at}}`;

const isHelper = (value: unknown): value is string => typeof value === "string" && /^[0-9a-f]{16}$/.test(value);

/** The name of the helper with this public key. */
const helperOf = (pub: Uint8Array) => bytesToHex(sha256(pub).subarray(0, 8));

function parseRequest(raw: Raw, body: string): KeyRequest | undefined {
  try {
    const { helper, method, duration } = raw;
    must(isHelper(helper));
    must(method === "env" || method === "stdin" || method === "fill");
    must(duration === 0 || duration === 900 || duration === 3600 || duration === 86400);
    const argv = list(raw.argv).map(argument);
    const vars = list(raw.vars).map(argument);
    must([...argv, ...vars].reduce((n, arg) => n + 1 + utf8(arg).length, 0) <= 8192);
    const request: KeyRequest = {
      v: 2,
      kind: "key",
      id: plain(raw.id),
      server: plain(raw.server),
      account: plain(raw.account),
      machine: plain(raw.machine),
      helper,
      agent: words(raw.agent),
      session: plain(raw.session),
      asked: count(raw.asked),
      deadline: count(raw.deadline),
      name: plain(raw.name),
      method,
      site: plain(raw.site),
      fields: readFields(raw.fields),
      submit: plain(raw.submit),
      duration,
      why: words(raw.why),
      argv,
      program: readable(raw.program, maxBody),
      folder: readable(raw.folder, maxBody),
      vars,
      system: yesNo(raw.system),
      swap: yesNo(raw.swap),
      unlocked: yesNo(raw.unlocked),
      keeps: yesNo(raw.keeps),
      settings: yesNo(raw.settings),
      input: yesNo(raw.input),
      suite,
      key: bytes(raw.key, requestKeySize),
    };
    const seconds = request.deadline - request.asked;
    must(seconds > 0 && seconds <= maxSeconds && /^[A-Za-z_][A-Za-z0-9_]{0,63}$/.test(request.name));
    must(validPlan(request) && [request.id, request.account, request.machine, request.session].every(Boolean));
    const origin = /^https:\/\/([a-z0-9._-]+|\[[0-9a-f:]+\])(?::([1-9][0-9]*))?$/.exec(request.server);
    must(!!origin);
    const [, host = "", port] = origin;
    must((!host.startsWith("[") || canonicalIPv6(host.slice(1, -1))) && (!port || (Number(port) <= 65535 && port !== "443")));
    return writeRequest(request) === body ? request : undefined;
  } catch {
    return undefined;
  }
}

function parsePair(raw: Raw, body: string): KeyPair | undefined {
  try {
    const pair: KeyPair = {
      server: plain(raw.server),
      account: plain(raw.account),
      machine: plain(raw.machine),
      user: plain(raw.user),
      helper: plain(raw.helper),
      os: plain(raw.os),
      public: bytes(raw.public, publicKeySize),
      at: count(raw.at),
    };
    must([pair.server, pair.account, pair.machine, pair.user, pair.os].every((text) => text !== ""));
    must(pair.helper === helperOf(pair.public));
    return writePair(pair) === body ? pair : undefined;
  } catch {
    return undefined;
  }
}

/** The kinds of message differ in what is signed in front of them, so none can stand for another. */
function isSigned(pub: Uint8Array, kind: "request" | "pair", body: string, sig: string): boolean {
  const signature = fromBase64(sig);
  if (!signature) return false;
  try {
    return verify(signature, utf8(`cadenza key ${kind} v2\n${body}`), pub);
  } catch {
    return false; // a signature or a key of another size
  }
}

const lookAtRequest = (body: string) => look(body, { v: 2, kind: "key", suite });

/** A request as it is written. Whoever shows it uses checkRequest, which also asks who signed it. */
export function readRequest(body: string): KeyRequest | Refusal {
  const raw = lookAtRequest(body);
  return typeof raw === "string" ? raw : (parseRequest(raw, body) ?? "malformed");
}

/** @internal Exported for its tests. The order matters: what is said about a request depends on the first thing that is wrong with it. */
export function checkRequest(body: string, sig: string, pin: Pin | undefined, expected: Expected, nowSeconds: number): Checked {
  const raw = lookAtRequest(body);
  if (typeof raw === "string") return { ok: false, why: raw };
  if (!pin) return { ok: false, why: "not-paired" };
  if (!isHelper(raw.helper)) return { ok: false, why: "malformed" };
  if (raw.helper !== helperOf(pin.pub)) return { ok: false, why: "changed" };
  if (!isSigned(pin.pub, "request", body, sig)) return { ok: false, why: "signature" };
  const request = parseRequest(raw, body);
  if (!request) return { ok: false, why: "malformed" };
  const { server, account, machine, id } = request;
  if (server !== pin.server || account !== expected.account || machine !== expected.machine || id !== expected.id) {
    return { ok: false, why: "changed" };
  }
  // Asked this way round, a time that is no number is late too.
  const inTime = nowSeconds < request.deadline && request.asked <= nowSeconds + maxAhead;
  return inTime ? { ok: true, request } : { ok: false, why: "late", request };
}

/** @internal Exported for its tests. */
export function checkPair(body: string, sig: string, expected: Row): CheckedPair {
  const raw = look(body, { v: 2, op: "pair" });
  if (typeof raw === "string") return { ok: false, why: raw };
  const pair = parsePair(raw, body);
  if (!pair) return { ok: false, why: "malformed" };
  if (!isSigned(pair.public, "pair", body, sig)) return { ok: false, why: "signature" };
  if (
    pair.account !== expected.account ||
    pair.machine !== expected.machine ||
    (expected.server !== undefined && pair.server !== expected.server)
  )
    return { ok: false, why: "changed" };
  return { ok: true, pair };
}

/** Only the checks, for an app that seals nothing: the sealing library is not in its code then. */
export const keyChecks: Omit<KeyCrypto, "sealAnswer"> = { checkRequest, checkPair };
