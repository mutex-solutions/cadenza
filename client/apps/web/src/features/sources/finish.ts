import { exchangeCode, readSignInReturn } from "@cadenza/app-state";
import { createClient, PlainError } from "@cadenza/app-transport";
import { enterSource } from "../../app/unsentStore.ts";
import type { SourceRegistry } from "./registry.ts";
import type { Pending } from "./sourceModel.ts";

/** How long a sign-in may take before its verifier is no good (the code itself lasts less). */
const PENDING_TTL = 10 * 60_000;

function parsePending(raw: unknown, now: number): Pending | null {
  try {
    const v = JSON.parse(typeof raw === "string" ? raw : "null") as Partial<Pending> | null;
    if (!v) return null;
    const { id, url, verifier, state, account, at } = v;
    const full = [id, url, verifier, state, account].every((x) => typeof x === "string" && x !== "");
    if (!full || typeof at !== "number" || now - at > PENDING_TTL || at > now + 60_000) return null;
    return v as Pending;
  } catch {
    return null;
  }
}

/**
 * finishSignIn redeems the code a source's sign-in came back with. The sign-in counts only for the home account
 * that started it, while web sources are on, and is used up before the code is redeemed.
 */
export async function finishSignIn(r: SourceRegistry, returnUrl: string, deviceName: string, account: string): Promise<string> {
  const pending = parsePending(r.takePending(), r.now());
  if (!pending) throw new PlainError("That sign-in has expired. Add the server again.");
  if (!r.getState().enabled) throw new PlainError("This server doesn't let its web app add other servers.");
  r.setAccount(account);
  if (!account || pending.account !== account)
    throw new PlainError("You signed in to this server as someone else since. Sign in to the source again.");
  const back = readSignInReturn(returnUrl, pending.state);
  if (!back.ok) throw new PlainError(back.error);
  const s = r.source(pending.id);
  if (!s || s.url !== pending.url) throw new PlainError("That server isn't in your list any more.");
  // The code and verifier go to the source itself, never on to wherever a redirect points.
  const direct: typeof fetch = (input, init) => r.fetch(input, { ...init, redirect: "error" });
  const tokens = await exchangeCode(direct, s.url, back.code, pending.verifier, deviceName);
  const as = createClient({ baseUrl: s.url, token: () => tokens.access, fetch: direct });
  const me = await as.call("me").catch(() => undefined);
  // Anything may have changed while the code was redeemed: keep the tokens only if nothing did.
  if (!r.current(account)) throw new PlainError("This server's settings changed. Sign in to the source again.");
  if (!r.listed(s.id, s.url)) throw new PlainError("That server was removed.");
  // Before the sign-in counts: nobody finds what someone else wrote there.
  enterSource(s.id, me?.owner_id, me?.server_id);
  r.tokens.set(s.id, tokens);
  return s.id;
}
