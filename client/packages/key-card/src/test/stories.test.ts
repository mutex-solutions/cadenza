import { describe, expect, expectTypeOf, it } from "vitest";
import { keyEndpoints, type KeyEndpointName, type KeyEndpointTypes, type KeyRequestRow } from "@cadenza/app-transport/keysApi";
import type { Pin } from "../index.ts";
import limits from "../testdata/limits.json";
import vectors from "../testdata/vectors.json";
import { ownerSteps, playSteps, screenSteps, storyNames, storyValues } from "./stories.ts";
import { trustingTools } from "./trusting.ts";

const all = storyNames.flatMap(ownerSteps);
const value = (name: string) => storyValues[name] ?? "";

// One of each, by the generated types: the test below compares its fields with every story's.
const row: KeyRequestRow = {
  id: "",
  machine: "",
  warned: "no",
  request: "",
  sig: "",
  state: "",
  result: "",
  uses: 0,
  status: 0,
  mine: false,
  last_report_missing: false,
};
const helper: KeyEndpointTypes["key-helpers"]["output"]["helpers"][0] = {
  machine: "",
  name: "",
  state: "",
  round: 1,
  warned: "no",
  statement: "",
  sig: "",
};
const gets: { [N in KeyEndpointName]: KeyEndpointTypes[N]["output"] } = {
  "key-helpers": { helpers: [helper] },
  "key-helper-approve": { state: "", warned: "no" },
  "key-helper-block": { state: "" },
  "key-helper-remove": { state: "" },
  "key-requests": { requests: [row] },
  "key-request": row,
  "key-answer": { state: "" },
  "key-refuse": { state: "" },
  "key-stop": { state: "" },
};
const sends: Partial<Record<KeyEndpointName, object>> = {
  "key-helper-approve": { helper: "", round: 1, warn: "no" } satisfies KeyEndpointTypes["key-helper-approve"]["input"],
  "key-helper-block": { helper: "" } satisfies KeyEndpointTypes["key-helper-block"]["input"],
  "key-answer": { sealed: "", seen_warn: "no" } satisfies KeyEndpointTypes["key-answer"]["input"],
};

/** The names of the fields and what kind of value each has. */
function shape(x: unknown): unknown {
  if (Array.isArray(x)) return [...new Map(x.map((one) => [JSON.stringify(shape(one)), shape(one)])).values()]; // one when all are alike
  if (x && typeof x === "object") return Object.fromEntries(Object.entries(x).map(([k, v]) => [k, shape(v)]));
  return typeof x;
}

describe("the stories the apps and the server play", () => {
  it("have every call of the apps, with the fields it has", () => {
    expect(new Set(all.map((s) => s.route))).toEqual(new Set(Object.keys(keyEndpoints)));
    for (const step of all) {
      const route = step.route as KeyEndpointName;
      expect(step.method).toBe(keyEndpoints[route].method);
      const { unblock, ...send } = step.send ?? {};
      expect(["undefined", "boolean"]).toContain(typeof unblock);
      const want = shape(sends[route] ?? {}) as object;
      if (step.kind === "invalid") {
        // Wrong on purpose: fields the call has, and one of them missing.
        expect(want).toMatchObject(shape(send) as object);
        expect([route, Object.keys(send).length]).toEqual([route, Object.keys(want).length - 1]);
        expect(step.from).toBe("nobody");
      } else expect([route, shape(send)]).toEqual([route, want]);
      if (!step.kind) expect([route, shape(step.get)]).toEqual([route, shape(gets[route])]);
    }
  });

  it("answer in order, and refuse as the server does", async () => {
    const { client, left } = playSteps(screenSteps("a warning that grows before the key is sent"));
    const call = client.call as unknown as (name: string, options: object) => Promise<unknown>;
    const params = { id: value("id") };
    const answer = { sealed: value("sealed"), seen_warn: "no" };
    await expect(call("key-answer", { params, body: answer })).rejects.toMatchObject({ kind: "conflict", status: 409, reason: "stale" });
    expect(await call("key-request", { params })).toMatchObject({ warned: "unknown", state: "waiting", request: vectors.request });
    expect(left()).toEqual(["key-answer"]);
    const fresh = "x".repeat(vectors.sealed_by_go.length); // whoever seals makes other bytes each time
    await call("key-answer", { params, body: { sealed: fresh, seen_warn: "unknown" } });
    expect(left()).toEqual([]);
    await expect(call("key-stop", { params })).rejects.toThrow("want nothing more");
    expect(left()).not.toEqual([]);
  });

  it("give a screen only the calls it makes itself", () => {
    expect(screenSteps("a key, from pairing to the end").map((s) => s.route)).toEqual([
      "key-helpers",
      "key-helper-approve",
      "key-requests",
      "key-request",
      "key-helpers",
      "key-helper-approve",
      "key-request",
      "key-answer",
      "key-request",
    ]);
    expect(new Set(all.map((s) => s.from))).toEqual(new Set([undefined, "other", "nobody"]));
  });

  it.each([
    ["another call", "key-stop", undefined],
    ["another warning", "key-answer", { sealed: value("sealed"), seen_warn: "yes" }],
    ["an answer that is not sealed", "key-answer", { sealed: "typed", seen_warn: "no" }],
  ])("find %s", async (_name, route, body) => {
    const steps = ownerSteps("stopped during use");
    expect(steps[0]?.route).toBe("key-answer");
    const { client, left } = playSteps(steps);
    const call = client.call as unknown as (name: string, options: object) => Promise<unknown>;
    await expect(call(route, { params: { id: value("id") }, body })).rejects.toThrow(/^got /);
    expect(left()[0]).toMatch(/^got /);
  });
});

describe("tools for the tests of a screen", () => {
  const f = vectors.request_fields;
  const expected = { id: f.id, account: f.account, machine: f.machine };
  const pin: Pin = { pub: new Uint8Array(32), server: f.server, name: "Studio", user: "dana", warn: "no" };

  it("show the example request, and end a check as they are told", () => {
    const { crypto, pins } = trustingTools();
    const good = crypto.checkRequest(vectors.request, "", pin, expected, f.deadline);
    expect(good).toMatchObject({ ok: true, request: { id: f.id, saysAgent: f.says_agent, admin: "no" } });
    expect(good.ok && good.request.key.length).toBe(vectors.public_len);
    expect(crypto.checkRequest(vectors.request, "", pin, expected, f.deadline + 1)).toMatchObject({ why: "late", request: { id: f.id } });
    expect(crypto.checkRequest(vectors.request, "", undefined, expected, 0)).toEqual({ ok: false, why: "not-paired" });
    const pair = crypto.checkPair(vectors.pair, "", expected);
    expect(pair).toMatchObject({ ok: true, pair: { user: "dana", helper: vectors.helper_id } });
    expect(pair.ok && pins.words(pair.pair)).toEqual(vectors.words);
    const refusing = trustingTools("signature").crypto;
    expect(refusing.checkRequest(vectors.request, "", pin, expected, 0)).toEqual({ ok: false, why: "signature" });
    expect(refusing.checkPair(vectors.pair, "", expected)).toEqual({ ok: false, why: "signature" });
  });

  it("send nothing of what was typed", async () => {
    expect(await trustingTools().crypto.sealAnswer(vectors.request, ["typed"])).toBe(vectors.sealed_by_go);
  });
});

it("every edge of a request changes the example once", () => {
  expectTypeOf(limits.cases[0]).not.toBeAny();
  expect(limits.cases.length).toBeGreaterThan(30);
  for (const c of limits.cases) {
    expect([c.Case, vectors.request.split(c.Old).length]).toEqual([c.Case, 2]);
    expect(["ok", "malformed", "update"]).toContain(c.Want);
  }
});
