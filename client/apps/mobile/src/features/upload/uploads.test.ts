import { describe, expect, it, vi } from "vitest";
import { createClient } from "@cadenza/app-transport";
import { fileLine, publishUpload, storedType, uploadAudienceApplied, uploadRetryId, uploadTitle } from "./uploads";

describe("storedType", () => {
  it.each([
    ["image/png", "image/png"],
    ["application/pdf; charset=binary", "application/pdf"],
    ["IMAGE/JPEG", "image/jpeg"],
    ["application/vnd.openxmlformats-officedocument.wordprocessingml.document", "application/octet-stream"],
    [null, "application/octet-stream"],
  ])("%s → %s", (mime, want) => expect(storedType(mime)).toBe(want));
});

describe("upload sheet lines", () => {
  it("names the kind and size", () => {
    expect(fileLine({ uri: "u", name: "brand-guide.pdf", type: "application/pdf", size: 2_400_000 })).toBe("PDF · 2.3 MB");
    expect(fileLine({ uri: "u", name: "notes", type: "text/plain" })).toBe("File");
  });
  it("titles one or several files", () => {
    const f = (name: string) => ({ uri: name, name, type: "x" });
    expect(uploadTitle([f("a.pdf")])).toBe("a.pdf");
    expect(uploadTitle([f("a.pdf"), f("b.png"), f("c.csv")])).toBe("a.pdf and 2 more");
  });
  it("names a phone upload retry id", () => {
    expect(uploadRetryId()).toMatch(/^phone-/);
  });
});

describe("publishUpload", () => {
  it("publishes the stored files as one artifact with this source's token", async () => {
    const fetchFn = vi.fn(
      async () =>
        new Response(JSON.stringify({ artifact_id: "a1", post_id: "p1", version: 1, rule: "owner", hidden: false }), { status: 200 }),
    );
    const client = createClient({ baseUrl: "https://cz.example.com", token: () => "tok" });
    const out = await publishUpload(
      client,
      [{ sha256: "ab", size: 1, type: "image/png", name: "a.png" }],
      "a.png",
      { rule: "owner", hidden: false },
      "phone-attempt-1",
      fetchFn as typeof fetch,
    );
    expect(out.artifact_id).toBe("a1");
    expect(uploadAudienceApplied(out, { rule: "owner", hidden: false })).toBe(true);
    const [url, init] = fetchFn.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("https://cz.example.com/api/v1/artifacts/uploads");
    expect((init.headers as Record<string, string>).Authorization).toBe("Bearer tok");
    expect(JSON.parse(String(init.body))).toEqual({
      title: "a.png",
      files: [{ sha256: "ab", size: 1, type: "image/png", name: "a.png" }],
      retry_id: "phone-attempt-1",
      rule: "owner",
      hidden: false,
    });
  });
  it("treats a response without the echoed audience as not applied", () => {
    const owner = { rule: "owner", hidden: false } as const;
    expect(uploadAudienceApplied({ artifact_id: "a" }, owner)).toBe(false);
    expect(uploadAudienceApplied({ artifact_id: "a", rule: "owner", hidden: false }, owner)).toBe(true);
    expect(uploadAudienceApplied({ artifact_id: "a", rule: "owner", hidden: true }, owner)).toBe(false);
    expect(uploadAudienceApplied({ artifact_id: "a", rule: "agents", hidden: false }, owner)).toBe(false);
    const vm0 = { rule: "machine", machine_id: "m1", hidden: false } as const;
    expect(uploadAudienceApplied({ artifact_id: "a", rule: "machine", machine_id: "m1" }, vm0)).toBe(true);
    expect(uploadAudienceApplied({ artifact_id: "a", rule: "machine", machine_id: "m2" }, vm0)).toBe(false);
  });
  it("sends the machine for Agents on one machine", async () => {
    const fetchFn = vi.fn(async () => new Response(JSON.stringify({ artifact_id: "a1" }), { status: 200 }));
    const client = createClient({ baseUrl: "https://cz.example.com", token: () => "tok" });
    await publishUpload(client, [], "x", { rule: "machine", machine_id: "m1", hidden: false }, "r", fetchFn as typeof fetch);
    const [, init] = fetchFn.mock.calls[0] as unknown as [string, RequestInit];
    expect(JSON.parse(String(init.body))).toMatchObject({ rule: "machine", machine_id: "m1" });
  });
  it("turns an error answer into the server's message", async () => {
    const fetchFn = vi.fn(async () => new Response(JSON.stringify({ error: { kind: "invalid", message: "No files" } }), { status: 400 }));
    const client = createClient({ baseUrl: "https://cz.example.com", token: () => "tok" });
    await expect(
      publishUpload(client, [], "x", { rule: "owner", hidden: false }, "phone-attempt-1", fetchFn as typeof fetch),
    ).rejects.toThrow("No files");
  });
});
