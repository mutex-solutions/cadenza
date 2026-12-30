/**
 * A made-up server for tests of the screens about keys, in a component test or a real browser. Its computer signs as a
 * real one does, with the examples' key, so the screens' own checks and sealing run. It can lie as well.
 */
import { getPublicKey, hashes, sign } from "@noble/ed25519";
import { sha256, sha512 } from "@noble/hashes/sha2.js";
import { bytesToHex, hexToBytes } from "@noble/hashes/utils.js";
import type { KeyHelperRow, KeyRequestRow, KeyRun } from "@cadenza/app-transport/keysApi";
import vectors from "../testdata/vectors.json" with { type: "json" };
import { toBase64, utf8 } from "../text.ts";
import type { KeyRequest, Pin } from "../types.ts";
import { keyChecks } from "../wire.ts";

hashes.sha512 = sha512;
const { account, machine, server } = vectors.request_fields;
export const stubPlace = { account, machine, server };
const HONEST = hexToBytes(vectors.helper_seed_hex);
/** What a device keeps of the stub's computer once a person compared its words. */
export const stubPin: Pin = { pub: getPublicKey(HONEST), server, name: "Studio", user: vectors.words_user };
/** The server's own key: it signs everything rightly, but it is not the computer's. */
const LIAR = new Uint8Array(32).fill(7);

type Asked = Partial<Omit<KeyRequest, "key">>;
interface Reply {
  status: number;
  body: unknown;
}
const ok = (body: unknown): Reply => ({ status: 200, body });
const no = (status: number, kind: string): Reply => ({ status, body: { error: { kind, message: "The stub says no." } } });

const signed = (kind: "request" | "pair", body: string, seed: Uint8Array) => toBase64(sign(utf8(`cadenza key ${kind} v2\n${body}`), seed));
const helperOf = (seed: Uint8Array) => bytesToHex(sha256(getPublicKey(seed)).subarray(0, 8));

function requestOf(change: Asked, seed: Uint8Array, key = vectors.request_fields.key) {
  const body = JSON.stringify({ ...vectors.request_fields, ...change, helper: helperOf(seed), key });
  return { request: body, sig: signed("request", body, seed), helper_id: helperOf(seed) };
}

export const gitHub: Asked = {
  name: "github",
  method: "fill",
  site: "https://github.com",
  fields: [
    { name: "login_field", kind: "username", label: "Username or email address" },
    { name: "password", kind: "password", label: "Password" },
  ],
  submit: "send",
  argv: [],
  program: "",
  folder: "",
  why: "Open the pull request for the new menu.",
};
export const gitHubCode: Asked = { ...gitHub, fields: [{ name: "otp", kind: "otp", label: "Code" }] };
export const gitHubPasskey: Asked = { ...gitHub, submit: "", fields: [{ name: "", kind: "passkey", label: "Passkey" }] };

export class KeyStub {
  readonly rows: KeyRequestRow[] = [];
  readonly helpers: KeyHelperRow[] = [];
  /** Everything a screen sent about keys, in order. */
  readonly sent: { method: string; path: string; body: unknown }[] = [];
  private readonly asked = new Map<string, Asked>();
  private count = 0;

  /** now: in seconds. */
  constructor(private readonly now = () => Math.floor(Date.now() / 1000)) {}

  /** A computer that was paired. The first one is the one that asks. */
  computer(change: Partial<KeyHelperRow> = {}, seed = HONEST): KeyHelperRow {
    const at = change.machine ?? machine;
    const helper = helperOf(seed);
    const say = { v: 2, op: "pair", server, account, machine: at, user: vectors.words_user, helper };
    const statement = JSON.stringify({ ...say, public: toBase64(getPublicKey(seed)), os: "linux", at: this.now() });
    const row = {
      machine: at,
      name: "Studio",
      helper_id: helper,
      state: "allowed",
      round: 1,
      statement,
      sig: signed("pair", statement, seed),
    };
    this.helpers.push({ ...row, ...change });
    return this.helpers.at(-1)!;
  }

  /** The computer asks. row: how the request stands meanwhile. */
  ask(change: Asked = {}, row: Partial<KeyRequestRow> = {}): KeyRequestRow {
    const id = `kr_${String.fromCharCode(97 + (this.count++ % 26)).repeat(26)}`;
    const now = row.asked ?? this.now();
    const code = change.fields?.[0]?.kind === "otp";
    // A command of the system's, unless the test says otherwise.
    const [name] = change.argv ?? vectors.request_fields.argv;
    const file = name ? { program: change.argv ? `/usr/bin/${name}` : vectors.request_fields.program, system: !change.program } : {};
    const full: Asked = { duration: 0, agent: "claude-code", ...file, ...change, id, asked: now, deadline: now + (code ? 120 : 600) };
    this.asked.set(id, full);
    const open = { state: "waiting", result: "", mine: false, given: 0, duration: 0, until: 0, closed: 0 };
    const made = { id, machine, name: "Studio", removed: false, ...requestOf(full, HONEST), ...open, asked: now };
    this.rows.push({ ...made, confirmed: 0, unknown: 0, did_not_run: 0, runs: [], ...row });
    return this.rows.at(-1)!;
  }

  run(row: KeyRequestRow, change: Partial<KeyRun> = {}): void {
    const { argv = [], program = "", folder = "" } = this.asked.get(row.id)!;
    const run = { kind: "auto", at: row.given, reported: row.given, launched: true, result: "worked", code: 0, reason: "", page: "" };
    row.runs.push({ attempt: row.runs.length + 1, ...run, submitted: false, argv, program, folder, cut: false, ...change });
    const { result, launched } = row.runs.at(-1)!;
    if (result === "did_not_run") row.did_not_run++;
    else if (launched) row.confirmed++;
    else row.unknown++;
  }

  /** From now on the server puts its own lock in place of the computer's: under the old signature, or signed anew as another computer. */
  swapLock(row: KeyRequestRow, how: "same signature" | "own signature"): void {
    const other = toBase64(new Uint8Array(vectors.public_len).fill(9));
    const mine = requestOf(this.asked.get(row.id)!, LIAR, other);
    if (how === "own signature") Object.assign(row, mine);
    else row.request = row.request.replace(vectors.request_fields.key, other);
  }

  /** The server stands in for the computer itself, before anybody compared it. */
  swapComputer(row: KeyHelperRow): void {
    this.helpers.splice(this.helpers.indexOf(row), 1);
    this.computer({ machine: row.machine, name: row.name, state: row.state }, LIAR);
  }

  /** Undefined: not about keys. */
  answer(method: string, path: string, body?: unknown): Reply | undefined {
    const [, what, id, act] = /^\/api\/v1\/key-(helpers|requests)(?:\/([^/]+))?(?:\/(\w+))?$/.exec(path) ?? [];
    if (!what) return undefined;
    if (method !== "GET") this.sent.push({ method, path, body });
    if (!id) return ok(what === "helpers" ? { helpers: this.helpers } : { requests: this.rows });
    if (what === "helpers") return this.decide(id, method === "DELETE" ? "remove" : act!, body as { helper: string; round: number });
    const row = this.rows.find((r) => r.id === id);
    if (!row) return no(404, "not_found");
    if (act) this.change(row, act, body as { duration: number });
    return ok(act ? { state: row.state } : row);
  }

  private decide(id: string, act: string, body?: { helper: string; round: number }): Reply {
    const computer = this.helpers.find((h) => h.machine === id);
    if (!computer) return no(404, "not_found");
    if (body && (body.helper !== computer.helper_id || body.round !== computer.round)) return no(409, "conflict");
    computer.state = { approve: "allowed", block: "blocked", nomatch: "nomatch", remove: "removed" }[act]!;
    computer.round++;
    return ok({ state: computer.state });
  }

  private change(row: KeyRequestRow, act: string, body: { duration: number }): void {
    const now = this.now();
    if (act === "answer") {
      const { duration } = body;
      Object.assign(row, { state: duration ? "live" : "sent", mine: true, given: now, duration, until: duration && now + duration });
    } else Object.assign(row, { state: "closed", result: { stop: "stopped", done: "done" }[act] ?? "refused", closed: now });
  }
}

/** Whether a device that compared the words lets this through. */
export const passes = (row: KeyRequestRow): boolean =>
  keyChecks.checkRequest(row.request, row.sig, stubPin, { account, machine, id: row.id }, row.asked).ok;
