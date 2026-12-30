/** A made-up server and device for the tests about keys: its signatures are plain words, so nothing here is real. */
import type { KeyHelperRow, KeyRequestRow, KeyRun } from "@cadenza/app-transport/keysApi";
import { heardFeatures } from "../serverFeatures.ts";
import type { KeyParts, KeyPin, SignedPair, SignedRequest } from "../keys/parts.ts";

/** 14:32 on this device's clock, on 29 December 2026. */
export const NOW = new Date(2026, 11, 29, 14, 32).getTime() / 1000;
const MACHINE = "m_1";

export const signedRequest = (change: Partial<SignedRequest> = {}): SignedRequest => ({
  helper: "h_1",
  agent: "claude-code",
  asked: NOW,
  deadline: NOW + 600,
  name: "GITHUB_TOKEN",
  method: "env",
  site: "",
  fields: [{ name: "GITHUB_TOKEN", kind: "token", label: "GITHUB_TOKEN" }],
  submit: "",
  duration: 0,
  why: "list open pull requests",
  argv: ["gh", "pr", "list"],
  program: "/usr/bin/gh",
  folder: "/home/mai/shop",
  vars: [],
  system: true,
  swap: false,
  unlocked: false,
  keeps: false,
  settings: false,
  input: false,
  ...change,
});

/** A fifteen-minute request near midnight, with the requester's clock a minute ahead. */
export const midnightRequest = (asked: number): SignedRequest =>
  signedRequest({
    asked: asked + 60,
    deadline: asked + 600,
    duration: 900,
    agent: "agent",
    helper: "fixture",
    name: "NAME",
    fields: [{ name: "NAME", kind: "token", label: "Key" }],
    why: "example",
    argv: ["tool"],
    program: "/tool",
    folder: "/",
  });

export const signIn = (change: Partial<SignedRequest> = {}): SignedRequest =>
  signedRequest({
    name: "github",
    method: "fill",
    site: "https://github.com",
    fields: [
      { name: "login_field", kind: "username", label: "Username" },
      { name: "password", kind: "password", label: "Password" },
    ],
    submit: "send",
    argv: [],
    program: "",
    folder: "",
    system: false,
    why: "open the pull request",
    ...change,
  });

export const keyRow = (request: SignedRequest, change: Partial<KeyRequestRow> = {}): KeyRequestRow => ({
  id: "kr_1",
  machine: MACHINE,
  name: "Studio",
  helper_id: request.helper,
  removed: false,
  request: JSON.stringify(request),
  sig: `by ${request.helper}`,
  state: "waiting",
  result: "",
  mine: false,
  asked: request.asked,
  given: 0,
  duration: 0,
  until: 0,
  closed: 0,
  confirmed: 0,
  unknown: 0,
  did_not_run: 0,
  runs: [],
  ...change,
});

export const keyRun = (change: Partial<KeyRun> = {}): KeyRun => ({
  attempt: 1,
  kind: "auto",
  at: NOW,
  reported: NOW,
  launched: true,
  result: "worked",
  code: 0,
  argv: ["gh", "pr", "list"],
  program: "/usr/bin/gh",
  folder: "/home/mai/shop",
  cut: false,
  reason: "",
  page: "",
  submitted: false,
  ...change,
});

const bytes = (helper: string) => new TextEncoder().encode(helper);
const SERVER = "https://cadenza.example";
export const pairOf = (helper = "h_1"): SignedPair => ({ server: SERVER, user: "mai", helper, public: bytes(helper) });
export const pinOf = (helper = "h_1", name = "Studio"): KeyPin => ({ pub: bytes(helper), server: SERVER, name, user: "mai" });
export const helperRow = (change: Partial<KeyHelperRow> = {}): KeyHelperRow => ({
  machine: MACHINE,
  name: "Studio",
  helper_id: "h_1",
  state: "allowed",
  round: 1,
  statement: "h_1",
  sig: "by h_1",
  ...change,
});

/** pinned: the words of h_1 were compared on this device. */
export function keyParts(pinned = true) {
  const kept = new Map<string, KeyPin>(pinned ? [[MACHINE, pinOf()]] : []);
  const sealed: { body: string; values: string[]; duration: number }[] = [];
  const parts: KeyParts = {
    crypto: {
      checkRequest(body, sig, pin, _expected, now) {
        if (!pin) return { ok: false, why: "not-paired" };
        if (!body) return { ok: false, why: "malformed" };
        const helper = new TextDecoder().decode(pin.pub);
        const request = JSON.parse(body) as SignedRequest;
        if (request.helper !== helper) return { ok: false, why: "changed" };
        if (sig !== `by ${helper}`) return { ok: false, why: "signature" };
        return now < request.deadline ? { ok: true, request } : { ok: false, why: "late", request };
      },
      checkPair: (body, sig) => (sig === `by ${body}` ? { ok: true, pair: pairOf(body) } : { ok: false, why: "signature" }),
      async sealAnswer(body, values, duration) {
        sealed.push({ body, values: [...values], duration });
        return "sealed";
      },
    },
    pins: {
      words: ({ helper }) => Array.from({ length: 8 }, (_, i) => `${helper}-${i}`),
      readPin: async (_store, { machine }) => kept.get(machine),
      savePin: async (_store, { machine }, pin) => (kept.set(machine, pin), pin),
      deletePin: async (_store, { machine }) => void kept.delete(machine),
    },
    store: undefined,
  };
  return { parts, kept, sealed };
}

/** A source that offers keys. answer: by the call's name; a function may throw. calls: what was sent. */
export function keySource(answer: Record<string, (options: { params?: Record<string, string>; body?: unknown }) => unknown>) {
  const calls: { name: string; params?: Record<string, string>; body?: unknown }[] = [];
  const call = async (name: string, options: { params?: Record<string, string>; body?: unknown } = {}) => {
    if (name === "me") return { owner_id: "o_1" };
    if (name === "version") return { features: ["agent-keys-v2"] };
    const { params, body } = options;
    calls.push({ name, ...(params && { params }), ...(body !== undefined && { body }) });
    const reply = answer[name];
    if (!reply) throw new Error(`no answer for ${name}`);
    return reply(options);
  };
  const client = { baseUrl: SERVER, call: call as never };
  heardFeatures(client, ["agent-keys-v2"]);
  return { client, calls, names: () => calls.map((c) => c.name) };
}
