/**
 * Tools that take the examples for signed, so the tests of a screen can show a card. NEVER for an app: they check no
 * signature, and what they "seal" is an example that holds none of what was typed. They do tell one row from another.
 */
import { fakeKeyTools } from "../fake.ts";
import vectors from "../testdata/vectors.json";
import type { Checked, KeyPair, KeyRequest, KeyTools, Row, Why } from "../types.ts";

const bytes = (text: string) => Uint8Array.from(atob(text.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));

function readRequest(body: string): KeyRequest {
  const { key, says_agent, says_task, says_why, ...rest } = JSON.parse(body) as typeof vectors.request_fields;
  return { ...rest, key: bytes(key), saysAgent: says_agent, saysTask: says_task, saysWhy: says_why } as KeyRequest;
}

function readPair(body: string): KeyPair {
  const pair = JSON.parse(body) as Omit<KeyPair, "public"> & { public: string };
  return { ...pair, public: bytes(pair.public) };
}

const sameRow = (a: Row, b: Row) => a.account === b.account && a.machine === b.machine;

/** refuse: how every check ends instead. The eight words are those of the example. */
export function trustingTools(refuse?: Exclude<Why, "late" | "not-paired">): KeyTools {
  let seals = 0;
  const checkRequest: KeyTools["crypto"]["checkRequest"] = (body, _sig, pin, expected, nowSeconds): Checked => {
    if (!pin) return { ok: false, why: "not-paired" };
    if (refuse) return { ok: false, why: refuse };
    const request = readRequest(body);
    if (request.id !== expected.id || request.server !== pin.server || !sameRow(request, expected)) return { ok: false, why: "changed" };
    const late = nowSeconds > request.deadline || request.asked - nowSeconds > 120;
    return late ? { ok: false, why: "late", request } : { ok: true, request };
  };
  const tools = fakeKeyTools();
  return {
    ...tools,
    crypto: {
      checkRequest,
      checkPair: (body, _sig, expected) => {
        if (refuse) return { ok: false, why: refuse };
        const pair = readPair(body);
        return sameRow(pair, expected) ? { ok: true, pair } : { ok: false, why: "changed" };
      },
      /** Other bytes than the time before, as a real one. They open for the example request only. */
      sealAnswer: async (body) => {
        if (body !== vectors.request) throw new Error("There is a sealed example for the example request only.");
        return seals++ % 2 ? vectors.sealed_again_by_go : vectors.sealed_by_go;
      },
    },
    pins: { ...tools.pins, words: () => [...vectors.words] },
  };
}
