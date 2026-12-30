// Interoperate with the keeper, including malformed but authenticated envelopes.
import { verify } from "@noble/ed25519";
import { expect, it } from "vitest";
import { keyCrypto } from "./seal.ts";
import { formsIn, openSealed, valuesIn } from "./test/helper.ts";
import v from "./testdata/vectors.json";
import { fromBase64, utf8 } from "./text.ts";
import { checkRequest, readRequest } from "./wire.ts";

const pin = { pub: fromBase64(v.helper_public)!, name: "Studio", server: v.request_fields.server, user: v.words_user };
const { fill, otp } = v;
const expected = { ...v.request_fields, id: "kr_bcdefghijklmnopqrstuvwxyza" };
const check = (body: string, sig = fill.sig) => checkRequest(body, sig, pin, expected, expected.asked);

it("checks places, labels, site, action and order under the same pin", () => {
  for (const body of v.valid) expect(typeof readRequest(body)).toBe("object");
  expect(check(fill.body)).toMatchObject({
    ok: true,
    request: {
      method: "fill",
      site: "https://studio.test:8443",
      fields: [
        { name: "name=login", kind: "username" },
        { name: "", kind: "password" },
      ],
      submit: "send",
    },
  });
  for (const [what, body] of Object.entries(v.changed)) {
    expect(typeof readRequest(body), what).toBe("object");
    expect(check(body), what).toEqual({ ok: false, why: "signature" });
  }
  const swapped = fill.body.replace((JSON.parse(fill.body) as { key: string }).key, v.request_fields.key);
  expect(check(swapped)).toEqual({ ok: false, why: "signature" });
  const changed = { ...pin, pub: new Uint8Array(32) };
  expect(checkRequest(fill.body, fill.sig, changed, expected, expected.asked)).toEqual({ ok: false, why: "changed" });
  for (const [body, sig] of [
    [fill.start, fill.start_sig],
    [fill.report, fill.report_sig],
    [fill.submitted, fill.submitted_sig],
  ] as const) {
    expect(verify(fromBase64(sig)!, utf8(`cadenza key statement v2\n${body}`), pin.pub)).toBe(true);
  }
});

it("seals every field together and keeps the marker out of the relay post", async () => {
  const sealed = await keyCrypto.sealAnswer(fill.body, fill.values, 900);
  for (const answer of [sealed, fill.sealed_by_go, fill.sealed_by_card]) {
    expect(fromBase64(answer)?.length).toBe(33929);
    expect(valuesIn(await openSealed(answer, fill.body), fill.body, 900)).toEqual(fill.values);
    expect(formsIn(JSON.stringify({ sealed: answer, duration: 900 }), fill.values[1]!)).toEqual([]);
  }
  for (const values of [["x"], ["", "password"], ["x", "雪雪雪"], ["x", "password", "extra"]])
    await expect(keyCrypto.sealAnswer(fill.body, values, 900)).rejects.toThrow();
  for (const [what, answer] of Object.entries(v.bad_answers)) {
    const plain = await openSealed(answer, fill.body);
    expect(() => valuesIn(plain, fill.body, 900), what).toThrow();
  }
});

it("allows exactly one short-lived code, keeping leading zeroes", async () => {
  const code = { ...expected, id: "kr_cdefghijklmnopqrstuvwxyzab" };
  expect(checkRequest(otp.body, otp.sig, pin, code, expected.asked).ok).toBe(true);
  expect(checkRequest(otp.body, otp.sig, pin, code, expected.asked + 120)).toMatchObject({ why: "late" });
  await expect(keyCrypto.sealAnswer(otp.body, otp.values, 900)).rejects.toThrow();
  const sealed = await keyCrypto.sealAnswer(otp.body, otp.values, 0);
  expect(valuesIn(await openSealed(sealed, otp.body), otp.body, 0)).toEqual(["001234"]);
});

it("uses the last byte of the same envelope for eight maximum fields", async () => {
  const fields = Array.from({ length: 8 }, (_, i) => ({ name: `field${i}`, kind: "other", label: "Secret" }));
  const body = JSON.stringify({ ...v.request_fields, fields });
  const values = fields.map((_, i) => String(i).repeat(4096));
  const sealed = await keyCrypto.sealAnswer(body, values, 0);
  expect(valuesIn(await openSealed(sealed, body), body, 0)).toEqual(values);
});

it("reads a request for a passkey, and seals nothing for it", async () => {
  const { body, sig } = v.passkey;
  const own = { ...expected, id: "kr_defghijklmnopqrstuvwxyzabc" };
  expect(checkRequest(body, sig, pin, own, expected.asked)).toMatchObject({
    ok: true,
    request: { fields: [{ name: "", kind: "passkey" }] },
  });
  await expect(keyCrypto.sealAnswer(body, ["something"], 0)).rejects.toThrow("nothing can be sealed");
});

it("has one rule for every text an agent writes, the same as the computer and the server", () => {
  const texts = v.agent_text;
  const places: Record<string, (text: string) => object> = {
    agent: (agent) => ({ agent }),
    reason: (why) => ({ why }),
    label: (label) => ({ fields: [{ name: "TOKEN", kind: "token", label }] }),
    argument: (part) => ({ argv: ["tool", part] }),
  };
  const taken = (text: string) =>
    Object.keys(places).filter(
      (place) => typeof readRequest(JSON.stringify({ ...v.request_fields, ...places[place]!(text) })) === "object",
    );
  for (const text of [...texts.blank, ...texts.hidden]) expect([JSON.stringify(text), taken(text)]).toEqual([JSON.stringify(text), []]);
  for (const text of texts.shown) expect([text, taken(text)]).toEqual([text, Object.keys(places)]);
  for (const text of texts.only_in_a_command) expect([text, taken(text)]).toEqual([text, ["argument"]]);
});

it("reads what may stay on the computer, and shows only what was signed", () => {
  for (const change of ["swap", "keeps", "unlocked"] as const) {
    const found = { swap: change === "swap", keeps: change === "keeps", unlocked: change === "unlocked" };
    expect(readRequest(v.changed[change])).toMatchObject(found);
    expect(check(v.changed[change])).toEqual({ ok: false, why: "signature" });
  }
  expect(check(fill.body)).toMatchObject({ ok: true, request: { swap: false, keeps: false, unlocked: false } });
});

it("reads whether the agent can write to the program, which is only where the key doesn't go in that way", () => {
  const read = (change: object) => readRequest(JSON.stringify({ ...v.request_fields, input: true, ...change }));
  expect(read({})).toMatchObject({ input: true });
  expect([read({ method: "stdin" }), read({ input: 1 }), read({ input: undefined })]).toEqual(["malformed", "malformed", "malformed"]);
  expect(readRequest(fill.body.replace('"input":false', '"input":true'))).toBe("malformed");
});

it("reads whose folder the program is in, and what the agent added to its environment", () => {
  const read = (change: object) => readRequest(JSON.stringify({ ...v.request_fields, ...change }));
  expect(read({ system: true, vars: ["PAGER=cat", "EMPTY="] })).toMatchObject({ system: true, vars: ["PAGER=cat", "EMPTY="] });
  for (const vars of [["PAGER"], ["A=1", "A=2"], ["TOKEN=1"], ["1A=x"], Array.from({ length: 17 }, (_, i) => `A${i}=`)])
    expect([vars[0], typeof read({ vars })]).toEqual([vars[0], "string"]);
});
