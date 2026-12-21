import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import { aSession, anAccessRequest, fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { AccessCard } from "./AccessCard";

function setup(opts: { fail?: boolean; withSession?: boolean; machine?: string } = {}) {
  const client = fakeClient({
    "access-request-decide": () => {
      if (opts.fail) throw new Error("Offline");
      return {};
    },
  });
  const shell = fakeShell();
  const onDone = jest.fn();
  const ui = (
    <AccessCard
      req={anAccessRequest()}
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
    expect(screen.getByText("Claude Code")).toBeTruthy();
    expect(screen.getByText("session s1ab · cadenza")).toBeTruthy();
    expect(screen.getByText("“I need the spec to write tests”")).toBeTruthy();
    expect(screen.getByText(/not checked/)).toBeTruthy();
  });
  it("falls back to the machine id when the session is unknown", async () => {
    const s = setup({ withSession: false });
    await renderInApp(s.ui, s);
    expect(screen.getByText("An agent")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Allow on m1" })).toBeTruthy();
  });
  it.each([
    ["Allow on laptop", "allow", "Allowed on the machine"],
    ["Don't allow", "deny", "Not allowed"],
    ["Only this session", "allow-session", "Allowed for this session"],
  ])("%s sends decision %s and confirms", async (label, decision, toast) => {
    const s = setup();
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: label }));
    expect(s.client.call).toHaveBeenCalledWith("access-request-decide", { params: { id: "ar1" }, body: { decision } });
    expect(s.shell.toast).toHaveBeenCalledWith(toast);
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
    expect(s.shell.toast).toHaveBeenCalledWith("Not allowed, machine muted");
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
