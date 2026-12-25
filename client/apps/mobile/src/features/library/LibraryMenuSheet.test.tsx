import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { SafeArea } from "../../test/safeArea";
import { LibraryMenuSheet } from "./LibraryMenuSheet";
import { tap, withClock } from "../../test/tap";
import { screenReaderProblems } from "../../test/a11y";

function setup(sidebar?: { shown: boolean; toggle: () => void }) {
  const fns = { onClose: jest.fn(), onAppearance: jest.fn(), onLook: jest.fn(), onSettings: jest.fn(), onSources: jest.fn() };
  const look = { style: "terminal", scheme: "cadenza", font: "geist", textSize: "m" } as const;
  return { fns, ui: <LibraryMenuSheet visible appearance="dark" look={look} sidebar={sidebar} {...fns} /> };
}

describe("LibraryMenuSheet", () => {
  it("shows Settings, Sources and Theme with the current appearance, and no sidebar item on a phone", async () => {
    const { ui } = setup();
    await render(ui, { wrapper: SafeArea });
    expect(screen.getByRole("header", { name: "Cadenza" })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: "Settings" })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: "Theme, Cadenza · Geist · Dark" })).toBeTruthy();
    expect(screen.queryByText(/sidebar/)).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("Settings and Sources close the menu and run", async () => {
    const { fns, ui } = setup();
    await render(ui, { wrapper: SafeArea });
    await fireEvent.press(screen.getByRole("menuitem", { name: "Settings" }));
    expect(fns.onClose).toHaveBeenCalledTimes(1);
    expect(fns.onSettings).toHaveBeenCalledTimes(1);
    await fireEvent.press(screen.getByText("Sources"));
    expect(fns.onSources).toHaveBeenCalledTimes(1);
  });
  it("lets a screen reader sign in to a signed-out source from its row", async () => {
    const { fns } = setup();
    const onSignIn = jest.fn();
    const sources = [{ id: "home", name: "home", sub: "home.lan · Signed out", signedIn: false }];
    const look = { style: "terminal", scheme: "cadenza", font: "geist", textSize: "m" } as const;
    await render(<LibraryMenuSheet visible appearance="dark" look={look} sources={sources} onSignIn={onSignIn} {...fns} />, {
      wrapper: SafeArea,
    });
    const row = screen.getByRole("button", { name: "home, home.lan · Signed out" });
    await fireEvent(row, "accessibilityAction", { nativeEvent: { actionName: "Sign in" } });
    expect(onSignIn).toHaveBeenCalledWith("home");
    expect(screenReaderProblems()).toEqual([]);
  });
  it("toggles the sidebar on wide screens", async () => {
    const toggle = jest.fn();
    const { fns, ui } = setup({ shown: true, toggle });
    await render(ui, { wrapper: SafeArea });
    await fireEvent.press(screen.getByRole("menuitem", { name: "Hide sidebar" }));
    expect(toggle).toHaveBeenCalledTimes(1);
    expect(fns.onClose).toHaveBeenCalledTimes(1);
  });
  it("opens Theme in place, picks an appearance and colours, and goes Back", async () => {
    const { fns, ui } = setup();
    await render(ui, { wrapper: SafeArea });
    await fireEvent.press(screen.getByRole("menuitem", { name: "Theme, Cadenza · Geist · Dark" }));
    expect(screen.getByRole("header", { name: "Theme" })).toBeTruthy();
    expect(screen.getByRole("tab", { name: "Dark" }).props.accessibilityState).toEqual({ selected: true });
    await fireEvent.press(screen.getByRole("tab", { name: "Light" }));
    expect(fns.onAppearance).toHaveBeenCalledWith("light");
    expect(screen.getByRole("radio", { name: "Cadenza" }).props.accessibilityState.checked).toBe(true);
    await fireEvent.press(screen.getByTestId("theme-nord"));
    expect(fns.onLook).toHaveBeenCalledWith({ style: "terminal", scheme: "nord" });
    await fireEvent.press(screen.getByTestId("theme-font-plex"));
    expect(fns.onLook).toHaveBeenCalledWith({ font: "plex" });
    expect(fns.onClose).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Back" }));
    expect(screen.getByRole("header", { name: "Cadenza" })).toBeTruthy();
  });
  it("opens Theme, and goes Back, on a double tap without pressing what comes there", () =>
    withClock(async (later) => {
      const { fns, ui } = setup();
      await render(ui, { wrapper: SafeArea });
      later(1000);
      await tap(screen.getByRole("menuitem", { name: "Theme, Cadenza · Geist · Dark" }));
      later(200);
      await tap(screen.getByTestId("theme-nord"));
      expect(fns.onLook).not.toHaveBeenCalled();
      later(500);
      await tap(screen.getByTestId("theme-nord"));
      expect(fns.onLook).toHaveBeenCalledTimes(1);
      await tap(screen.getByRole("menuitem", { name: "Back" }));
      later(200);
      await tap(screen.getByRole("menuitem", { name: "Settings" }));
      expect(fns.onSettings).not.toHaveBeenCalled();
    }));
  it("shows what you archived", async () => {
    const onArchived = jest.fn();
    const { fns } = setup();
    const look = { style: "terminal", scheme: "cadenza", font: "geist", textSize: "m" } as const;
    await render(<LibraryMenuSheet visible appearance="dark" look={look} onArchived={onArchived} {...fns} />, { wrapper: SafeArea });
    await fireEvent.press(screen.getByTestId("menu-archived"));
    expect(onArchived).toHaveBeenCalled();
  });
});
