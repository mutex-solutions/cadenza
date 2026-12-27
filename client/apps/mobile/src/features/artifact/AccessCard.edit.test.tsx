/** An agent asks to edit: the three answers, what editing means, and copies that would follow it. */
import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import type { AccessRequest } from "@cadenza/app-transport/api";
import { screenReaderProblems } from "../../test/a11y";
import { aSession, anAccessRequest, fakeClient, fakeShell, fakeSync, renderInApp } from "../../test/artifact";
import { AccessCard } from "./AccessCard";

function setup(opts: { copies?: object[]; wait?: Promise<unknown>; failCopies?: boolean; wants?: string } = {}) {
  const client = fakeClient({
    "access-request-undo": () => undefined,
    "access-request-decide": () => ({}),
    "artifact-copies": async () => {
      await opts.wait;
      if (opts.failCopies) throw new Error("Offline");
      return { copies: opts.copies ?? [] };
    },
  });
  const onDone = jest.fn();
  const req = { ...anAccessRequest({ session_id: aSession().id }), wants: opts.wants ?? "edit" } as AccessRequest;
  return { client, shell: fakeShell(), onDone, ui: <AccessCard req={req} session={aSession()} onDone={onDone} /> };
}

const copy = (over: object) => ({
  id: "c1",
  artifact_id: "t1",
  title: "x",
  audience: "link",
  version: 1,
  sync: "auto",
  state: "live",
  ...over,
});

describe("AccessCard for editing", () => {
  it("says who wants to edit, where and why, and what allowing it means", async () => {
    const s = setup();
    await renderInApp(s.ui, s);
    expect(screen.getByText(/on laptop wants to edit this/)).toBeTruthy();
    expect(screen.queryByText(/wants to read this/)).toBeNull();
    expect(screen.getByText("“I need the spec to write tests”")).toBeTruthy();
    expect(screen.getByText(/It can add versions and read your earlier answers here\./)).toBeTruthy();
    // It may already read it: the line about reading requests would be wrong.
    expect(screen.queryByText(/can't see the (name or )?contents/)).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });
  it.each([
    ["Allow editing", "allow-edit", true],
    ["View only", "allow-session", true],
    ["Don't allow", "deny", false],
  ])("%s sends decision %s", async (label, decision, undo) => {
    const s = setup();
    await renderInApp(s.ui, s);
    await waitFor(() => expect(screen.getByRole("button", { name: label })).toBeEnabled());
    await fireEvent.press(screen.getByRole("button", { name: label }));
    expect(s.client.call).toHaveBeenCalledWith("access-request-decide", { params: { id: "ar1" }, body: { decision } });
    expect(typeof s.shell.toast.mock.lastCall?.[1]).toBe(undo ? "function" : "undefined");
    expect(s.onDone).toHaveBeenCalledTimes(1);
  });
  it("gives no answer that would let a whole computer in", async () => {
    const s = setup();
    await renderInApp(s.ui, s);
    expect(screen.queryByRole("button", { name: /Allow on laptop|Only this session/ })).toBeNull();
  });
  it("can't allow editing before it is known which copies update by themselves, and can refuse", async () => {
    let known = (_: unknown) => {};
    const s = setup({ wait: new Promise((r) => (known = r)), copies: [copy({ audience: "public" })] });
    await renderInApp(s.ui, s);
    expect(screen.getByText("Checking whether a copy of this updates automatically…")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Allow editing" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Don't allow" })).toBeEnabled();
    await act(async () => known(undefined));
    expect(await screen.findByText("This has a public page that updates automatically.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Allow editing" })).toBeEnabled();
  });
  it("notices a copy that starts to update by itself while the card is open", async () => {
    const copies: object[] = [];
    const s = { ...setup({ copies }), sync: fakeSync() };
    await renderInApp(s.ui, s);
    await waitFor(() => expect(screen.getByRole("button", { name: "Allow editing" })).toBeEnabled());
    copies.push(copy({ audience: "public" }));
    await act(async () => s.sync.onChange.mock.calls.forEach(([f]) => f({ seq: 1, at: 1, kind: "copy.changed", thread: "t1" })));
    expect(await screen.findByText("This has a public page that updates automatically.")).toBeTruthy();
  });
  it("Undo after Allow editing takes it back", async () => {
    const s = setup();
    await renderInApp(s.ui, s);
    await waitFor(() => expect(screen.getByRole("button", { name: "Allow editing" })).toBeEnabled());
    await fireEvent.press(screen.getByRole("button", { name: "Allow editing" }));
    s.shell.toast.mock.lastCall?.[1]?.();
    await waitFor(() => expect(s.onDone).toHaveBeenCalledTimes(2));
    expect(s.client.call).toHaveBeenLastCalledWith("access-request-undo", { params: { id: "ar1" } });
  });
  it("keeps muting behind Don't allow and mute", async () => {
    const s = setup();
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Don't allow and mute" }));
    await fireEvent.press(screen.getByRole("button", { name: "Mute this session" }));
    expect(s.client.call).toHaveBeenCalledWith("access-request-decide", {
      params: { id: "ar1" },
      body: { decision: "deny-mute-session" },
    });
  });
  it.each([
    ["This has a public page that updates automatically.", { audience: "public" }],
    ["A copy you sent updates automatically.", { audience: "person", to: "@mai" }],
  ])("warns: %s", async (line, over) => {
    const s = setup({ copies: [copy(over)] });
    await renderInApp(s.ui, s);
    expect(await screen.findByText(line)).toBeTruthy();
  });
  it("says nothing about copies that change only when you press Update, and says when it can't check", async () => {
    const manual = setup({ copies: [copy({ audience: "public", sync: "manual" })] });
    const first = await renderInApp(manual.ui, manual);
    await waitFor(() => expect(manual.client.call).toHaveBeenCalledWith("artifact-copies", { params: { id: "t1" } }));
    expect(screen.queryByText(/updates by itself/)).toBeNull();
    await first.unmount();
    const failing = setup({ failCopies: true });
    await renderInApp(failing.ui, failing);
    expect(await screen.findByText("Couldn't check whether a copy of this updates automatically.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Allow editing" })).toBeTruthy();
  });
  it("asks nothing about copies for a request to read", async () => {
    const s = setup({ wants: "read" });
    await renderInApp(s.ui, s);
    expect(s.client.call).not.toHaveBeenCalledWith("artifact-copies", expect.anything());
    expect(screen.queryByRole("button", { name: "Allow editing" })).toBeNull();
    expect(screen.getByRole("button", { name: "Allow on laptop" })).toBeTruthy();
  });
});
