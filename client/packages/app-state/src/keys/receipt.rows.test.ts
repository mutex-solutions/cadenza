import type { Client } from "@cadenza/app-transport";
import type { Admin, KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { heardFeatures } from "../serverFeatures.ts";
import { historyFace, Receipt, receiptFace, RequestHistory, type ReceiptTools } from "./receipt.ts";

const NOW = 1_800_000_000;
const strongest = (...all: Admin[]) => (all.includes("yes") ? "yes" : all.includes("unknown") ? "unknown" : "no");
const signed = {
  address: "https://registry.npmjs.org:443",
  fields: [{ label: "npm token" }],
  asked: NOW - 60,
  deadline: NOW + 540,
  admin: "no" as Admin,
};

beforeEach(() => void vi.useFakeTimers({ now: NOW * 1000 }));
afterEach(() => void vi.useRealTimers());

const row = (machine: string, state: string): KeyRequestRow => ({
  ...{ id: "kr_1", machine, warned: "no", request: JSON.stringify(signed), sig: "sig", state, result: "", uses: 0, status: 0 },
  ...{ mine: false, last_report_missing: false },
});
const nothing = { title: "A request", about: undefined, toComputer: "Go to the computer" };
const words = {
  ...{ computer: "Computer", key: "Key", notReported: "", unknown: { title: String } },
  ...{ used: String, lastReply: String, sentAdmin: String, sentUnknown: String },
};

/** A server that lies, and a device that compared only Studio, which is m_1. */
function world(...requests: KeyRequestRow[]) {
  const w = { requests, me: async () => ({ owner_id: "o_1" }) };
  const call = async (name: string) => (name === "me" ? w.me() : { requests: w.requests });
  const client = { call, baseUrl: "https://a.example" } as unknown as Client;
  heardFeatures(client, ["agent-keys"]);
  const studio = { pub: new Uint8Array([1]), server: "https://a.example", name: "Studio", user: "dana", warn: "no" as Admin };
  const readPin = vi.fn(async (_store: null, place: { machine: string }) => (place.machine === "m_1" ? studio : undefined));
  const tools: ReceiptTools<null> = {
    crypto: {
      checkRequest: (_body, _sig, pin, at) =>
        pin && at.machine === "m_1" ? { ok: true, request: signed } : { ok: false, why: "not-paired" },
    },
    pins: { readPin, savePin: async (_store, _place, pin) => pin },
    store: null,
  };
  const source = { client, tools, strongest } as const;
  const history = new RequestHistory(source);
  const faces = () => {
    const { rows = [], known } = history.getState();
    return rows.map((r) => ({ machine: r.machine, ...historyFace(r, known.get(r.id)) }));
  };
  return { w, readPin, source, history, faces };
}

it("the history gives a computer's name and address only to the row it checked", async () => {
  const { history, faces } = world(row("m_other", "waiting"), row("m_1", "closed"));
  history.start();
  await vi.advanceTimersByTimeAsync(100);
  expect(faces()).toMatchObject([{ machine: "m_other", ...nothing }]);
});

it.each([
  ["first", ["m_1", "m_other"]],
  ["last", ["m_other", "m_1"]],
])("of two rows with one id only the one that waits shows, and it is the one that was checked (sent %s)", async (_name, machines) => {
  const { history, faces, readPin } = world(...machines.map((m) => row(m, m === "m_1" ? "waiting" : "closed")));
  history.start();
  await vi.advanceTimersByTimeAsync(100);
  expect(faces()).toMatchObject([{ machine: "m_1", title: "registry.npmjs.org", outcome: "Waiting for you", toComputer: "Go to Studio" }]);
  expect(readPin.mock.calls.map(([, place]) => place.machine)).toEqual(["m_1"]);
});

it("another computer's row that comes later under the same id gets nothing of the one that was checked", async () => {
  const { w, history, faces, readPin } = world(row("m_1", "closed"));
  history.start();
  await vi.advanceTimersByTimeAsync(100);
  expect(faces()).toMatchObject([{ title: "registry.npmjs.org" }]);
  w.requests = [row("m_other", "closed")];
  readPin.mockReturnValue(new Promise(() => undefined)); // so the new row is never checked
  void history.load();
  await vi.advanceTimersByTimeAsync(100);
  expect(faces()).toMatchObject([{ machine: "m_other", ...nothing }]);
});

it.each<[string, Partial<KeyRequestRow>]>([
  ["id", { id: "kr_2" }],
  ["computer", { machine: "m_other" }],
  ["text", { request: "{}" }],
  ["signature", { sig: "another" }],
])("a receipt whose row comes with another %s keeps no name while that isn't checked", async (_name, over) => {
  const { source, readPin } = world();
  const receipt = new Receipt(source);
  const face = (r: KeyRequestRow) => receiptFace(r, receipt.getState().known, strongest, words);
  const first = row("m_1", "live");
  receipt.show(first, () => undefined);
  await vi.advanceTimersByTimeAsync(0);
  expect(face(first).address).toBe("registry.npmjs.org");
  // How it stands may change: that is the server's word.
  expect(face({ ...first, state: "closed", uses: 2 }).address).toBe("registry.npmjs.org");
  readPin.mockRejectedValue(new Error("no pins"));
  const next = { ...first, ...over };
  receipt.show(next, () => undefined);
  await vi.advanceTimersByTimeAsync(0);
  expect(receipt.getState().unchecked).toEqual(new Error("no pins"));
  expect(face(next)).toMatchObject({ address: undefined, lines: [{ name: "Use" }, { name: "Answered" }] });
  expect(JSON.stringify(face(next))).not.toContain("Studio");
});
