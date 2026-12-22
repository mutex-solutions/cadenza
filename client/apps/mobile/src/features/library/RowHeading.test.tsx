import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { RowHeading } from "./RowHeading";
import { screenReaderProblems } from "../../test/a11y";

describe("RowHeading", () => {
  it("shows Starred as a header", async () => {
    await render(<RowHeading row={{ kind: "starred", key: "starred" }} onSignIn={() => undefined} />);
    expect(screen.getByRole("header", { name: /Starred/ })).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("reads a source band without its #, and offers Sign in when signed out", async () => {
    const onSignIn = jest.fn();
    const row = { kind: "band", key: "b", sourceId: "work", name: "Work", detail: "work.example · Signed out", signedOut: true } as const;
    await render(<RowHeading row={row} onSignIn={onSignIn} />);
    expect(screen.getByRole("header", { name: "Work, work.example · Signed out" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Sign in to Work" }));
    expect(onSignIn).toHaveBeenCalledWith("work");
  });
  it("has no Sign in on a signed-in band", async () => {
    const row = { kind: "band", key: "b", sourceId: "home", name: "Home", detail: "home.example · Local", signedOut: false } as const;
    await render(<RowHeading row={row} onSignIn={() => undefined} />);
    expect(screen.queryByRole("button")).toBeNull();
  });
  it("shows a machine with its online dot, and a plain group, with no Markdown marks", async () => {
    const machine = { kind: "group", key: "g", sourceId: "s", title: "vm0", detail: "online · 1 session", online: true } as const;
    const view = await render(<RowHeading row={machine} onSignIn={() => undefined} />);
    expect(screen.getByText("vm0").parent?.props.numberOfLines).toBe(1);
    expect(screen.getByRole("header", { name: "vm0, online · 1 session" })).toBeTruthy();
    expect(screen.getByText("online")).toHaveStyle({ color: "#1B6E3F" });
    await view.rerender(
      <RowHeading row={{ kind: "group", key: "y", sourceId: "s", title: "Yours", detail: "" }} onSignIn={() => undefined} />,
    );
    expect(screen.getByText("Yours")).toBeTruthy();
    expect(screen.queryByText(/#/)).toBeNull();
  });
  it("reads a session as agent, repo and when, with the agent's badge and short id", async () => {
    const row = {
      kind: "session",
      key: "s",
      sourceId: "s",
      agent: "Claude Code",
      agentId: "claude-code",
      repo: "shop-web",
      short: "3f2a",
      when: "2 h",
    } as const;
    await render(<RowHeading row={row} onSignIn={() => undefined} />);
    expect(screen.getByRole("header", { name: "Claude Code, shop-web, 2 h" })).toBeTruthy();
    expect(screen.getByText("CC")).toHaveStyle({ color: "#B4530B" });
    expect(screen.getByText("3f2a · 2 h")).toBeTruthy();
  });
});
