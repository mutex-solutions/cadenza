import { decode, encode, utf8 } from "./b64.ts";

/** Reads a PEM private key (PKCS #8) into its DER bytes. */
export function pemBytes(pem: string): Uint8Array<ArrayBuffer> {
  return decode(
    pem
      .replace(/-----(BEGIN|END) PRIVATE KEY-----/g, "")
      .replace(/\s+/g, "")
      .replace(/\+/g, "-")
      .replace(/\//g, "_"),
  );
}

/** A signing key for one JWT algorithm. */
export type Signer = { alg: "RS256" | "ES256"; key: CryptoKey };

/** Imports a PEM key for RS256 (Google service accounts) or ES256 (APNs .p8 keys). */
export async function signer(alg: Signer["alg"], pem: string): Promise<Signer> {
  const params = alg === "RS256" ? { name: "RSASSA-PKCS1-v1_5", hash: "SHA-256" } : { name: "ECDSA", namedCurve: "P-256" };
  return { alg, key: await crypto.subtle.importKey("pkcs8", pemBytes(pem), params, false, ["sign"]) };
}

/** Signs a JWT with the given header fields and claims. */
export async function sign(s: Signer, header: Record<string, string>, claims: Record<string, unknown>): Promise<string> {
  const part = (v: unknown) => encode(utf8(JSON.stringify(v)));
  const input = `${part({ ...header, alg: s.alg, typ: "JWT" })}.${part(claims)}`;
  const algo = s.alg === "RS256" ? { name: "RSASSA-PKCS1-v1_5" } : { name: "ECDSA", hash: "SHA-256" };
  const sig = new Uint8Array(await crypto.subtle.sign(algo, s.key, utf8(input)));
  return `${input}.${encode(sig)}`;
}
