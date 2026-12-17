import * as Crypto from "expo-crypto";
import * as WebBrowser from "expo-web-browser";
import { APP_REDIRECT, createPkce, exchangeCode, readSignInReturn, signInUrl, sourceApiUrl } from "@cadenza/app-state";
import type { SourceToken } from "../lib/sourceStore";
import { deviceName } from "./deviceName";

const crypto = {
  random: (n: number) => Crypto.getRandomBytes(n),
  sha256: async (data: Uint8Array) => new Uint8Array(await Crypto.digest(Crypto.CryptoDigestAlgorithm.SHA256, new Uint8Array(data))),
};

/**
 * Signs in to a source in the browser (R43, R51): the server's own page
 * (passkey, email link, SSO) comes back to the app with a one-time code,
 * which the app redeems with its PKCE verifier. Resolves null when the
 * person closes the browser. The page is on the address people know (the
 * hosted service's web host, where its passkeys live); the code is redeemed
 * at its API.
 */
export async function signInInBrowser(origin: string): Promise<SourceToken | null> {
  const pkce = await createPkce(crypto);
  const result = await WebBrowser.openAuthSessionAsync(signInUrl(origin, pkce), APP_REDIRECT, { preferEphemeralSession: false });
  if (result.type !== "success") return null;
  const back = readSignInReturn(result.url, pkce.state);
  if (!back.ok) throw new Error(back.error);
  const tokens = await exchangeCode(
    (input, init) => globalThis.fetch(input, init),
    sourceApiUrl(origin),
    back.code,
    pkce.verifier,
    deviceName(),
  );
  return { kind: "app", ...tokens };
}
