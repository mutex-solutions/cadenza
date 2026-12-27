import { afterEach, expect, it, vi } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import { keyCalls } from "@cadenza/app-state/keys/calls";
import { connect } from "../../app/connections";
import { fakeDisk } from "../../test/disk";

afterEach(() => vi.unstubAllGlobals());

it("sends no answer to a request for a key when the last check before it takes keys back", async () => {
  let down = true;
  const sent: string[] = [];
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    if (down) throw new TypeError("fetch failed");
    sent.push(`${init?.method ?? "GET"} ${new URL(String(input)).pathname}`);
    return Response.json({ features: [], events: [], last: 1 });
  });
  const conn = connect(
    { id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 },
    {
      token: () => ({ kind: "password", token: "t" }),
      saveToken: async () => undefined,
      onSignedOut: () => undefined,
      onOwn: () => undefined,
      onChange: () => undefined,
      onResync: () => undefined,
      disk: () => fakeDisk(),
    },
  );
  try {
    void conn.sync.start();
    await vi.waitFor(() => expect(conn.sync.getState().connection).toBe("offline"));
    heardFeatures(conn.client, ["agent-keys"]);
    down = false;
    const sending = keyCalls(conn.client)("key-answer", { params: { id: "kr_1" }, body: { sealed: "x", seen_warn: "no" } });
    await expect(sending).rejects.toMatchObject({ status: 404 });
    expect(sent.filter((s) => s.startsWith("POST"))).toEqual([]);
    expect(sent.filter((s) => s.endsWith("/version"))).toHaveLength(1);
  } finally {
    conn.sync.stop();
  }
});
