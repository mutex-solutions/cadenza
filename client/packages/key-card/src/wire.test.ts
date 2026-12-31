import { verify } from "@noble/ed25519";
import type { Answer, KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { expect, it, vi } from "vitest";
import v from "./testdata/vectors.json";
import { readFields } from "./fields.ts";
import { checkPair, checkRequest, readRequest } from "./wire.ts";
import { fromBase64 } from "./text.ts";
it("checks the exact request and pairing bytes against the pinned key", () => {
  const f = v.request_fields;
  const pin = { pub: fromBase64(v.helper_public)!, name: "Studio", user: v.words_user, server: f.server };
  expect(checkPair(v.pair, v.pair_sig, f).ok).toBe(true);
  const read = checkRequest(v.request, v.sig, pin, f, f.asked);
  expect(read.ok).toBe(true);
  if (read.ok) expect(read.request.argv).toEqual(f.argv);
  expect(checkRequest(v.request, v.sig, pin, f, f.deadline)).toMatchObject({ ok: false, why: "late" });
  expect(checkRequest(v.request.replace("tool", "other"), v.sig, pin, f, f.asked)).toEqual({ ok: false, why: "signature" });
  expect(checkRequest(v.request, v.sig, undefined, f, f.asked)).toEqual({ ok: false, why: "not-paired" });
  for (const body of v.invalid) expect(typeof readRequest(body)).toBe("string");
});

it("reads the same owner receipt, including a launch with a lost result", () => {
  const row: KeyRequestRow = v.owner.row;
  const answer: Answer = v.owner.answer;
  expect(row.duration).toBe(answer.duration);
  expect(row.runs.filter((r) => r.launched)).toHaveLength(row.confirmed);
  expect(row.runs.filter((r) => !r.launched && r.result === "unknown")).toHaveLength(row.unknown);
});

it("checks the signed start, including the empty argument", () => {
  const signed = new TextEncoder().encode(`cadenza key statement v3\n${v.statement}`);
  expect(verify(fromBase64(v.statement_sig)!, signed, fromBase64(v.helper_public)!)).toBe(true);
  const start = JSON.parse(v.statement) as { argv: string[]; kind: string; attempt: number };
  expect(start.argv).toEqual(v.request_fields.argv);
  expect(start.kind).toBe("auto");
  expect(start.attempt).toBe(1);
});

it("requires a plan even for one token", () => {
  const plan = ',"site":"","fields":[{"name":"TOKEN","kind":"token","label":"TOKEN"}],"submit":""';
  const old = v.request.replace(plan, "");
  expect.soft(readRequest(old)).toBe("malformed");
  expect(typeof readRequest(old.replace(',"duration":', plan + ',"duration":'))).toBe("object");
});

it("takes a name of at most 64 letters", () => {
  const named = (length: number) => readRequest(v.request.replace(`"name":"${v.request_fields.name}"`, `"name":"${"N".repeat(length)}"`));
  expect(typeof named(64)).toBe("object");
  const alone = (length: number) => readFields([{ name: "N".repeat(length), kind: "token", label: "N".repeat(length) }]);
  expect(alone(64)).toHaveLength(1);
  expect(() => alone(65)).toThrow("malformed");
  expect(named(65)).toBe("malformed");
});

it("needs a visible reason, and keeps marks that belong to an emoji", () => {
  const body = (why: string) => v.request.replace(v.request_fields.why, why);
  expect(typeof readRequest(body("❤️"))).toBe("object");
  for (const blank of ["\u3164", " \u034f\ufe0f\u180b\u17b4\u2800\u115f\u1160\uffa0"]) expect(readRequest(body(blank))).toBe("malformed");
});

it("takes a server's address as the server and the helper write it, and none with an IPv4 in an IPv6", () => {
  const at = (server: string) => typeof readRequest(v.request.replace(v.request_fields.server, server));
  for (const server of [
    "https://[::1]",
    "https://[fd00::1]:8443",
    "https://[2001:db8:0:1:1:1:1:1]",
    "https://[fd00:0:0:1::1]",
    "https://10.0.0.5",
  ])
    expect(at(server), server).toBe("object");
  for (const server of [
    ...["https://[::ffff:192.0.2.1]", "https://[::ffff:c000:201]", "https://[0:0:0:0:0:ffff:1.2.3.4]:8443", "https://[::192.0.2.1]"],
    ...[
      "https://[1:2]",
      "https://[:]",
      "https://[0]",
      "https://[0:0::1]",
      "https://[fd00:0:0::1]",
      "https://[fd00::0001]",
      "https://[1::2::3]",
    ],
    ...["https://[2001:db8::1:1:1:1:1]", "https://[1:2:3:4:5:6:7:8:9]", "https://[1::0:0:0:1:1:1]", "https://[1:2:3:4:5:6:7:8::]"],
  ])
    expect(at(server), server).toBe("string");
});

it("refuses a long message before it reads it or looks at who signed it", () => {
  const f = v.request_fields;
  const pin = { pub: fromBase64(v.helper_public)!, name: "Studio", user: v.words_user, server: f.server };
  const read = vi.spyOn(JSON, "parse");
  for (const long of ["x".repeat(20_000), "é".repeat(9000)]) {
    expect(checkPair(v.pair.replace("dana", long), v.pair_sig, f)).toEqual({ ok: false, why: "malformed" });
    expect(checkRequest(v.request.replace(f.why, long), v.sig, pin, f, f.asked)).toEqual({ ok: false, why: "malformed" });
  }
  expect(read).not.toHaveBeenCalled();
});

it("refuses hidden marks inside card text", () => {
  for (const mark of ["\u034f", "\u2800", "\ufe00", "\ufe0f", "\u{1bca0}"]) {
    const text = `a${mark}b`;
    const fields = { program: `/${text}`, folder: `/${text}`, agent: text, why: text, argv: [text], machine: text };
    for (const [key, value] of Object.entries(fields)) {
      expect.soft(readRequest(JSON.stringify({ ...JSON.parse(v.request), [key]: value })), key).toBe("malformed");
    }
    for (const variable of [`${text}=test`, `LANG=${text}`]) {
      expect.soft(readRequest(JSON.stringify({ ...JSON.parse(v.request), vars: [variable] })), "vars").toBe("malformed");
    }
  }
});
