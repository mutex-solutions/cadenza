import { describe, expect, it } from "vitest";
import { accountActions, accountName, firstName, importExport, importSummary, isAdmin, megabytes, roleLabel } from "./accounts.ts";
import { ApiError, createClient } from "@cadenza/app-transport";

const owner = { owner_id: "o1", role: "owner" };
const admin = { owner_id: "o2", role: "admin" };
const member = { owner_id: "o3", role: "member" };

describe("accounts", () => {
  it("labels roles as the mock does", () => {
    expect(roleLabel("owner")).toBe("Owner");
    expect(roleLabel("admin")).toBe("Admin: manages accounts, sign-in and reports");
    expect(roleLabel("member")).toBe("Member");
  });

  it("knows who runs the server", () => {
    expect(isAdmin(owner)).toBe(true);
    expect(isAdmin(admin)).toBe(true);
    expect(isAdmin(member)).toBe(false);
    expect(isAdmin(null)).toBe(false);
  });

  it("offers no buttons on the owner or on yourself", () => {
    expect(accountActions(admin, { id: "o1", role: "owner" })).toEqual({ setRole: null, suspend: false });
    expect(accountActions(admin, { id: "o2", role: "admin" })).toEqual({ setRole: null, suspend: false });
  });

  it("lets admins change members and only the owner change admins", () => {
    expect(accountActions(admin, { id: "x", role: "member" })).toEqual({ setRole: "admin", suspend: true });
    expect(accountActions(admin, { id: "y", role: "admin" })).toEqual({ setRole: null, suspend: false });
    expect(accountActions(owner, { id: "y", role: "admin" })).toEqual({ setRole: "member", suspend: true });
    expect(accountActions(member, { id: "x", role: "member" })).toEqual({ setRole: null, suspend: false });
  });

  it("formats names, sizes and import results", () => {
    expect(accountName({ id: "o", name: "", email: "mai@acme.dev" })).toBe("mai@acme.dev");
    expect(accountName({ id: "o", name: "Mai Tran", email: "mai@acme.dev" })).toBe("Mai Tran");
    expect(firstName("Alex Le")).toBe("Alex");
    expect(megabytes(0)).toBe("0 MB");
    expect(megabytes(512 * 1024)).toBe("0.5 MB");
    expect(megabytes(25 * 1024 * 1024)).toBe("25 MB");
    expect(importSummary({ artifacts: 1, files: 3 })).toBe("Added 1 artifact and 3 files");
  });

  /** A fake server: records each request and answers /v1/me with a CSRF value. */
  function server(answer: () => Response) {
    const seen: { url: string; init: RequestInit }[] = [];
    const fetch = (async (url: RequestInfo | URL, init: RequestInit = {}) => {
      seen.push({ url: String(url), init });
      if (String(url).endsWith("/v1/me")) return new Response(JSON.stringify({ owner_id: "o1", csrf: "learned" }), { status: 200 });
      return answer();
    }) as typeof globalThis.fetch;
    return { fetch, seen };
  }
  const imported = () => new Response(JSON.stringify({ artifacts: 2, files: 1 }), { status: 200 });

  it("sends an import as the raw file, with the session's cookie and CSRF value, on one origin", async () => {
    const s = server(imported);
    const client = createClient({ fetch: s.fetch, csrf: () => "from-cookie" });
    const file = new Blob(["zip"], { type: "application/zip" });
    await expect(importExport(client, file)).resolves.toEqual({ artifacts: 2, files: 1 });
    const { url, init } = s.seen.at(-1)!; // eslint-disable-line @typescript-eslint/no-non-null-assertion -- the fake recorded the call just made
    expect(url).toBe("/v1/account/import");
    expect(init.method).toBe("POST");
    expect(init.body).toBe(file);
    expect(init.credentials).toBe("same-origin");
    const headers = init.headers as Record<string, string>;
    expect(headers["Content-Type"]).toBe("application/zip");
    expect(headers["X-Cadenza-CSRF"]).toBe("from-cookie");
  });

  it("sends an import to an API on another origin with the CSRF value it learned (split web app and API)", async () => {
    const s = server(imported);
    const client = createClient({ baseUrl: "https://cadenza-api.example.com", fetch: s.fetch, csrf: () => undefined });
    await importExport(client, new Blob(["zip"]));
    const { url, init } = s.seen.at(-1)!; // eslint-disable-line @typescript-eslint/no-non-null-assertion -- the fake recorded the call just made
    expect(url).toBe("https://cadenza-api.example.com/v1/account/import");
    expect(init.credentials).toBe("include");
    expect((init.headers as Record<string, string>)["X-Cadenza-CSRF"]).toBe("learned");
  });

  it("sends an import from the phone app with its Bearer token and no CSRF value", async () => {
    const s = server(imported);
    const client = createClient({ baseUrl: "https://cadenza.example.com", token: () => "tok", fetch: s.fetch });
    await importExport(client, new Blob(["zip"]));
    const headers = s.seen.at(-1)?.init.headers as Record<string, string>;
    expect(headers.Authorization).toBe("Bearer tok");
    expect(headers["X-Cadenza-CSRF"]).toBeUndefined();
  });

  it("turns a refused import into an ApiError with the server's words", async () => {
    const s = server(() => new Response(JSON.stringify({ error: { kind: "conflict", message: "already here" } }), { status: 409 }));
    const err = await importExport(createClient({ fetch: s.fetch }), new Blob(["x"])).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).message).toBe("already here");
  });
});
