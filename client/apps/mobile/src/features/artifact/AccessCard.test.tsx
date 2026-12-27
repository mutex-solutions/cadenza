import { describe, expect, it, jest } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import { aSession, anAccessRequest, fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { tap, withClock } from "../../test/tap";
import { AccessCard } from "./AccessCard";

function setup(opts: { fail?: boolean; failUndo?: boolean; withSession?: boolean; machine?: string } = {}) {
  const client = fakeClient({
    "access-request-undo": () => {
      if (opts.failUndo) throw new PlainError("The request expired");
      return undefined;
    },
    "access-request-decide": () => {
      if (opts.fail) throw new PlainError("Offline");
      return {};
    },
  });
  const shell = fakeShell();
  const onDone = jest.fn();
  const ui = (
    <AccessCard
      req={anAccessRequest({ session_id: aSession().id })}
      session={opts.withSession === false ? undefined : aSession(opts.machine ? { machine: opts.machine } : {})}
      onDone={onDone}
    />
  );
  return { client, shell, onDone, ui };
}

describe("AccessCard", () => {
  it("says who asks, where, and quotes the agent's unchecked reason", async () => {
    const s = setup();
    await renderInApp(s.ui, s);
    expect(screen.getByText(/on laptop wants to read this/)).toBeTruthy();
    expect(screen.getByText("Claude Code · s1ab")).toBeTruthy();
    expect(screen.getByText("cadenza")).toBeTruthy();
    expect(screen.getByText("“I need the spec to write tests”")).toBeTruthy();
    expect(screen.getByText(/not checked/)).toBeTruthy();
  });
  it("falls back to the machine id when the session is unknown", async () => {
    const s = setup({ withSession: false });
    await renderInApp(s.ui, s);
    expect(screen.getByText("Session s1ab")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Allow on m1" })).toBeTruthy();
  });
  it.each([
    ["Allow on laptop", "allow", "Allowed on laptop", expect.any(Function)],
    ["Don't allow", "deny", "Not allowed", undefined],
    ["Only this session", "allow-session", "Allowed for this session", expect.any(Function)],
  ])("%s sends decision %s and confirms", async (label, decision, toast, undo) => {
    const s = setup();
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: label }));
    expect(s.client.call).toHaveBeenCalledWith("access-request-decide", { params: { id: "ar1" }, body: { decision } });
    expect(s.shell.toast).toHaveBeenCalledWith(toast, undo);
    expect(s.onDone).toHaveBeenCalledTimes(1);
  });
  it("Undo after allowing takes the answer back, and the request loads again", async () => {
    const s = setup();
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Allow on laptop" }));
    s.shell.toast.mock.lastCall?.[1]?.();
    await waitFor(() => expect(s.onDone).toHaveBeenCalledTimes(2));
    expect(s.client.call).toHaveBeenLastCalledWith("access-request-undo", { params: { id: "ar1" } });
  });
  it("says why Undo failed", async () => {
    const s = setup({ failUndo: true });
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Allow on laptop" }));
    s.shell.toast.mock.lastCall?.[1]?.();
    await waitFor(() => expect(s.shell.toast).toHaveBeenLastCalledWith("The request expired."));
    expect(s.onDone).toHaveBeenCalledTimes(1);
  });
  it("Don't allow and mute offers muting the session or the machine", async () => {
    const s = setup();
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Don't allow and mute" }));
    expect(screen.queryByRole("button", { name: "Allow on laptop" })).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Mute laptop" }));
    expect(s.client.call).toHaveBeenCalledWith("access-request-decide", {
      params: { id: "ar1" },
      body: { decision: "deny-mute-machine" },
    });
    expect(s.shell.toast).toHaveBeenCalledWith("Not allowed, CLI muted", undefined);
  });
  it("a double tap on Don't allow and mute mutes nothing yet", async () => {
    const s = setup();
    await withClock(async (later) => {
      await renderInApp(s.ui, s);
      later(5000);
      await tap(screen.getByRole("button", { name: "Don't allow and mute" }));
      later(300);
      await tap(screen.getByRole("button", { name: "Mute laptop" }));
      expect(s.client.call).not.toHaveBeenCalledWith("access-request-decide", expect.anything());
      later(200);
      await tap(screen.getByRole("button", { name: "Mute laptop" }));
      expect(s.client.call).toHaveBeenCalledWith("access-request-decide", expect.anything());
    });
  });
  it("mutes only this session", async () => {
    const s = setup();
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Don't allow and mute" }));
    await fireEvent.press(screen.getByRole("button", { name: "Mute this session" }));
    expect(s.client.call).toHaveBeenCalledWith("access-request-decide", {
      params: { id: "ar1" },
      body: { decision: "deny-mute-session" },
    });
  });
  it("shows the error and stays open when the decision fails", async () => {
    const s = setup({ fail: true });
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Allow on laptop" }));
    expect(await screen.findByText("Offline.")).toBeTruthy();
    expect(s.onDone).not.toHaveBeenCalled();
    expect(s.shell.toast).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Allow on laptop" }).props.accessibilityState.disabled).toBe(false);
  });
  it("keeps both answers on the card when the machine's name is long", async () => {
    const machine = "build-runner-eu-west-3-long-hostname.internal";
    const s = setup({ machine });
    await renderInApp(s.ui, s);
    // A button shares its row and shrinks to the card; one too long for the row wraps under the other.
    const shares = (name: string) => {
      const button = screen.getByRole("button", { name });
      const style = StyleSheet.flatten(button.props.style);
      const row = StyleSheet.flatten(button.parent?.props.style);
      return style.flexGrow === 1 && style.flexShrink === 1 && row.flexWrap === "wrap";
    };
    expect(shares("Don't allow")).toBe(true);
    expect(shares(`Allow on ${machine}`)).toBe(true);
    await fireEvent.press(screen.getByRole("button", { name: "Don't allow and mute" }));
    expect(shares("Mute this session")).toBe(true);
    expect(shares(`Mute ${machine}`)).toBe(true);
  });
});
