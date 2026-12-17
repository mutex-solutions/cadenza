import { describe, expect, it } from "vitest";
import { createClient } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { SettingsStore, settingsEvent } from "./store.ts";

const grant = { id: "g1", artifact_id: "a1", scope: "machine", subject_id: "m1", origin: "direct", created_at: 1 };

function routes(level = 2) {
  return {
    "GET /v1/access": () => ({ body: { level } }),
    "GET /v1/machines": () => ({ body: { machines: [{ id: "m1", name: "vm0", created_at: 1, last_seen_at: 2, sessions: 0 }] } }),
    "GET /v1/sessions": () => ({ body: { sessions: [] } }),
    "GET /v1/grants": () => ({ body: { grants: [grant] } }),
    "GET /v1/mutes": () => ({ body: { mutes: [] } }),
    "GET /v1/access-requests": () => ({ body: { requests: [] } }),
    "GET /v1/library": () => ({ body: { items: [{ id: "a1", title: "Checkout plan" }], as_of: 1 } }),
  };
}

function store(extra: Parameters<typeof fakeFetch>[0] = {}) {
  const f = fakeFetch({ ...routes(), ...extra });
  return { s: new SettingsStore(createClient({ fetch: f.fetch })), f };
}

describe("SettingsStore", () => {
  it("loads machines, access and titles, telling subscribers", async () => {
    const { s } = store();
    let told = 0;
    s.subscribe(() => told++);
    await s.load();
    const st = s.getState();
    expect(st.loaded).toBe(true);
    expect(st.level).toBe(2);
    expect(st.machines[0]?.name).toBe("vm0");
    expect(st.titles.get("a1")).toBe("Checkout plan");
    expect(told).toBeGreaterThan(0);
  });

  it("shares one load between concurrent callers", async () => {
    const { s, f } = store();
    await Promise.all([s.load(), s.load()]);
    expect(f.calls.filter((c) => c.url === "/v1/machines")).toHaveLength(1);
  });

  it("keeps the error when loading fails, and titles stay best effort", async () => {
    const { s } = store({ "GET /v1/grants": () => ({ status: 500, body: { error: { kind: "internal", message: "boom" } } }) });
    await s.load();
    expect((s.getState().error as Error).message).toBe("boom");
    const ok = store({ "GET /v1/library": () => ({ status: 500 }) });
    await ok.s.load();
    expect(ok.s.getState().error).toBeNull();
    expect(ok.s.getState().titles.size).toBe(0);
  });

  it("sets the level and returns the old one for Undo", async () => {
    const { s, f } = store({ "POST /v1/access/level": () => ({ body: { level: 1, grants: [grant] } }) });
    await s.load();
    expect(await s.setLevel(1)).toBe(2);
    expect(s.getState().level).toBe(1);
    expect(f.calls.at(-1)?.body).toEqual({ level: 1 });
  });

  it("pairs with a normalized code, then loads again", async () => {
    const { s, f } = store({ "POST /v1/pair/approve": () => ({ body: { machine_id: "m2", name: "vm-03" } }) });
    await s.pair("kq74xm", " vm-03 ");
    expect(f.calls.find((c) => c.url === "/v1/pair/approve")?.body).toEqual({ code: "KQ7-4XM", name: "vm-03" });
    expect(s.getState().loaded).toBe(true);
  });

  it("loads the pairings waiting for approval", async () => {
    const waiting = [{ id: "pr_1", code: "KQ7-4XM", name: "vm-03", hostname: "vm-03", expires_at: 9e12 }];
    const { s, f } = store({ "GET /v1/discover/pending": () => ({ body: { pending: waiting } }) });
    expect(await s.pendingPairings()).toEqual(waiting);
    expect(f.calls.filter((c) => c.url === "/v1/discover/pending")).toHaveLength(1);
  });

  it("sends each change to its endpoint", async () => {
    const { s, f } = store({
      "POST /v1/machines/m1/rename": () => ({}),
      "DELETE /v1/machines/m1": () => ({}),
      "DELETE /v1/sessions/s1": () => ({}),
      "DELETE /v1/grants/g1": () => ({}),
      "POST /v1/grants": () => ({ body: { grant: "g2" } }),
      "POST /v1/mutes": () => ({ body: { id: "mu1", scope: "machine", subject_id: "m1", created_at: 1 } }),
      "DELETE /v1/mutes/mu1": () => ({}),
      "POST /v1/access-requests/r1/decide": () => ({}),
    });
    await s.renameMachine("m1", " box ");
    await s.removeMachine("m1");
    await s.revokeSession("s1");
    await s.removeGrant("g1");
    await s.restoreGrant({ artifact_id: "t1", scope: "machine", subject_id: "m1" });
    await s.muteMachine("m1");
    await s.unmute("mu1");
    await s.decide("r1", "deny");
    const changes = f.calls.filter((c) => c.method !== "GET").map((c) => `${c.method} ${c.url}`);
    expect(changes).toEqual([
      "POST /v1/machines/m1/rename",
      "DELETE /v1/machines/m1",
      "DELETE /v1/sessions/s1",
      "DELETE /v1/grants/g1",
      "POST /v1/grants",
      "POST /v1/mutes",
      "DELETE /v1/mutes/mu1",
      "POST /v1/access-requests/r1/decide",
    ]);
    expect(f.calls.find((c) => c.url.endsWith("/rename"))?.body).toEqual({ name: "box" });
    expect(f.calls.find((c) => c.url === "/v1/grants" && c.method === "POST")?.body).toEqual({
      artifact_id: "t1",
      scope: "machine",
      subject_id: "m1",
    });
    expect(f.calls.find((c) => c.url === "/v1/mutes" && c.method === "POST")?.body).toEqual({ scope: "machine", subject_id: "m1" });
  });

  it("reloads on machine and access events only", () => {
    expect(settingsEvent("machine.changed")).toBe(true);
    expect(settingsEvent("access.granted")).toBe(true);
    expect(settingsEvent("post.added")).toBe(false);
  });
});
