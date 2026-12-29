import { describe, expect, it } from "vitest";
import { createClient } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { SettingsStore, settingsEvent } from "./store.ts";

const grant = { id: "g1", artifact_id: "a1", scope: "machine", subject_id: "m1", origin: "direct", created_at: 1 };

function routes(level = 2) {
  return {
    "GET /api/v1/access": () => ({ body: { level } }),
    "GET /api/v1/machines": () => ({ body: { machines: [{ id: "m1", name: "vm0", created_at: 1, last_seen_at: 2, sessions: 0 }] } }),
    "GET /api/v1/sessions": () => ({ body: { sessions: [] } }),
    "GET /api/v1/grants": () => ({ body: { grants: [grant] } }),
    "GET /api/v1/mutes": () => ({ body: { mutes: [] } }),
    "GET /api/v1/access-requests": () => ({ body: { requests: [] } }),
    "GET /api/v1/library": () => ({ body: { items: [{ id: "a1", title: "Checkout plan" }], as_of: 1 } }),
  };
}

function store(extra: Parameters<typeof fakeFetch>[0] = {}) {
  const f = fakeFetch({ ...routes(), ...extra });
  return { s: new SettingsStore(createClient({ fetch: f.fetch })), f };
}

describe("SettingsStore", () => {
  it("explains when a session can still edit after its permission is removed", async () => {
    const { s } = store({
      "GET /api/v1/grants": () => ({ body: { grants: [grant, { ...grant, id: "g2", scope: "session", subject_id: "s1" }] } }),
      "DELETE /api/v1/grants/g2": () => ({}),
      "GET /api/v1/artifacts/a1/access": () => ({ body: { editors: [{ session_id: "s1", by: "setting" }] } }),
    });
    await s.load();
    expect(await s.removeGrant("g2")).toContain("can still edit");
  });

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

  it("names a shared original before Allow even when neither access filter lists it", async () => {
    const { s } = store({
      "GET /api/v1/access-requests": () => ({ body: { requests: [{ id: "r1", artifact_id: "note" }] } }),
      "GET /api/v1/library": ({ url }) => {
        const q = new URL(url, "http://x").searchParams;
        if (q.get("originals") !== "true" || q.has("also") || q.has("need")) return { body: { items: [{ id: "a1", title: "Plan" }] } };
        if (!q.get("cursor")) return { body: { items: [{ id: "other", title: "Other" }], next: "older" } };
        return { body: { items: [{ id: "note", title: "Bản nhạc mùa thu" }] } };
      },
    });
    await s.load();
    expect(s.getState().titles.get("note")).toBe("Bản nhạc mùa thu");
  });

  it("shares one load between concurrent callers", async () => {
    const { s, f } = store();
    await Promise.all([s.load(), s.load()]);
    expect(f.calls.filter((c) => c.url === "/api/v1/machines")).toHaveLength(1);
  });

  it("loads once more when something changed while it was loading, however often it is told", async () => {
    let arrive = () => {};
    let asked = 0;
    const list = (name: string) => ({ body: { machines: [{ id: "m1", name, created_at: 1, last_seen_at: 2, sessions: 0 }] } });
    const { s } = store({
      "GET /api/v1/machines": () => (++asked > 1 ? list("new") : new Promise((go) => (arrive = () => go(list("old"))))),
    });
    const first = s.load();
    await new Promise((r) => setTimeout(r, 0));
    const again = [s.reload(), s.reload()];
    arrive();
    await Promise.all([first, ...again]);
    expect(s.getState().machines[0]?.name).toBe("new");
    expect(asked).toBe(2);
  });

  it("shows a new name although a load was running when it was given", async () => {
    let arrive = () => {};
    let asked = 0;
    const list = (name: string) => ({ body: { machines: [{ id: "m1", name, created_at: 1, last_seen_at: 2, sessions: 0 }] } });
    const { s } = store({
      "GET /api/v1/machines": () => (++asked > 1 ? list("new") : new Promise((go) => (arrive = () => go(list("old"))))),
      "POST /api/v1/machines/m1/rename": () => ({ body: {} }),
    });
    const first = s.load();
    const renamed = s.renameMachine("m1", "new");
    await new Promise((r) => setTimeout(r, 0));
    arrive();
    await Promise.all([first, renamed]);
    expect(s.getState().machines[0]?.name).toBe("new");
  });

  it("keeps the error when loading fails, and titles stay best effort", async () => {
    const { s } = store({ "GET /api/v1/grants": () => ({ status: 500, body: { error: { kind: "internal", message: "boom" } } }) });
    await s.load();
    expect((s.getState().error as Error).message).toBe("boom");
    const ok = store({ "GET /api/v1/library": () => ({ status: 500 }) });
    await ok.s.load();
    expect(ok.s.getState().error).toBeNull();
    expect(ok.s.getState().titles.size).toBe(0);
  });

  it("sets the level and returns the old one for Undo", async () => {
    const { s, f } = store({ "POST /api/v1/access/level": () => ({ body: { level: 1, grants: [grant] } }) });
    await s.load();
    expect(await s.setLevel(1)).toBe(2);
    expect(s.getState().level).toBe(1);
    expect(f.calls.at(-1)?.body).toEqual({ level: 1 });
  });

  it("sets Edit without asking and returns the old choice; an older server has none", async () => {
    const { s, f } = store({
      "GET /api/v1/access": () => ({ body: { level: 2, agents_edit: "own" } }),
      "POST /api/v1/access/agents-edit": () => ({ body: { level: 2, agents_edit: "each_other", grants: [] } }),
    });
    expect(s.getState().agentsEdit).toBeUndefined();
    await s.load();
    expect(s.getState().agentsEdit).toBe("own");
    expect(await s.setAgentsEdit("each_other")).toBe("own");
    expect(s.getState().agentsEdit).toBe("each_other");
    expect(f.calls.at(-1)?.body).toEqual({ agents_edit: "each_other" });

    const old = store({});
    await old.s.load();
    expect(old.s.getState().agentsEdit).toBeUndefined();
  });

  it("pairs with a normalized code, then loads again", async () => {
    const { s, f } = store({ "POST /api/v1/pair/approve": () => ({ body: { machine_id: "m2", name: "vm-03" } }) });
    await s.pair("kq74xm", " vm-03 ");
    expect(f.calls.find((c) => c.url === "/api/v1/pair/approve")?.body).toEqual({ code: "KQ7-4XM", name: "vm-03" });
    expect(s.getState().loaded).toBe(true);
  });

  it("loads the pairings waiting for approval", async () => {
    const waiting = [{ id: "pr_1", code: "KQ7-4XM", name: "vm-03", hostname: "vm-03", expires_at: 9e12 }];
    const { s, f } = store({ "GET /api/v1/discover/pending": () => ({ body: { pending: waiting } }) });
    expect(await s.pendingPairings()).toEqual(waiting);
    expect(f.calls.filter((c) => c.url === "/api/v1/discover/pending")).toHaveLength(1);
  });

  it("sends each change to its endpoint", async () => {
    const { s, f } = store({
      "POST /api/v1/machines/m1/rename": () => ({}),
      "DELETE /api/v1/machines/m1": () => ({}),
      "DELETE /api/v1/sessions/s1": () => ({}),
      "DELETE /api/v1/grants/g1": () => ({}),
      "POST /api/v1/grants": () => ({ body: { grant: "g2" } }),
      "POST /api/v1/mutes": () => ({ body: { id: "mu1", scope: "machine", subject_id: "m1", created_at: 1 } }),
      "DELETE /api/v1/mutes/mu1": () => ({}),
      "POST /api/v1/access-requests/r1/decide": () => ({}),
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
      "POST /api/v1/machines/m1/rename",
      "DELETE /api/v1/machines/m1",
      "DELETE /api/v1/sessions/s1",
      "DELETE /api/v1/grants/g1",
      "POST /api/v1/grants",
      "POST /api/v1/mutes",
      "DELETE /api/v1/mutes/mu1",
      "POST /api/v1/access-requests/r1/decide",
    ]);
    expect(f.calls.find((c) => c.url.endsWith("/rename"))?.body).toEqual({ name: "box" });
    expect(f.calls.find((c) => c.url === "/api/v1/grants" && c.method === "POST")?.body).toEqual({
      artifact_id: "t1",
      scope: "machine",
      subject_id: "m1",
    });
    expect(f.calls.find((c) => c.url === "/api/v1/mutes" && c.method === "POST")?.body).toEqual({ scope: "machine", subject_id: "m1" });
  });

  it("reloads on machine and access events only", () => {
    expect(settingsEvent("machine.changed")).toBe(true);
    expect(settingsEvent("access.granted")).toBe(true);
    expect(settingsEvent("post.added")).toBe(false);
  });
});
