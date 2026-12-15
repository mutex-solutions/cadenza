import { describe, expect, it } from "vitest";
import { accountActions, accountName, firstName, importExport, importSummary, isAdmin, megabytes, roleLabel } from "./accounts.ts";
import { ApiError } from "@cadenza/app-transport";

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

  it("sends an import as the raw file and reads the answer", async () => {
    let seen: RequestInit | undefined;
    const fetch = (async (_url: RequestInfo | URL, init?: RequestInit) => {
      seen = init;
      return new Response(JSON.stringify({ artifacts: 2, files: 1 }), { status: 200 });
    }) as typeof globalThis.fetch;
    const file = new Blob(["zip"], { type: "application/zip" });
    await expect(importExport(file, { fetch })).resolves.toEqual({ artifacts: 2, files: 1 });
    expect(seen?.method).toBe("POST");
    expect(seen?.body).toBe(file);
    expect((seen?.headers as Record<string, string>)["Content-Type"]).toBe("application/zip");
  });

  it("turns a refused import into an ApiError with the server's words", async () => {
    const fetch = (async () =>
      new Response(JSON.stringify({ error: { kind: "conflict", message: "already here" } }), { status: 409 })) as typeof globalThis.fetch;
    const err = await importExport(new Blob(["x"]), { fetch }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).message).toBe("already here");
  });
});
