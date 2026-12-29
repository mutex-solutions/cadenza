import { PlainError } from "@cadenza/app-transport";
import { Platform } from "react-native";
import * as Crypto from "expo-crypto";
import * as WebBrowser from "expo-web-browser";
import { APP_REDIRECT, createPkce, exchangeCode, readSignInReturn, signInUrl } from "@cadenza/app-state";
import { signInFetch } from "../lib/signInClient";
import type { SourceToken } from "../lib/sourceStore";
import { deviceName } from "./deviceName";
import { DEV_APP } from "./devApp";

/**
 * Where the browser comes back to. On Android the address picks the app, so the development app has its own, which
 * servers before v0.3.5 refuse. iOS gives the return to the app that asked, so there the usual one works everywhere.
 */
const redirect = () => (DEV_APP && Platform.OS === "android" ? "cadenza-dev://signin" : APP_REDIRECT);

const crypto = {
  random: (n: number) => Crypto.getRandomBytes(n),
  sha256: async (data: Uint8Array) => new Uint8Array(await Crypto.digest(Crypto.CryptoDigestAlgorithm.SHA256, new Uint8Array(data))),
};

/**
 * Signs in to a source in the browser: the server's own page (passkey, email
 * link, SSO) comes back to the app with a one-time code, which the app redeems
 * with its PKCE verifier. Resolves null when the person closes the browser.
 * The page is on the address people know (the hosted service's web host, where
 * its passkeys live); the code is redeemed at its API.
 */
export async function signInInBrowser(origin: string, check?: () => Promise<string>): Promise<SourceToken | null> {
  const pkce = await createPkce(crypto);
  const back = redirect();
  const result = await WebBrowser.openAuthSessionAsync(signInUrl(origin, pkce, back), back, { preferEphemeralSession: false });
  if (result.type !== "success") return null;
  const answer = readSignInReturn(result.url, pkce.state);
  if (!answer.ok) throw new PlainError(answer.error);
  const tokens = await exchangeCode(signInFetch, check ? await check() : origin, answer.code, pkce.verifier, deviceName());
  return { kind: "app", ...tokens };
}
