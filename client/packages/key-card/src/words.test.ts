import { sha256 } from "@noble/hashes/sha2.js";
import { bytesToHex } from "@noble/hashes/utils.js";
import { describe, expect, it } from "vitest";
import vectors from "./testdata/vectors.json";
import type { KeyPair } from "./types.ts";
import { wordlist } from "./wordlist.ts";
import { words } from "./words.ts";

const f = vectors.request_fields;
const pub = Uint8Array.from(atob(vectors.helper_public.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));
const pair: KeyPair = {
  server: f.server,
  account: f.account,
  machine: f.machine,
  user: vectors.words_user,
  helper: vectors.helper_id,
  os: "linux",
  public: pub,
  at: 1,
};

describe("the eight words", () => {
  it("are those the computer shows", () => {
    expect(words(pair)).toEqual(vectors.words);
    expect(vectors.words_index.map((i) => wordlist[i])).toEqual(vectors.words);
  });

  it("change with everything they stand for, and with nothing else", () => {
    const other = pub.slice();
    other[31] = 1;
    for (const change of [{ server: "https://b.example" }, { account: "o_1" }, { machine: "m_1" }, { user: "minh" }, { public: other }])
      expect(words({ ...pair, ...change })).not.toEqual(vectors.words);
    expect(words({ ...pair, at: 2, os: "darwin" })).toEqual(vectors.words);
  });

  it("come from the BIP-39 list, unchanged", () => {
    const text = new TextEncoder().encode(`${wordlist.join("\n")}\n`);
    // The hash of english.txt in bitcoin/bips, which is also internal/pkg/keywire/words.txt.
    expect(bytesToHex(sha256(text))).toBe("2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda");
  });
});
