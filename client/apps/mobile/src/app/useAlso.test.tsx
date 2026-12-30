import { describe, expect, it, jest } from "@jest/globals";
import { act, render, waitFor } from "@testing-library/react-native";
import { SYNC_OFF, type Source } from "@cadenza/app-state";
import { ShellContext, type Shell } from "./shell";
import { publishers, useAlso, type Also } from "./useAlso";

const HOME: Source = { id: "home:7380", name: "Home", url: "http://home:7380", addedAt: 0 };
const ACME: Source = { id: "acme.example", name: "Acme", url: "https://acme.example", addedAt: 0 };
const OLD: Source = { id: "old.example", name: "Old", url: "https://old.example", addedAt: 0 };

type Call = (name: string, opts?: { body?: unknown; params?: unknown }) => Promise<unknown>;

/** A shell with Home (Local) and Old (Public) signed in; Acme is the source being added. */
function setup(opts: { asks?: boolean; through?: string; connects?: boolean } = {}) {
  const homeCall = jest.fn<Call>(async (name) => {
    if (name === "connection-start") return { id: "cs1", code: "KQ7-4XM", status: "pending" };
    return { id: "cs1", status: opts.connects === false ? "pending" : "connected" };
  });
  const acmeCall = jest.fn<Call>(async () => undefined);
  const oldCall = jest.fn<Call>(async () => undefined);
  const conn = (source: Source, call: unknown, signedIn = true) => ({ source, signedIn, client: { call } });
  const turnOn = jest.fn(async (_through: string, _categories: string[]) => opts.asks === true);
  const base = {
    nav: jest.fn(),
    toast: jest.fn(),
    settingsSync: { choice: { ...SYNC_OFF, on: !!opts.through, through: opts.through ?? "", joined: !!opts.through }, turnOn },
  };
  const modes = { [HOME.id]: "Local", [OLD.id]: "Public", [ACME.id]: "Public" };
  const before = { ...base, sources: { modes, conns: { [HOME.id]: conn(HOME, homeCall), [OLD.id]: conn(OLD, oldCall) } } };
  const after = { ...base, sources: { modes, conns: { ...before.sources.conns, [ACME.id]: conn(ACME, acmeCall) } } };
  const ref: { current: ((s: Source, a: Also) => void) | null } = { current: null };
  function Probe() {
    ref.current = useAlso();
    return null;
  }
  const tree = (shell: unknown) => (
    <ShellContext.Provider value={shell as Shell}>
      <Probe />
    </ShellContext.Provider>
  );
  return { ...base, turnOn, homeCall, acmeCall, oldCall, before, after, ref, tree };
}

describe("useAlso", () => {
  it("waits until the phone is signed in to the new source, then connects the Local source to it and turns sync on", async () => {
    const t = setup();
    const view = await render(t.tree(t.before));
    await act(async () => t.ref.current?.(ACME, { sync: true, publish: true }));
    expect(t.homeCall).not.toHaveBeenCalled();
    expect(t.turnOn).not.toHaveBeenCalled();
    await view.rerender(t.tree(t.after));
    await waitFor(() => expect(t.turnOn).toHaveBeenCalledWith(ACME.url, ["appearance", "notifications", "sources", "notes"]));
    expect(t.homeCall).toHaveBeenCalledWith("connection-start", { body: { url: ACME.url } });
    expect(t.acmeCall).toHaveBeenCalledWith("connection-approve", { body: { code: "KQ7-4XM" } });
    expect(t.homeCall).toHaveBeenCalledWith("connection-status", { params: { id: "cs1" } });
    // Only a Local source publishes elsewhere.
    expect(t.oldCall).not.toHaveBeenCalled();
    expect(t.toast).toHaveBeenCalledWith("You can now publish on Acme");
    expect(t.nav).not.toHaveBeenCalled();
    // Once: a later render doesn't do it again.
    await view.rerender(t.tree({ ...t.after }));
    expect(t.turnOn).toHaveBeenCalledTimes(1);
    expect(t.homeCall).toHaveBeenCalledTimes(2);
  });

  it("reports a failed sync start instead of opening a choice that isn't there", async () => {
    const t = setup();
    t.turnOn.mockRejectedValueOnce(new Error("away"));
    await render(t.tree(t.after));
    await act(async () => t.ref.current?.(ACME, { sync: true, publish: false }));
    expect(t.toast).toHaveBeenCalledWith(expect.any(String));
    expect(t.nav).not.toHaveBeenCalled();
  });

  it("opens Settings sync when the source already holds other settings, so the person says whose to keep", async () => {
    const t = setup({ asks: true });
    await render(t.tree(t.after));
    await act(async () => t.ref.current?.(ACME, { sync: true, publish: false }));
    await waitFor(() => expect(t.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "setting", page: "sync" } }));
    expect(t.homeCall).not.toHaveBeenCalled();
  });

  it("says where to finish when the sources didn't connect, and still turns sync on", async () => {
    const t = setup({ connects: false });
    await render(t.tree(t.after));
    await act(async () => t.ref.current?.(ACME, { sync: true, publish: true }));
    await waitFor(() => expect(t.turnOn).toHaveBeenCalled());
    expect(t.toast).toHaveBeenCalledWith("Couldn't set up publishing on Acme. Connect it under Settings → Sharing.");
  });

  it("does nothing when nothing was chosen, and leaves sync alone when it already goes through that source", async () => {
    const t = setup({ through: ACME.url });
    await render(t.tree(t.after));
    await act(async () => t.ref.current?.(ACME, { sync: false, publish: false }));
    await act(async () => t.ref.current?.(ACME, { sync: true, publish: false }));
    expect(t.turnOn).not.toHaveBeenCalled();
    expect(t.homeCall).not.toHaveBeenCalled();
    expect(t.toast).not.toHaveBeenCalled();
  });
});

describe("publishers", () => {
  it("are the signed-in Local sources", () => {
    const t = setup();
    expect(publishers(t.after.sources as unknown as Parameters<typeof publishers>[0]).map((c) => c.source.name)).toEqual(["Home"]);
  });
});
