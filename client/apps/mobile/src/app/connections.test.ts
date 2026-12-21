import { afterEach, describe, expect, it, vi } from "vitest";
import { HOSTED_URL } from "@cadenza/app-state";
import { fakeDisk } from "../test/disk";
import { connect, type ConnectDeps } from "./connections";

const deps = (): ConnectDeps => ({
  token: () => ({ kind: "password", token: "t" }),
  saveToken: async () => undefined,
  onSignedOut: () => undefined,
  onChange: () => undefined,
  disk: () => fakeDisk(),
});

function stubFetch(): string[] {
  const urls: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      urls.push(String(input));
      return new Response(JSON.stringify({ mode: "public" }), { status: 200, headers: { "Content-Type": "application/json" } });
    }),
  );
  return urls;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("connect", () => {
  it("calls the hosted service at its address", async () => {
    const urls = stubFetch();
    const conn = connect({ id: "cadenza.mutex.solutions", name: "Mutex", url: HOSTED_URL, addedAt: 1 }, deps());
    await conn.client.call("version");
    expect(urls).toHaveLength(1);
    expect(urls[0]).toMatch(/^https:\/\/cadenza\.mutex\.solutions\/api\/v1\//);
    expect(conn.source.url).toBe(HOSTED_URL);
  });

  it("calls any other server at its own address", async () => {
    const urls = stubFetch();
    const conn = connect({ id: "home.example.com", name: "Home", url: "https://home.example.com", addedAt: 1 }, deps());
    await conn.client.call("version");
    expect(urls[0]).toMatch(/^https:\/\/home\.example\.com\/api\/v1\//);
  });
});
