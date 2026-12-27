/** Goes through all examples a screen gets, so that a new one is held to the same rules without a test of its own. */
import { Chacha20Poly1305 } from "@hpke/chacha20poly1305";
import { CipherSuite, HkdfSha256 } from "@hpke/core";
import { XWing } from "@hpke/hybridkem-x-wing";
import { verifyAsync } from "@noble/ed25519";
import { expect, it } from "vitest";
import vectors from "../testdata/vectors.json";
import { ownerSteps, playSteps, storyNames, storyValues, type StoryStep } from "./stories.ts";
import { trustingTools } from "./trusting.ts";

const f = vectors.request_fields;
const steps = storyNames.flatMap((name) =>
  ownerSteps(name).map((step, i) => ({ step, at: `${name}, owner's call ${i + 1} (${step.route})` })),
);
const utf8 = (text: string) => new TextEncoder().encode(text);
const bytes = (text: string) => Uint8Array.from(atob(text.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));
const hex = (text: string) => Uint8Array.from(text.match(/../g) ?? [], (pair) => parseInt(pair, 16));

type Fields = Record<string, unknown>;

/** x and every object in it. */
function objects(x: unknown): Fields[] {
  if (Array.isArray(x)) return x.flatMap(objects);
  return x && typeof x === "object" ? [x as Fields, ...Object.values(x).flatMap(objects)] : [];
}

const play = (step: StoryStep, body: unknown, params: object = { id: f.id, machine: f.machine }) => {
  const { client, left } = playSteps([step]);
  const call = client.call as unknown as (name: string, options: object) => Promise<unknown>;
  return call(step.route, { params, body }).then(
    () => "taken",
    () => (left()[0]?.startsWith("got ") ? "a mismatch" : "refused as the story has it"),
  );
};

it("every signed value verifies, as this kind of message only, and says what stands beside it", async () => {
  const prefixes = { request: "cadenza key request v1\n", statement: "cadenza key pair v1\n", other: "cadenza key statement v1\n" };
  let count = 0;
  for (const { step, at } of steps)
    for (const o of [step.send, step.get].flatMap(objects).filter((o) => "sig" in o)) {
      count += 1;
      const kind = "request" in o ? "request" : "statement";
      const body = o[kind] as string;
      for (const [name, prefix] of Object.entries(prefixes)) {
        const good = await verifyAsync(bytes(o.sig as string), utf8(prefix + body), bytes(vectors.helper_public));
        expect([at, name, good]).toEqual([at, name, name === kind]);
      }
      const says = JSON.parse(body) as Fields;
      for (const k of ["id", "machine", "helper"]) if (k in o) expect([at, k, o[k]]).toEqual([at, k, says[k]]);
    }
  expect(count).toBeGreaterThanOrEqual(10);
});

it("every sealed value opens for its own request, and only there", async () => {
  const sealed = steps.flatMap(({ step }) => objects(step.send)).flatMap((o) => ("sealed" in o ? [o.sealed as string] : []));
  const values = Object.entries(storyValues).flatMap(([name, value]) => (name.startsWith("sealed") ? [value] : []));
  expect(new Set(sealed)).toEqual(new Set(values));
  expect(new Set(values).size).toBe(2);
  const suite = new CipherSuite({ kem: new XWing(), kdf: new HkdfSha256(), aead: new Chacha20Poly1305() });
  const open = async (text: string, request: string, seed = vectors.recipient_seed_hex) => {
    const recipientKey = await suite.kem.deserializePrivateKey(hex(seed));
    const hash = new Uint8Array(await crypto.subtle.digest("SHA-256", utf8(request)));
    const info = new Uint8Array([...utf8("cadenza key answer v1\n"), ...hash]);
    const plain = new Uint8Array(await suite.open({ recipientKey, info, enc: bytes(text).slice(0, 1120) }, bytes(text).slice(1120)));
    return new TextDecoder().decode(plain.slice(2, 2 + (plain[0] ?? 0) * 256 + (plain[1] ?? 0)));
  };
  for (const text of values) {
    expect(await open(text, vectors.request)).toBe(vectors.value);
    await expect(open(text, vectors.request.replace("kr_abc", "kr_abd"))).rejects.toThrow();
    await expect(open(text, vectors.request, vectors.helper_seed_hex)).rejects.toThrow();
  }
});

it("no two names stand for one value", () => {
  expect(new Set(Object.values(storyValues)).size).toBe(Object.keys(storyValues).length);
});

it("every warning is one of the three", () => {
  const warnings = steps
    .flatMap(({ step }) => [step.send, step.get].flatMap(objects))
    .flatMap((o) => ["warn", "warned", "seen_warn"].flatMap((k) => (k in o ? [o[k]] : [])));
  expect(new Set(warnings)).toEqual(new Set(["no", "unknown"]));
});

/** Values of another kind or length than x. */
function wrongFor(x: unknown): unknown[] {
  const others: unknown[] = [null, [], [x], {}, 7.5, "", "x", true, String(x), undefined].filter((other) => other !== x);
  if (typeof x === "string") return [...others, x.slice(0, -1), `${x}x`, `${x}\n`, `${x}=`, `+${x.slice(1)}`];
  return typeof x === "number" ? [...others, x + 1, -1] : [...others, !x];
}

it("the player takes no field of another kind or length", async () => {
  let count = 0;
  for (const { step, at } of steps) {
    const right = step.kind ? "refused as the story has it" : "taken";
    expect([at, await play(step, step.send)]).toEqual([at, right]);
    const bodies: [string, unknown][] = [null, [], [step.send], {}, "x", step.send ? undefined : 7].map((body) => ["body", body]);
    for (const [k, x] of Object.entries(step.send ?? {}))
      for (const wrong of wrongFor(x)) bodies.push([`${k}: ${JSON.stringify(wrong)?.slice(0, 40)}`, { ...step.send, [k]: wrong }]);
    if (step.send) bodies.push(["x", { ...step.send, x: null }]);
    if (step.route === "key-helper-approve" && !step.send?.unblock)
      for (const wrong of [null, 0, "", "false", [], [false], true]) bodies.push(["unblock", { ...step.send, unblock: wrong }]);
    for (const [k, body] of bodies) {
      count += 1;
      expect([at, k, await play(step, body)]).toEqual([at, k, "a mismatch"]);
    }
  }
  expect(count).toBeGreaterThan(300);
});

it("the player takes no other row, and no list in place of its ID", async () => {
  for (const { step, at } of steps.filter((s) => s.step.path.includes("$"))) {
    const name = step.path.includes("$id") ? "id" : "machine";
    for (const wrong of [undefined, null, [f[name]], `${f[name]}x`, f[name].slice(0, -1), ""])
      expect([at, wrong, await play(step, step.send, { [name]: wrong })]).toEqual([at, wrong, "a mismatch"]);
  }
});

it("the trusting tools tell one row from another", () => {
  const { checkRequest, checkPair } = trustingTools().crypto;
  const pin = { pub: bytes(vectors.helper_public), server: f.server, name: "Studio", user: "dana", warn: "no" } as const;
  const row = { id: f.id, account: f.account, machine: f.machine };
  expect(checkRequest(vectors.request, vectors.sig, pin, row, f.asked).ok).toBe(true);
  expect(checkPair(vectors.pair, vectors.pair_sig, row).ok).toBe(true);
  const changed = { ok: false, why: "changed" };
  for (const k of ["id", "account", "machine"] as const)
    expect([k, checkRequest(vectors.request, vectors.sig, pin, { ...row, [k]: "x" }, f.asked)]).toEqual([k, changed]);
  expect(checkRequest(vectors.request, vectors.sig, { ...pin, server: "https://other.example" }, row, f.asked)).toEqual(changed);
  for (const k of ["account", "machine"] as const)
    expect([k, checkPair(vectors.pair, vectors.pair_sig, { ...row, [k]: "x" })]).toEqual([k, changed]);
});

it("the trusting tools seal anew each time, for the example request only", async () => {
  const [one, two] = [trustingTools().crypto, trustingTools().crypto];
  const seals = [await one.sealAnswer(vectors.request, ["a"]), await one.sealAnswer(vectors.request, ["a"])];
  expect(seals).toEqual([storyValues.sealed, storyValues.sealed_2]);
  expect(await two.sealAnswer(vectors.request, ["a"])).toBe(storyValues.sealed);
  await expect(one.sealAnswer(vectors.request.replace("kr_abc", "kr_abd"), ["a"])).rejects.toThrow();
});
