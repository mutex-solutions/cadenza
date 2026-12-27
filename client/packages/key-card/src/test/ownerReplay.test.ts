/** Play each owner's calls, then check what a screen can actually read before sending. */
import { expect, it } from "vitest";
import vectors from "../testdata/vectors.json";
import { ownerSteps, playSteps, storyNames } from "./stories.ts";
import { trustingTools } from "./trusting.ts";

it.each(storyNames)("plays the owner's calls in %s", async (name) => {
  const steps = ownerSteps(name);
  const { client, left } = playSteps(steps);
  const call = client.call as unknown as (name: string, options: object) => Promise<unknown>;
  const { id, machine } = vectors.request_fields;
  for (const s of steps) {
    const reply = call(s.route, { params: { id, machine }, body: s.send });
    if (s.kind) await expect(reply).rejects.toMatchObject({ kind: s.kind, status: s.status, reason: s.reason });
    else expect(await reply).toEqual(s.get);
  }
  expect(left()).toEqual([]);
});

it("plays an explicit false as ordinary approval", async () => {
  const approve = ownerSteps("a key, from pairing to the end").find((step) => step.route === "key-helper-approve");
  if (!approve) throw new Error("missing approval");
  const { client } = playSteps([approve]);
  const call = client.call as unknown as (name: string, options: object) => Promise<unknown>;
  const params = { machine: vectors.request_fields.machine };
  expect(await call(approve.route, { params, body: { ...approve.send, unblock: false } })).toEqual(approve.get);
  for (const wrong of [{ unblock: true }, { extra: false }])
    await expect(call(approve.route, { params, body: { ...approve.send, ...wrong } })).rejects.toThrow(/^got /);
});

it("tells allowing again from an ordinary approval", async () => {
  const again = ownerSteps("blocked, allowed again, removed and paired again").find((step) => step.send?.unblock);
  if (!again) throw new Error("missing Allow again");
  const { client } = playSteps([again]);
  const call = client.call as unknown as (name: string, options: object) => Promise<unknown>;
  const params = { machine: vectors.request_fields.machine };
  await expect(call(again.route, { params, body: { ...again.send, unblock: false } })).rejects.toThrow(/^got /);
});

it("lets a card open a waiting request and refresh it after repeat approval before Send", () => {
  const steps = ownerSteps("a key, from pairing to the end");
  const beforeSend = steps.slice(
    0,
    steps.findIndex((s) => s.route === "key-answer"),
  );
  const list = beforeSend.findIndex((s) => s.route === "key-requests");
  const reads = beforeSend.slice(list + 1).filter((s) => s.route === "key-request" || s.route === "key-helper-approve");
  expect(reads.map((s) => s.route)).toEqual(["key-request", "key-helper-approve", "key-request"]);
  expect(reads[2]?.get).toMatchObject({ id: vectors.request_fields.id, state: "waiting" });
});

it("returns the request as late when it was asked more than two minutes ahead", () => {
  const { id, account, machine, server, asked } = vectors.request_fields;
  const { crypto } = trustingTools();
  const pair = crypto.checkPair(vectors.pair, vectors.pair_sig, { account, machine });
  if (!pair.ok) throw new Error(pair.why);
  const pin = { pub: pair.pair.public, server, name: "Studio", user: pair.pair.user, warn: "no" } as const;
  const check = (now: number) => crypto.checkRequest(vectors.request, vectors.sig, pin, { id, account, machine }, now);
  expect(check(asked - 120).ok).toBe(true);
  expect(check(asked - 121)).toMatchObject({ ok: false, why: "late", request: { id } });
});
