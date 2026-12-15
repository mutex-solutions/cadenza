import { appRequest } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";

/** The JSON forms of WebAuthn (Level 3); not in every TypeScript DOM lib yet. */
interface JSONCredentialStatics {
  parseRequestOptionsFromJSON(o: unknown): PublicKeyCredentialRequestOptions;
  parseCreationOptionsFromJSON(o: unknown): PublicKeyCredentialCreationOptions;
}
interface JSONCredential {
  toJSON(): unknown;
}

function statics(): JSONCredentialStatics {
  const pkc = (globalThis as { PublicKeyCredential?: Partial<JSONCredentialStatics> }).PublicKeyCredential;
  if (!pkc?.parseRequestOptionsFromJSON || !pkc.parseCreationOptionsFromJSON || !navigator.credentials) {
    throw new Error("This browser can't use passkeys. Sign in another way, or update the browser.");
  }
  return pkc as JSONCredentialStatics;
}

/** Whether this browser can use passkeys at all. */
export function passkeysSupported(): boolean {
  try {
    statics();
    return true;
  } catch {
    return false;
  }
}

/** Asks the device for a passkey (face, fingerprint or PIN) and returns its answer as JSON. */
export async function getPasskey(options: unknown): Promise<unknown> {
  const publicKey = statics().parseRequestOptionsFromJSON(options);
  const cred = (await navigator.credentials.get({ publicKey })) as unknown as JSONCredential | null;
  if (!cred) throw new Error("No passkey was chosen.");
  return cred.toJSON();
}

/** Asks the device to make a new passkey and returns its answer as JSON. */
export async function createPasskey(options: unknown): Promise<unknown> {
  const publicKey = statics().parseCreationOptionsFromJSON(options);
  const cred = (await navigator.credentials.create({ publicKey })) as unknown as JSONCredential | null;
  if (!cred) throw new Error("No passkey was made.");
  return cred.toJSON();
}

/**
 * When an app opened this sign-in (?app_challenge=&app_redirect=), hands it a
 * one-time code and goes back to the app; returns false when no app is waiting.
 */
export async function handOffToApp(client: Client, search: string, go: (url: string) => void): Promise<boolean> {
  const req = appRequest(search);
  if (!req) return false;
  const out = await client.call("app-code", { body: { challenge: req.challenge, redirect: req.redirect } });
  go(out.url);
  return true;
}
