import { getPublicKey, sign } from "@noble/ed25519";
import { hexToBytes } from "@noble/hashes/utils.js";
import { describe, expect, it } from "vitest";
import limits from "./testdata/limits.json";
import vectors from "./testdata/vectors.json";
import { fromBase64, toBase64, utf8 } from "./text.ts";
import type { Pin } from "./types.ts";
import { checkPair, checkRequest, readRequest } from "./wire.ts";

const f = vectors.request_fields;
const seed = hexToBytes(vectors.helper_seed_hex);
const pin: Pin = { pub: fromBase64(vectors.helper_public)!, server: f.server, name: "Studio", user: vectors.words_user, warn: "no" };
const row = { account: f.account, machine: f.machine, id: f.id };
const signedAs = (kind: string, body: string, by = seed) => toBase64(sign(utf8(`cadenza key ${kind} v1\n${body}`), by));
const verdicts = [...vectors.refused, ...vectors.refused_by_ts, { Case: "the example", Body: vectors.request, Want: "ok" }];

/** The example with one thing changed, which has to be in it once. */
function changed(from: string, to: string, body = vectors.request): string {
  expect(body.split(from), from).toHaveLength(2);
  return body.replace(from, () => to);
}

const check = (body: string, sig = signedAs("request", body), over: { pin?: Pin; row?: Partial<typeof row>; now?: number } = {}) =>
  checkRequest(body, sig, over.pin ?? pin, { ...row, ...over.row }, over.now ?? f.asked);

describe("reading a request", () => {
  it("agrees with the helper on every shared verdict, and gives no field of a refused one", () => {
    expect(verdicts).toHaveLength(28);
    for (const { Case, Body, Want } of verdicts) {
      const read = readRequest(Body);
      expect([Case, typeof read === "string" ? read : "ok"]).toEqual([Case, Want]);
    }
  });

  it("agrees with the helper on every shared limit", () => {
    expect(limits.cases.length).toBeGreaterThanOrEqual(45);
    for (const { Case, Old, New, Want } of limits.cases) {
      const read = readRequest(changed(Old, New));
      expect([Case, typeof read === "string" ? read : "ok"]).toEqual([Case, Want]);
    }
  });

  it("gives every field", () => {
    const { key, says_agent, says_task, says_why, ...rest } = f;
    expect(readRequest(vectors.request)).toEqual({
      ...rest,
      key: fromBase64(key),
      saysAgent: says_agent,
      saysTask: says_task,
      saysWhy: says_why,
    });
  });

  it("refuses a value of another kind in every place", () => {
    const top = JSON.parse(vectors.request) as Record<string, unknown>;
    for (const name of Object.keys(top)) {
      for (const value of [null, 1.5, [], {}, [top[name]], undefined]) {
        const read = readRequest(JSON.stringify({ ...top, [name]: value }));
        const says = ["v", "kind", "suite"].includes(name);
        // No methods at all is a list as well, and the helper reads it so.
        if (name === "methods" && JSON.stringify(value) === "[]") expect(read).not.toBeTypeOf("string");
        else expect([name, value, read]).toEqual([name, value, says ? "update" : "malformed"]);
      }
    }
  });

  it("refuses what is no text, and half a letter as it is", () => {
    for (const none of [undefined, null, 5, [vectors.request], {}]) expect(readRequest(none as unknown as string)).toBe("malformed");
    expect(readRequest(changed('"says_why":"', '"says_why":"\ud800'))).toBe("malformed");
  });
});

describe("checking a request", () => {
  it("passes the example with the pin of its helper", () => {
    expect(check(vectors.request, vectors.sig)).toEqual({ ok: true, request: readRequest(vectors.request) });
  });

  it("never gives a field of a refused one, though the helper itself signed it", () => {
    for (const { Case, Body, Want } of verdicts) {
      if (Want !== "ok") expect([Case, check(Body)]).toEqual([Case, { ok: false, why: Want }]);
    }
  });

  it("notices every field the server changes in the body", () => {
    const { key } = f;
    const other = (key.startsWith("A") ? "B" : "A") + key.slice(1);
    for (const [from, to] of [
      [key, other],
      [`"address":"${f.address}"`, '"address":"https://registry.npmjs.example:443"'],
      ['"methods":["GET","HEAD"]', '"methods":["GET","PUT"]'],
      [`"deadline":${f.deadline}`, `"deadline":${f.deadline - 1}`],
      [`"asked":${f.asked}`, `"asked":${f.asked + 1}`],
      ['"admin":"no"', '"admin":"yes"'],
      ['"label":"npm token"', '"label":"password"'],
      [f.server, "https://other.example"],
      [f.machine, "m_other"],
      [f.account, "o_other"],
      [f.id, "kr_other"],
      ['"says_why":"', '"says_why":"Please: '],
    ] as const) {
      expect([to, check(changed(from, to), vectors.sig)]).toEqual([to, { ok: false, why: "signature" }]);
    }
  });

  it("wants the request to be about the row that was opened, and the server of the pin", () => {
    const refused = { ok: false, why: "changed" };
    for (const other of [{ id: "kr_other" }, { account: "o_other" }, { machine: "m_other" }]) {
      expect([other, check(vectors.request, vectors.sig, { row: other })]).toEqual([other, refused]);
    }
    expect(check(vectors.request, vectors.sig, { pin: { ...pin, server: "https://other.example" } })).toEqual(refused);
  });

  it("wants the helper of the pin", () => {
    const other = new Uint8Array(32).fill(7);
    const theirs = { ...pin, pub: getPublicKey(other) };
    expect(check(vectors.request, vectors.sig, { pin: theirs })).toEqual({ ok: false, why: "changed" });
    // It says it is the one of the pin, and signs with a key of its own.
    expect(check(vectors.request, signedAs("request", vectors.request, other))).toEqual({ ok: false, why: "signature" });
  });

  it("refuses a signature that is broken, or of another kind of message", () => {
    const flipped = fromBase64(vectors.sig)!;
    flipped[0]! ^= 1;
    for (const sig of [
      "",
      "!",
      vectors.sig.slice(4),
      `${vectors.sig}=`,
      toBase64(flipped),
      signedAs("pair", vectors.request),
      vectors.pair_sig,
    ]) {
      expect(check(vectors.request, sig)).toEqual({ ok: false, why: "signature" });
    }
    expect(check(vectors.request, undefined as unknown as string).ok).toBe(true); // the default of this test: the right one
    expect(checkRequest(vectors.request, undefined as unknown as string, pin, row, f.asked)).toEqual({ ok: false, why: "signature" });
  });

  it("is late from the deadline on, or when the computer's clock is far ahead, and still shows what was asked", () => {
    const late = { ok: false, why: "late", request: readRequest(vectors.request) };
    for (const now of [f.deadline, f.deadline + 1, f.asked - 121, f.asked - 12 * 3600, Number.NaN]) {
      expect([now, check(vectors.request, vectors.sig, { now })]).toEqual([now, late]);
    }
    for (const now of [f.deadline - 1, f.asked - 120]) expect(check(vectors.request, vectors.sig, { now }).ok).toBe(true);
  });

  it("says the first thing that is wrong", () => {
    const nobody = (body: string, sig = "") => checkRequest(body, sig, undefined, row, 0);
    const why = (c: { ok: boolean; why?: string }) => c.why;
    expect(why(nobody("[]"))).toBe("malformed");
    expect(why(nobody(changed('"v":1', '"v":2')))).toBe("update");
    expect(why(nobody(vectors.request, vectors.sig))).toBe("not-paired");
    expect(why(nobody(changed(f.helper, "short")))).toBe("not-paired");
    expect(why(check(changed(f.helper, "short"), ""))).toBe("malformed");
    expect(why(check(changed(f.helper, f.helper.toUpperCase()), ""))).toBe("malformed");
    expect(why(check(changed(f.helper, "0".repeat(16)), ""))).toBe("changed");
    expect(why(check(`${vectors.request} `, ""))).toBe("signature");
    expect(why(check(`${vectors.request} `, undefined, { row: { id: "kr_other" } }))).toBe("malformed");
    expect(why(check(vectors.request, vectors.sig, { row: { id: "kr_other" }, now: 0 }))).toBe("changed");
  });
});

describe("checking who a helper is", () => {
  const pair = (body: string, sig = signedAs("pair", body), over: Partial<typeof row> = {}) => checkPair(body, sig, { ...row, ...over });

  it("passes the example and gives every field", () => {
    const { v: _v, op: _op, public: pub, ...rest } = JSON.parse(vectors.pair) as Record<string, unknown>;
    expect(pair(vectors.pair, vectors.pair_sig)).toEqual({ ok: true, pair: { ...rest, public: fromBase64(pub as string) } });
  });

  it("agrees with the helper on every refused one", () => {
    expect(vectors.refused_pairs).toHaveLength(9);
    for (const { Case, Body, Want } of vectors.refused_pairs) expect([Case, pair(Body)]).toEqual([Case, { ok: false, why: Want }]);
  });

  it("refuses an empty or strange text, a time that is none and a key of another size", () => {
    const p = JSON.parse(vectors.pair) as Record<string, unknown>;
    for (const name of ["server", "account", "machine", "user", "os"]) {
      for (const value of ["", "é", "a\u007f", null, 5]) {
        expect([name, value, pair(JSON.stringify({ ...p, [name]: value }))]).toEqual([name, value, { ok: false, why: "malformed" }]);
      }
    }
    for (const at of [-1, 1.5, 2 ** 53, "1"]) expect(pair(JSON.stringify({ ...p, at }))).toEqual({ ok: false, why: "malformed" });
    expect(pair(JSON.stringify({ ...p, public: toBase64(new Uint8Array(31)) }))).toEqual({ ok: false, why: "malformed" });
    expect(pair(JSON.stringify({ ...p, public: toBase64(getPublicKey(new Uint8Array(32).fill(7))) }))).toEqual({
      ok: false,
      why: "malformed",
    });
  });

  it("wants the signature of the key it names", () => {
    for (const sig of ["", vectors.sig, signedAs("request", vectors.pair), signedAs("pair", vectors.pair, new Uint8Array(32).fill(7))]) {
      expect(pair(vectors.pair, sig)).toEqual({ ok: false, why: "signature" });
    }
  });

  it("wants the row that was opened", () => {
    for (const other of [{ account: "o_other" }, { machine: "m_other" }]) {
      expect(pair(vectors.pair, vectors.pair_sig, other)).toEqual({ ok: false, why: "changed" });
    }
  });
});

it("a statement's example is signed over the words in front of it, as the other two", () => {
  expect(signedAs("statement", vectors.statement)).toBe(vectors.statement_sig);
  expect(signedAs("request", vectors.request)).toBe(vectors.sig);
  expect(signedAs("pair", vectors.pair)).toBe(vectors.pair_sig);
});

it("whatever comes in, it answers, and passes nothing but what the helper would write", () => {
  let state = 1;
  const next = (n: number) => (state = (state * 48271) % 2147483647) % n;
  const bits = [
    '"',
    "\\",
    "{",
    "}",
    "[",
    "]",
    ",",
    ":",
    "0",
    "-",
    "e",
    " ",
    "é",
    "\ud800",
    "\u0000",
    "null",
    '"v":1,',
    "\\u0041",
    "__proto__",
  ];
  for (let i = 0; i < 3000; i++) {
    const from = i % 2 ? vectors.pair : vectors.request;
    const at = next(from.length);
    const body = from.slice(0, at) + bits[next(bits.length)]! + from.slice(at + next(3));
    const read = readRequest(body);
    if (typeof read !== "string") expect(JSON.stringify(JSON.parse(body))).toBe(body);
    if (body !== from) expect(check(body, vectors.sig).ok || checkPair(body, vectors.pair_sig, row).ok).toBe(false);
  }
}, 30_000); // 3,000 messages, many with a signature to check
