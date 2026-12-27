import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import { makeServices, threadView } from "../../app/test/helpers.tsx";
import { arrived } from "./arrived.ts";
import { shared } from "./fixtures.ts";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const hear = async (link: string | undefined, id?: string, others: string[] = []) => {
  const { services } = makeServices({
    "GET /api/v1/shared": () => ({ body: { items: [shared({ id: "c1", state: "accepted", title: "Plan", link })] } }),
  });
  const go = vi.fn();
  const list = others.map((name) => ({ source: { id: name.toLowerCase(), name } }));
  const state = { homeName: "Home", sources: list } as unknown as ReturnType<typeof services.sources.getState>;
  arrived(
    services.client,
    { seq: 1, kind: "copy.shared", ref: "c1", at: Date.now() },
    { ...services, sources: { getState: () => state }, id, go },
  );
  await vi.advanceTimersByTimeAsync(500);
  return { services, go, toast: services.toaster.getState() };
};

it("says who shared what, and Open leaves for its page and keeps it in Recently viewed", async () => {
  const { services, go, toast } = await hear("https://hosted.test/s/plan1234");
  expect(toast?.text).toBe("Mai shared “Plan” with you");
  toast?.open?.();
  expect(go).toHaveBeenCalledWith("https://hosted.test/s/plan1234");
  expect(services.recent.getState().entries[0]).toMatchObject({ url: "https://hosted.test/s/plan1234", title: "Plan" });
});

it("offers no Open for an address that isn't a copy's page", async () => {
  for (const link of [undefined, "javascript:alert(1)"]) {
    const { toast } = await hear(link);
    expect(toast?.text).toBe("Mai shared “Plan” with you");
    expect(toast?.open).toBeUndefined();
  }
});

it("names the source only while there are several", async () => {
  expect((await hear(undefined, undefined, ["Mutex"])).toast?.text).toBe("Mai shared “Plan” with you on Home");
  expect((await hear(undefined, "mutex", ["Mutex"])).toast?.text).toBe("Mai shared “Plan” with you on Mutex");
});

it("leaves an Undo on screen when several things arrive together, and tells of them after it", async () => {
  const items = ["c1", "c2"].map((id) => shared({ id, state: "accepted", title: id }));
  const { services } = makeServices({ "GET /api/v1/shared": () => ({ body: { items } }) });
  const undo = vi.fn();
  services.toaster.show("Removed “Plan” from your library", undo);
  for (const [seq, { id }] of items.entries())
    arrived(services.client, { seq, kind: "copy.shared", ref: id, at: Date.now() }, { ...services, go: vi.fn() });
  await vi.advanceTimersByTimeAsync(500);
  expect(services.toaster.getState()?.text).toBe("Removed “Plan” from your library");
  services.toaster.undo();
  expect(undo).toHaveBeenCalledOnce();
  services.toaster.show("“Plan” is back");
  await vi.advanceTimersByTimeAsync(4000);
  expect(services.toaster.getState()?.text).toBe("Mai shared 2 things with you");
});

it.each([
  ["/", true, 1024],
  ["/", false, 360],
  ["/a/t1", false],
])("tells you who can open what you shared, and Open opens it, unless it is on screen: on %s", async (path, told, width = 1024) => {
  vi.stubGlobal("innerWidth", width);
  history.replaceState(null, "", path);
  const at = Date.now();
  const person = { id: "o_khoa", handle: "khoa", name: "Khoa", server: "c.test" };
  const { services } = makeServices({
    "GET /api/v1/artifacts/t1/sharing": () => ({ body: { people: [{ person, role: "view", state: "in", at }] } }),
    "GET /api/v1/threads/t1": () => ({ body: threadView("t1") }),
  });
  const go = vi.fn();
  arrived(services.client, { seq: 1, kind: "sharing.changed", ref: "o_khoa", thread: "t1", at }, { ...services, go });
  await vi.advanceTimersByTimeAsync(500);
  history.replaceState(null, "", "/");
  if (!told) return void expect(services.toaster.getState()).toBeNull();
  expect(services.toaster.getState()?.text).toMatch(/^Khoa joined “/);
  services.toaster.getState()?.open?.();
  expect(go).toHaveBeenCalledWith("/a/t1");
});

it("does not offer Open for the shared artifact already on screen", async () => {
  const at = Date.now();
  const item = shared({ id: "t1", what: "original", role: "edit", state: "accepted", title: "Plan", created_at: at });
  const { services } = makeServices({ "GET /api/v1/shared": () => ({ body: { items: [item] } }) });
  heardFeatures(services.client, ["share"]);
  history.replaceState(null, "", "/a/t1");
  try {
    arrived(services.client, { seq: 1, kind: "shared.changed", ref: "t1", thread: "t1", at }, { ...services, go: vi.fn() });
    await vi.advanceTimersByTimeAsync(500);
    expect(services.toaster.getState()?.open).toBeUndefined();
  } finally {
    history.replaceState(null, "", "/");
  }
});

it("opens an artifact somebody opened to you in the app, on the server it is on", async () => {
  const at = Date.now();
  const item = shared({ id: "t1", what: "original", role: "edit", state: "accepted", title: "Plan", created_at: at });
  for (const [id, path] of [
    [undefined, "/a/t1"],
    ["mutex", "/sources/mutex/a/t1"],
  ] as const) {
    const { services } = makeServices({ "GET /api/v1/shared": () => ({ body: { items: [item] } }) });
    heardFeatures(services.client, ["share"]);
    const go = vi.fn();
    arrived(services.client, { seq: 1, kind: "shared.changed", ref: "t1", thread: "t1", at }, { ...services, id, go });
    await vi.advanceTimersByTimeAsync(500);
    services.toaster.getState()?.open?.();
    expect(go).toHaveBeenCalledWith(path);
  }
});

it("says on the artifact itself that your own @name invited somebody, waits for another Undo, and takes it back", async () => {
  const at = Date.now();
  const person = { id: "o_mai", handle: "mai", name: "Mai", server: "c.test" };
  const { services, f } = makeServices({
    "GET /api/v1/artifacts/t1/sharing": () => ({
      body: { role: "owner", owner: { id: "o_lan" }, people: [{ person, role: "view", state: "invited", at }] },
    }),
    "GET /api/v1/artifacts/t1/trace": () => ({
      body: { lines: [{ action: "mention_shared", by_kind: "person", person: { id: "o_lan" }, subject_id: person.id, at }] },
    }),
    "GET /api/v1/threads/t1": () => ({ body: threadView("t1") }),
    "POST /api/v1/artifacts/t1/people/o_mai": () => ({ body: {} }),
  });
  history.replaceState(null, "", "/a/t1");
  try {
    services.toaster.show("Archived “Plan”", vi.fn());
    arrived(services.client, { seq: 1, kind: "sharing.changed", ref: "t1", thread: "t1", at }, { ...services, go: vi.fn() });
    await vi.advanceTimersByTimeAsync(500);
    expect(services.toaster.getState()?.text).toBe("Archived “Plan”");
    await vi.advanceTimersByTimeAsync(6000);
    expect(services.toaster.getState()?.text).toBe("Invited Mai to “Thread t1”");
    services.toaster.undo();
    await vi.advanceTimersByTimeAsync(0);
    expect(f.of("POST", "/api/v1/artifacts/t1/people/o_mai")[0]?.body).toEqual({ removed: true });
    expect(services.toaster.getState()?.text).toBe("Invitation revoked");
  } finally {
    history.replaceState(null, "", "/");
  }
});

it.each(["invited", "in", "removed"])("tells the owner about a live agent invitation even on a narrow screen (%s)", async (state) => {
  vi.stubGlobal("innerWidth", 360);
  const at = Date.now();
  const person = { id: "o_mai", handle: "mai", name: "Mai", server: "c.test" };
  const { services } = makeServices({
    "GET /api/v1/artifacts/t1/sharing": () => ({ body: { role: "owner", people: [{ person, role: "view", state, at }] } }),
    "GET /api/v1/artifacts/t1/trace": () => ({
      body: { lines: [{ action: "mention_shared", by_kind: "agent", agent: "codex", subject_id: person.id, at }] },
    }),
    "GET /api/v1/threads/t1": () => ({ body: threadView("t1") }),
  });
  const go = vi.fn();
  const event = { seq: 1, kind: "sharing.changed", ref: "mention-shared:o_mai", thread: "t1", at };
  arrived(services.client, event, { ...services, go });
  await vi.advanceTimersByTimeAsync(500);
  const toast = services.toaster.getState();
  if (state === "removed") return void expect(toast).toBeNull();
  expect(toast?.text).toBe("Codex shared “Thread t1” with Mai");
  expect(toast).toMatchObject({ openLabel: state === "in" ? "Remove" : "Revoke" });
  toast?.open?.();
  expect(go).toHaveBeenCalledWith("/a/t1?person=o_mai");
});
