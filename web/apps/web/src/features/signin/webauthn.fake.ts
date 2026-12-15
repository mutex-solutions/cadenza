import { vi } from "vitest";

/**
 * A virtual authenticator for component tests: stubs PublicKeyCredential's
 * JSON parsers and navigator.credentials, answering with a fixed credential.
 */
export function stubPasskeys(answer: unknown = { id: "cred-1", type: "public-key" }) {
  const parsed: unknown[] = [];
  vi.stubGlobal("PublicKeyCredential", {
    parseRequestOptionsFromJSON: (o: unknown) => (parsed.push(o), { parsed: o }),
    parseCreationOptionsFromJSON: (o: unknown) => (parsed.push(o), { parsed: o }),
  });
  const cred = { toJSON: () => answer };
  const get = vi.fn(async () => cred);
  const create = vi.fn(async () => cred);
  Object.defineProperty(navigator, "credentials", { value: { get, create }, configurable: true });
  return { parsed, get, create };
}
