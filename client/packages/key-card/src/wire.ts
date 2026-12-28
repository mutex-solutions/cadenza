/**
 * Reading what a computer's helper signed. A message is written again by hand and has to come out the same, byte for
 * byte: this order of keys, no spaces, and only two letters escaped. So nobody can hide a second meaning in it.
 */
import { hashes, verify } from "@noble/ed25519";
import { sha256, sha512 } from "@noble/hashes/sha2.js";
import { bytesToHex } from "@noble/hashes/utils.js";
import { fromBase64, isPlain, isReadable, toBase64, utf8 } from "./text.ts";
import type { Checked, CheckedPair, Expected, KeyCrypto, KeyPair, KeyRequest, Pin, Row } from "./types.ts";

hashes.sha512 = sha512;

const suite = "xwing-hkdf256-chacha20poly1305";
const maxBody = 4096;
const maxSays = 200;
const maxLabel = 60;
const maxSeconds = 600;
/** How far a computer's clock may be ahead of this device's, in seconds. */
const maxAhead = 120;
const requestKeySize = 1216;
const publicKeySize = 32;

/** What a message is refused for before anybody looks at who signed it. */
type Refusal = "update" | "malformed";
type Raw = Record<string, unknown>;

/** A message as it came, if it says of itself what this version knows. */
function look(body: string, says: Raw): Raw | Refusal {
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
  must(typeof value === "string" && isReadable(value, limit));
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

const quoted = (text: string) => `"${text.replaceAll("\\", "\\\\").replaceAll('"', '\\"')}"`;

const writeRequest = (r: KeyRequest) =>
  `{"v":${r.v},"kind":${quoted(r.kind)},"id":${quoted(r.id)},"server":${quoted(r.server)},"account":${quoted(r.account)}` +
  `,"machine":${quoted(r.machine)},"helper":${quoted(r.helper)},"profile":${quoted(r.profile)},"address":${quoted(r.address)}` +
  `,"methods":[${r.methods.map(quoted).join(",")}]` +
  `,"fields":[${r.fields.map((f) => `{"name":${quoted(f.name)},"label":${quoted(f.label)}}`).join(",")}]` +
  `,"asked":${r.asked},"deadline":${r.deadline},"admin":${quoted(r.admin)},"suite":${quoted(r.suite)},"key":${quoted(toBase64(r.key))}` +
  `,"says_agent":${quoted(r.saysAgent)},"says_task":${quoted(r.saysTask)},"says_why":${quoted(r.saysWhy)}}`;

const writePair = (p: KeyPair) =>
  `{"v":1,"op":"pair","server":${quoted(p.server)},"account":${quoted(p.account)},"machine":${quoted(p.machine)}` +
  `,"user":${quoted(p.user)},"helper":${quoted(p.helper)},"public":${quoted(toBase64(p.public))},"os":${quoted(p.os)},"at":${p.at}}`;

const isHelper = (value: unknown): value is string => typeof value === "string" && /^[0-9a-f]{16}$/.test(value);

/** The name of the helper with this public key. */
const helperOf = (pub: Uint8Array) => bytesToHex(sha256(pub).subarray(0, 8));

function parseRequest(raw: Raw, body: string): KeyRequest | undefined {
  try {
    const { helper, admin } = raw;
    must(utf8(body).length <= maxBody && isHelper(helper));
    must(admin === "no" || admin === "unknown" || admin === "yes");
    const fields = list(raw.fields).map((field) => {
      const { name, label } = field as Raw;
      return { name: plain(name), label: readable(label, maxLabel) };
    });
    const request: KeyRequest = {
      v: 1,
      kind: "key",
      id: plain(raw.id),
      server: plain(raw.server),
      account: plain(raw.account),
      machine: plain(raw.machine),
      helper,
      profile: plain(raw.profile),
      address: plain(raw.address),
      methods: list(raw.methods).map(plain),
      fields,
      asked: count(raw.asked),
      deadline: count(raw.deadline),
      admin,
      suite,
      key: bytes(raw.key, requestKeySize),
      saysAgent: readable(raw.says_agent, maxSays),
      saysTask: readable(raw.says_task, maxSays),
      saysWhy: readable(raw.says_why, maxSays),
    };
    const seconds = request.deadline - request.asked;
    must(fields.length === 1 && seconds > 0 && seconds <= maxSeconds);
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
    return verify(signature, utf8(`cadenza key ${kind} v1\n${body}`), pub);
  } catch {
    return false; // a signature or a key of another size
  }
}

const lookAtRequest = (body: string) => look(body, { v: 1, kind: "key", suite });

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
  const raw = look(body, { v: 1, op: "pair" });
  if (typeof raw === "string") return { ok: false, why: raw };
  const pair = parsePair(raw, body);
  if (!pair) return { ok: false, why: "malformed" };
  if (!isSigned(pair.public, "pair", body, sig)) return { ok: false, why: "signature" };
  if (pair.account !== expected.account || pair.machine !== expected.machine) return { ok: false, why: "changed" };
  return { ok: true, pair };
}

/** Only the checks, for an app that seals nothing: the sealing library is not in its code then. */
export const keyChecks: Omit<KeyCrypto, "sealAnswer"> = { checkRequest, checkPair };
