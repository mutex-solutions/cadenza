import { describe, expect, it } from "vitest";
import {
  accountActions,
  accountName,
  exportSummary,
  firstName,
  importExport,
  importSummary,
  isAdmin,
  megabytes,
  roleLabel,
} from "./accounts.ts";
import { ApiError, createClient } from "@cadenza/app-transport";

const owner = { owner_id: "o1", role: "owner" };
const admin = { owner_id: "o2", role: "admin" };
const member = { owner_id: "o3", role: "member" };

describe("accounts", () => {
  it("labels roles", () => {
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
    expect(accountName({ id: "o_owner", role: "owner", name: "", email: "" })).toBe("Owner");
    expect(accountName({ id: "o", name: "", email: "mai@acme.dev" })).toBe("mai@acme.dev");
    expect(accountName({ id: "o", name: "Mai Tran", email: "mai@acme.dev" })).toBe("Mai Tran");
    expect(firstName("Alex Le")).toBe("Alex");
    expect(megabytes(0)).toBe("0 MB");
    expect(megabytes(37)).toBe("37 B");
    expect(megabytes(48 * 1024)).toBe("48 KB");
    expect(megabytes(512 * 1024)).toBe("0.5 MB");
    expect(megabytes(25 * 1024 * 1024)).toBe("25 MB");
    expect(importSummary({ artifacts: 1, files: 3 })).toBe("Added 1 artifact and 3 files");
    expect(importSummary({ artifacts: 1, files: 3, missing_files: 1 })).toBe(
      "Added 1 artifact and 3 files. 1 file was missing or damaged in the export, so the artifacts that used it were imported without it. Keep the original account.",
    );
    expect(importSummary({ artifacts: 1, files: 3, left_out: [{ kind: "block", name: "week-card" }] })).toBe(
      "Added 1 artifact and 3 files. Left out, because this server can't use them: block week-card. Keep the original account.",
    );
  });

  it("says how an export ended", () => {
    expect(exportSummary({ state: "done", files: 1, missing_files: 0 })).toBe(
      "The export has your artifacts and 1 file. No files are missing. Before you delete this account, import the export or open it, and check that what you need is there.",
    );
    expect(exportSummary({ state: "done", files: 4, missing_files: 2 })).toBe(
      "The export has your artifacts and 4 files. 2 files are missing or damaged: the index.html in it lists them. Before you delete this account, import the export or open it, and check that what you need is there.",
    );
    expect(exportSummary({ state: "failed", files: 0, missing_files: 0 })).toBe(
      "The export stopped before it was complete. Download it again.",
    );
  });

  /** A fake server: records each request and answers /api/v1/me with a CSRF value. */
  function server(answer: () => Response) {
    const seen: { url: string; init: RequestInit }[] = [];
    const fetch = (async (url: RequestInfo | URL, init: RequestInit = {}) => {
      seen.push({ url: String(url), init });
      if (String(url).endsWith("/api/v1/me")) return new Response(JSON.stringify({ owner_id: "o1", csrf: "learned" }), { status: 200 });
      return answer();
    }) as typeof globalThis.fetch;
    return { fetch, seen };
  }
  const imported = () => new Response(JSON.stringify({ artifacts: 2, files: 1 }), { status: 200 });

  it("sends an import as the raw file, with the session's cookie and CSRF value, on one origin", async () => {
    const s = server(imported);
    const client = createClient({ fetch: s.fetch, csrf: () => "from-cookie" });
    const file = new Blob(["zip"], { type: "application/zip" });
    await expect(importExport(client, file, "o1")).resolves.toEqual({ artifacts: 2, files: 1 });
    const { url, init } = s.seen.at(-1)!;
    expect(url).toBe("/api/v1/account/import?account=o1");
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
    await importExport(client, new Blob(["zip"]), "o1");
    const { url, init } = s.seen.at(-1)!;
    expect(url).toBe("https://cadenza-api.example.com/api/v1/account/import?account=o1");
    expect(init.credentials).toBe("include");
    expect((init.headers as Record<string, string>)["X-Cadenza-CSRF"]).toBe("learned");
  });

  it("sends an import from the phone app with its Bearer token and no CSRF value", async () => {
    const s = server(imported);
    const client = createClient({ baseUrl: "https://cadenza.example.com", token: () => "tok", fetch: s.fetch });
    await importExport(client, new Blob(["zip"]), "o1");
    const headers = s.seen.at(-1)?.init.headers as Record<string, string>;
    expect(headers.Authorization).toBe("Bearer tok");
    expect(headers["X-Cadenza-CSRF"]).toBeUndefined();
  });

  it("turns a refused import into an ApiError with the server's words", async () => {
    const s = server(() => new Response(JSON.stringify({ error: { kind: "conflict", message: "already here" } }), { status: 409 }));
    const err = await importExport(createClient({ fetch: s.fetch }), new Blob(["x"]), "o1").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).message).toBe("already here");
  });
});
