import type { Client } from "@cadenza/app-transport";
import type { Event, SentCopyList } from "@cadenza/app-transport/api";
import { describe, expect, it, vi } from "vitest";
import { watchShareCopies } from "./watchCopies.ts";

function setup() {
  const waiting: { resolve: (value: SentCopyList) => void; reject: (error: Error) => void }[] = [];
  const client = {
    call: (name: string) => {
      if (name === "share-hosts") return Promise.resolve({ hosts: [] });
      if (name === "version") return Promise.resolve({ server: "0.3.1" });
      return new Promise<SentCopyList>((resolve, reject) => waiting.push({ resolve, reject }));
    },
  } as unknown as Pick<Client, "call">;
  let tell: (event?: Event) => void = () => undefined;
  const unsubscribe = vi.fn();
  let visibleError: unknown;
  const loaded = vi.fn(() => {
    visibleError = undefined;
  });
  const failed = vi.fn((error: unknown) => {
    visibleError = error;
  });
  const watch = watchShareCopies(
    {
      client,
      id: "t1",
      onChange: (listener) => {
        tell = listener;
        return unsubscribe;
      },
    },
    { loaded, failed },
  );
  const change = (kind: string, thread: string) => tell({ kind, thread, seq: 1, at: 1 });
  return { waiting, watch, loaded, failed, unsubscribe, change, reset: () => tell(), visibleError: () => visibleError };
}

describe("watchShareCopies", () => {
  it("refreshes for this artifact's copy changes and after a reset", () => {
    const s = setup();
    s.change("post.added", "t1");
    s.change("copy.changed", "t2");
    expect(s.waiting).toHaveLength(1);
    s.change("copy.changed", "t1");
    s.reset();
    expect(s.waiting).toHaveLength(3);
    s.watch.stop();
    expect(s.unsubscribe).toHaveBeenCalledOnce();
  });

  it("says which of the new parts the server names", async () => {
    const loaded = vi.fn();
    const answers: Record<string, unknown> = {
      "share-hosts": { hosts: [] },
      "artifact-copies": { copies: [] },
      version: { mode: "public", features: ["several-links"] },
    };
    const client = { call: (name: string) => Promise.resolve(answers[name]) } as unknown as Pick<Client, "call">;
    watchShareCopies({ client, id: "t1", onChange: () => () => undefined }, { loaded, failed: vi.fn() });
    await vi.waitFor(() => expect(loaded).toHaveBeenCalledWith(expect.objectContaining({ pages: true, give: false })));
  });

  it.each([
    ["invite only", { mode: "public", signup: "invite", signin_methods: ["passkey", "email"] }, true],
    ["open sign-up", { mode: "public", signup: "open", signin_methods: ["email"] }, false],
    ["company SSO, which makes accounts", { mode: "public", signup: "invite", signin_methods: ["sso"] }, false],
    ["Local mode", { mode: "local", signup: "invite" }, false],
    ["an older server", { mode: "public" }, false],
  ])("knows whether new people need an account first: %s", async (_, version, accountFirst) => {
    const loaded = vi.fn();
    const answers: Record<string, unknown> = { "share-hosts": { hosts: [] }, "artifact-copies": { copies: [] }, version };
    const client = { call: (name: string) => Promise.resolve(answers[name]) } as unknown as Pick<Client, "call">;
    watchShareCopies({ client, id: "t1", onChange: () => () => undefined }, { loaded, failed: vi.fn() });
    await vi.waitFor(() => expect(loaded).toHaveBeenCalledWith(expect.objectContaining({ accountFirst })));
  });

  it.each([
    ["owner", true],
    ["admin", true],
    ["member", false],
  ])("knows whether you can invite new people yourself: %s", async (role, admin) => {
    const loaded = vi.fn();
    const answers: Record<string, unknown> = {
      "share-hosts": { hosts: [] },
      "artifact-copies": { copies: [] },
      version: { mode: "public", signup: "invite" },
      me: { role },
    };
    const client = { call: (name: string) => Promise.resolve(answers[name]) } as unknown as Pick<Client, "call">;
    watchShareCopies({ client, id: "t1", onChange: () => () => undefined }, { loaded, failed: vi.fn() });
    await vi.waitFor(() => expect(loaded).toHaveBeenCalledWith(expect.objectContaining({ admin })));
  });

  it("ignores the initial read if it arrives after the removal and ignores answers after closing", async () => {
    const s = setup();
    const liveLink = { id: "sc1", state: "public", link: "https://team.test/p/old" } as SentCopyList["copies"][number];
    s.change("copy.changed", "t1");
    s.waiting[1]?.resolve({ copies: [{ ...liveLink, state: "removed" }] });
    await vi.waitFor(() => expect(s.loaded).toHaveBeenCalledWith(expect.objectContaining({ copies: [{ ...liveLink, state: "removed" }] })));
    s.waiting[0]?.resolve({ copies: [liveLink] });
    // Let both the copies reply and the combined load settle before checking.
    await Promise.resolve();
    await Promise.resolve();
    expect(s.loaded).toHaveBeenCalledOnce();
    const last = s.watch.reload();
    s.watch.stop();
    s.waiting[2]?.reject(new Error("offline"));
    await last;
    expect(s.loaded).toHaveBeenCalledOnce();
    expect(s.failed).not.toHaveBeenCalled();
  });

  it("asks again for what a read overtaken by a changed copy had to say", async () => {
    const s = setup();
    const copy = (id: string, state = "public") => ({ id, state }) as SentCopyList["copies"][number];
    s.waiting[0]?.resolve({ copies: [copy("a")] });
    await vi.waitFor(() => expect(s.loaded).toHaveBeenCalledTimes(1));
    s.change("copy.changed", "t1");
    s.watch.put(copy("a", "off"));
    expect(s.waiting).toHaveLength(3);
    s.waiting[2]?.resolve({ copies: [copy("a", "off"), copy("b")] });
    await vi.waitFor(() => expect(s.loaded).toHaveBeenLastCalledWith(expect.objectContaining({ copies: [copy("a", "off"), copy("b")] })));
    s.watch.put(copy("b", "off"));
    expect(s.waiting).toHaveLength(3);
  });

  it("can show an older answer without clearing a newer failure until another read succeeds", async () => {
    const s = setup();
    const offline = new Error("offline");
    const failed = s.watch.reload();
    s.waiting[1]?.reject(offline);
    await failed;
    expect(s.failed).toHaveBeenCalledOnce();
    s.waiting[0]?.resolve({ copies: [] });
    await vi.waitFor(() => expect(s.loaded).toHaveBeenCalledWith(expect.objectContaining({ copies: [] })));
    expect(s.visibleError()).toBe(offline);
    const recovered = s.watch.reload();
    s.waiting[2]?.resolve({ copies: [] });
    await recovered;
    expect(s.visibleError()).toBeUndefined();
    s.watch.stop();
  });

  it("does not take a server that restarts for an older one, and asks again", async () => {
    vi.useFakeTimers();
    let up = false;
    const call = async (name: string) => {
      if (name !== "version") return name === "share-hosts" ? { hosts: [] } : { copies: [] };
      if (!up) throw new Error("starting");
      return { mode: "public", features: ["several-links", "give"] };
    };
    const [loaded, failed] = [vi.fn(), vi.fn()];
    const watch = watchShareCopies({ client: { call } as never, id: "t1", onChange: () => () => undefined }, { loaded, failed });
    await vi.advanceTimersByTimeAsync(0);
    expect(loaded).not.toHaveBeenCalled();
    expect(failed).toHaveBeenCalledOnce();
    up = true;
    await vi.advanceTimersByTimeAsync(2000);
    expect(loaded).toHaveBeenCalledWith(expect.objectContaining({ pages: true, give: true }));
    watch.stop();
    vi.useRealTimers();
  });

  it("keeps what the server can do when a later question for it fails", async () => {
    const loaded = vi.fn();
    let fails = false;
    const call = async (name: string) => {
      if (name !== "version") return name === "share-hosts" ? { hosts: [] } : { copies: [] };
      if (fails) throw new Error("no answer");
      return { mode: "public", features: ["several-links", "give"] };
    };
    const watch = watchShareCopies({ client: { call } as never, id: "t1", onChange: () => () => undefined }, { loaded, failed: vi.fn() });
    await vi.waitFor(() => expect(loaded).toHaveBeenCalledOnce());
    fails = true;
    await watch.reload();
    expect(loaded).toHaveBeenCalledTimes(2);
    expect(loaded).toHaveBeenLastCalledWith(expect.objectContaining({ mode: "public", pages: true, give: true }));
  });

  it("shows a changed copy at once, also over the answer to a question asked before", async () => {
    const s = setup();
    const page = (link: string) => ({ id: "sc1", link }) as SentCopyList["copies"][number];
    s.waiting[0]?.resolve({ copies: [page("/p/old")] });
    await vi.waitFor(() => expect(s.loaded).toHaveBeenCalledOnce());
    const before = s.watch.reload();
    s.watch.put(page("/p/new"));
    expect(s.loaded).toHaveBeenLastCalledWith(expect.objectContaining({ copies: [page("/p/new")] }));
    s.waiting[1]?.resolve({ copies: [page("/p/old")] });
    await before;
    expect(s.loaded).toHaveBeenCalledTimes(2);
  });
});
