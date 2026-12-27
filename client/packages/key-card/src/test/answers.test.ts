/** What a helper can open from the examples, and what the screen must send as a string. */
import { Chacha20Poly1305 } from "@hpke/chacha20poly1305";
import { CipherSuite, HkdfSha256 } from "@hpke/core";
import { XWing } from "@hpke/hybridkem-x-wing";
import { expect, it } from "vitest";
import vectors from "../testdata/vectors.json";
import { playSteps, screenSteps } from "./stories.ts";

const answers = (name: string) => screenSteps(name).filter((s) => s.route === "key-answer" && s.status === 200);

it("does not accept a list in place of the sealed string", async () => {
  const steps = answers("stopped during use");
  const { client } = playSteps(steps);
  const call = client.call as unknown as (name: string, options: object) => Promise<unknown>;
  const params = { id: vectors.request_fields.id };
  await expect(call("key-answer", { params, body: { sealed: [vectors.sealed_by_go], seen_warn: "no" } })).rejects.toThrow(/^got /);
});

const hex = (s: string) => Uint8Array.from(s.match(/../g) ?? [], (pair) => parseInt(pair, 16));

it.each(["a key, from pairing to the end", "a warning that grows before the key is sent"])(
  "the helper can open the successful answer in %s",
  async (name) => {
    const sealed = answers(name)[0]?.send?.sealed;
    if (typeof sealed !== "string") throw new Error("No sealed answer");
    const bytes = Uint8Array.from(atob(sealed.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));
    const suite = new CipherSuite({ kem: new XWing(), kdf: new HkdfSha256(), aead: new Chacha20Poly1305() });
    const recipientKey = await suite.kem.deserializePrivateKey(hex(vectors.recipient_seed_hex));
    const info = new Uint8Array([...new TextEncoder().encode("cadenza key answer v1\n"), ...hex(vectors.request_sha256_hex)]);
    const plain = await suite.open({ recipientKey, info, enc: bytes.slice(0, 1120) }, bytes.slice(1120));
    expect(plain.byteLength).toBe(1024);
  },
);
