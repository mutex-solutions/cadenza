import { appRequest } from "@cadenza/app-state/web";
import { PlainError, type Client } from "@cadenza/app-transport";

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
    throw new PlainError("This browser can't use passkeys. Sign in another way, or update the browser.");
  }
  return pkc as JSONCredentialStatics;
}

/** Runs the device's passkey prompt; a prompt that was closed, timed out or found no passkey says so in plain words. */
async function prompt(ask: () => Promise<unknown>, refused: string, taken = refused): Promise<JSONCredential | null> {
  try {
    return (await ask()) as JSONCredential | null;
  } catch (e) {
    // The browser's own text for these is a sentence of specification with a link in it.
    const name = (e as { name?: string } | null)?.name;
    if (name === "NotAllowedError" || name === "AbortError") throw new PlainError(refused, { cause: e });
    if (name === "InvalidStateError") throw new PlainError(taken, { cause: e });
    if (name === "SecurityError") throw new PlainError("Passkeys don't work at this address. Sign in another way.", { cause: e });
    throw new PlainError("The passkey didn't work. Try again, or sign in another way.", { cause: e });
  }
}

/** Asks the device for a passkey (face, fingerprint or PIN) and returns its answer as JSON. */
export async function getPasskey(options: unknown): Promise<unknown> {
  const publicKey = statics().parseRequestOptionsFromJSON(options);
  const cred = await prompt(
    () => navigator.credentials.get({ publicKey }),
    "No passkey was used. This device may not have one for this server, or the prompt was closed. Try again, or sign in another way.",
  );
  if (!cred) throw new PlainError("No passkey was chosen.");
  return cred.toJSON();
}

/** Asks the device to make a new passkey and returns its answer as JSON. */
export async function createPasskey(options: unknown): Promise<unknown> {
  const publicKey = statics().parseCreationOptionsFromJSON(options);
  const cred = await prompt(
    () => navigator.credentials.create({ publicKey }),
    "No passkey was made: the prompt was closed or timed out. Try again.",
    "This device already has a passkey for this account.",
  );
  if (!cred) throw new PlainError("No passkey was made.");
  return cred.toJSON();
}

/**
 * When an app opened this sign-in (?app_challenge=&app_redirect=), hands it a one-time code and goes back to it;
 * returns false when no app is waiting.
 */
export async function handOffToApp(client: Client, search: string, go: (url: string) => void): Promise<boolean> {
  const req = appRequest(search);
  if (!req) return false;
  const out = await client.call("app-code", { body: { challenge: req.challenge, redirect: req.redirect } });
  go(out.url);
  return true;
}
