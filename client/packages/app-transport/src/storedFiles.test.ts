import { describe, expect, it } from "vitest";
import { createClient } from "./everyCall.ts";
import { ApiError } from "./apiError.ts";
import { withStored } from "./storedFiles.ts";
import { fakeFetch } from "./test/fakes.ts";
import { uploadFiles } from "./upload.ts";

type Answers = () => Response;
const says =
  (status: number, body: BodyInit | null = null): Answers =>
  () =>
    new Response(body, { status });
const halfAnswer = () => new ReadableStream({ pull: (c) => c.error(new TypeError("cut")) });
const cut = (): Response => {
  throw new TypeError("cut");
};

async function send(answers: Answers) {
  const api = fakeFetch({
    "POST /api/v1/uploads": (call) => {
      const { files } = call.body as { files: { sha256: string }[] };
      return {
        body: { uploads: files.map((f) => ({ sha256: f.sha256, url: "u", method: "PUT", headers: {}, expires: 1 })), existing: [] },
      };
    },
  });
  const item = { data: new Blob(["a picture"]), name: "a.png", type: "image/png" };
  return uploadFiles(createClient({ fetch: api.fetch }), [item], { fetch: async () => answers() });
}

describe("what counts as stored", () => {
  it.each([200, 201, 204])("the storage's %i without a word", async (status) => {
    expect(await send(says(status))).toHaveLength(1);
  });

  it.each<[string, Answers]>([
    ["a page", says(200, "<!doctype html><title>Sign in</title>")],
    ["a line of text", says(201, "Service Unavailable")],
    ["accepted, but not kept", says(202)],
    ["half an answer", says(200, halfAnswer())],
    ["a connection that was cut", cut],
  ])("not %s", async (_, answers) => {
    await expect(send(answers)).rejects.toMatchObject({ kind: "offline", status: 0 });
  });
});

describe("a call that names uploaded files", () => {
  const file = { sha256: "s", size: 1, type: "image/png", name: "a.png" };
  const missing = [
    new ApiError("invalid", 'file "a.png" (ca978112ca1b) is not uploaded', 400, "upload it first", undefined, { reason: "not_uploaded" }),
    new ApiError("invalid", 'file "a.png" (ca978112ca1b) is not uploaded', 400),
  ];

  it.each(missing)("brings up what the server misses, once, and is made again", async (e) => {
    const did: string[] = [];
    const out = await withStored(
      async () => (did.push("up"), [file]),
      async () => {
        did.push("call");
        if (did.length === 2) throw e;
        return "made";
      },
      () => did.push("lost"),
    );
    expect([out, ...did]).toEqual(["made", "up", "call", "lost", "up", "call"]);
  });

  it("says in plain words that the file isn't there after all", async () => {
    const did: string[] = [];
    const call = withStored(
      async () => (did.push("up"), [file]),
      () => Promise.reject(missing[0]),
      () => did.push("lost"),
    );
    await expect(call).rejects.toThrow(/didn't reach the server's storage/);
    expect(did).toEqual(["up", "lost", "up", "lost"]);
  });

  it("leaves every other refusal as it is", async () => {
    const other = new ApiError("invalid", "the title is too long", 400);
    const call = withStored(
      async () => [file],
      () => Promise.reject(other),
      () => expect.unreachable(),
    );
    await expect(call).rejects.toBe(other);
  });
});
