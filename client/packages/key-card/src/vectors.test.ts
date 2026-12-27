import { expect, it } from "vitest";
import type { Answer, Approve, KeyRequestRow } from "@cadenza/app-transport/keysApi";
import type { KeyRequest } from "./index.ts";
import vectors from "./testdata/vectors.json";

// The Go side reads the same file (internal/pkg/keywire, internal/spec). Each value here is typed, so a field that is
// missing, renamed or too many fails the type check, and one that differs from the example fails the test.
const { owner, request_fields: f } = vectors;

it("the owner's examples are what the apps send and read", () => {
  const helper = "65b60673d6ed884b";
  const approve: Approve = { helper, round: 1, warn: "unknown" };
  const again: Approve = { helper, round: 2, warn: "unknown", unblock: true };
  const answer: Answer = { sealed: vectors.sealed_by_go, seen_warn: "unknown" };
  const row: KeyRequestRow = {
    id: f.id,
    machine: f.machine,
    warned: "unknown",
    request: vectors.request,
    sig: vectors.sig,
    state: "closed",
    result: "off",
    uses: 0,
    status: 0,
    mine: true,
    last_report_missing: true,
  };
  expect(owner.approve).toEqual(approve);
  expect(owner.allow_again).toEqual(again);
  expect(owner.answer).toEqual(answer);
  expect(owner.row).toEqual(row);
});

it("the example request has every field a card reads", () => {
  const { v, kind, key, says_agent, says_task, says_why, admin, ...rest } = f;
  const request: Omit<KeyRequest, "v" | "kind" | "admin" | "key"> = {
    ...rest,
    saysAgent: says_agent,
    saysTask: says_task,
    saysWhy: says_why,
  };
  expect([v, kind, admin, Object.keys(request).length]).toEqual([1, "key", "no", 15]);
  expect(key).toMatch(/^[\w-]{1622}$/); // 1,216 bytes
  expect(JSON.parse(vectors.request)).toEqual(f);
});

it("the example words are eight, at their places in the list", () => {
  expect([vectors.words.length, new Set(vectors.words_index).size]).toEqual([8, 8]);
});
