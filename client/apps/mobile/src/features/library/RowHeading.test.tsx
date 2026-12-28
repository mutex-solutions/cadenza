import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import * as ReactNative from "react-native";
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
    // It wraps: "3 sessions" at its end is never cut off.
    expect(screen.getByText("vm0").parent?.props.numberOfLines).toBeUndefined();
    expect(screen.getByRole("header", { name: "vm0, online · 1 session" })).toBeTruthy();
    expect(screen.getByText("online")).toHaveStyle({ color: "#1B6E3F" });
    await view.rerender(
      <RowHeading row={{ kind: "group", key: "y", sourceId: "s", title: "Yours", detail: "" }} onSignIn={() => undefined} />,
    );
    expect(screen.getByText("Yours")).toBeTruthy();
    expect(screen.queryByText(/#/)).toBeNull();
  });
  it("reads a session as agent, repo and when, with the agent's mark, as on its rows, and short id", async () => {
    const row = {
      kind: "session",
      key: "s",
      sourceId: "s",
      agent: "Claude Code",
      agentId: "claude-code",
      repo: "shop-web",
      box: "s:s",
      short: "3f2a",
      when: "2 h",
    } as const;
    await render(<RowHeading row={row} onSignIn={() => undefined} />);
    expect(screen.getByRole("header", { name: "Claude Code, shop-web, 2 h" })).toBeTruthy();
    expect(screen.getByTestId("row-mark")).toHaveStyle({ backgroundColor: "#B4530B99" });
    expect(screen.queryByText("CC")).toBeNull();
    expect(screen.getByText("3f2a · 2 h")).toBeTruthy();
  });
  it("says what waits in a computer without counting its artifacts, and folds on tap", async () => {
    const onFold = jest.fn();
    const machine = { kind: "group", key: "g", sourceId: "s", title: "vm0", detail: "online · 3 sessions", online: true } as const;
    const waits = { total: 12, unread: 4, needsYou: 2 };
    await render(<RowHeading row={{ ...machine, waits, folded: true }} onSignIn={() => undefined} onFold={onFold} />);
    const heading = screen.getByRole("header", { name: "vm0, online · 3 sessions, 4 unread · 2 need you" });
    expect(heading.props.accessibilityState).toEqual({ expanded: false });
    expect(screen.getByText("2 need you")).toHaveStyle({ fontWeight: "600" });
    await fireEvent.press(heading);
    expect(onFold).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("says only a source's name while nothing else is known of it", async () => {
    const row = { kind: "band", key: "b", sourceId: "home", name: "cz.local", detail: "", signedOut: false } as const;
    await render(<RowHeading row={row} onSignIn={() => undefined} />);
    expect(screen.getByRole("header", { name: "cz.local" })).toBeTruthy();
  });
  it("never cuts a source's or a session's heading at 200 % text", async () => {
    const size = jest.spyOn(ReactNative, "useWindowDimensions").mockReturnValue({ width: 360, height: 800, scale: 3, fontScale: 2 });
    const session = { kind: "session", key: "s", sourceId: "s", agent: "Claude Code", agentId: "claude-code", repo: "shop-web" } as const;
    await render(<RowHeading row={{ ...session, box: "s:s", short: "3f2a", when: "2 h" }} onSignIn={() => undefined} />);
    for (const words of ["Claude Code", "shop-web", "3f2a · 2 h"]) expect(screen.getByText(words).props.numberOfLines).toBeUndefined();
    expect(screen.getByText("shop-web").parent).toHaveStyle({ flexWrap: "wrap" });
    const band = { kind: "band", key: "b", sourceId: "home", name: "Home", detail: "home.example · Public", signedOut: false } as const;
    await render(<RowHeading row={band} onSignIn={() => undefined} />);
    expect(screen.getByText(/^Home/).props.numberOfLines).toBeUndefined();
    size.mockRestore();
  });
});
