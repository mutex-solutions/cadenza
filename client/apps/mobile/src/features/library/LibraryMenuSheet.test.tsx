import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { SafeArea } from "../../test/safeArea";
import { LibraryMenuSheet } from "./LibraryMenuSheet";

function setup(sidebar?: { shown: boolean; toggle: () => void }) {
  const fns = { onClose: jest.fn(), onAppearance: jest.fn(), onSettings: jest.fn(), onSources: jest.fn() };
  return { fns, ui: <LibraryMenuSheet visible appearance="dark" sidebar={sidebar} {...fns} /> };
}

describe("LibraryMenuSheet", () => {
  it("shows Settings, Sources and Theme with the current appearance, and no sidebar item on a phone", async () => {
    const { ui } = setup();
    await render(ui, { wrapper: SafeArea });
    expect(screen.getByRole("header", { name: "Cadenza" })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: "Settings" })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: "Theme, Dark" })).toBeTruthy();
    expect(screen.queryByText(/sidebar/)).toBeNull();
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
  it("toggles the sidebar on wide screens", async () => {
    const toggle = jest.fn();
    const { fns, ui } = setup({ shown: true, toggle });
    await render(ui, { wrapper: SafeArea });
    await fireEvent.press(screen.getByRole("menuitem", { name: "Hide sidebar" }));
    expect(toggle).toHaveBeenCalledTimes(1);
    expect(fns.onClose).toHaveBeenCalledTimes(1);
  });
  it("opens Theme in place, picks an appearance, and goes Back", async () => {
    const { fns, ui } = setup();
    await render(ui, { wrapper: SafeArea });
    await fireEvent.press(screen.getByRole("menuitem", { name: "Theme, Dark" }));
    expect(screen.getByRole("header", { name: "Theme" })).toBeTruthy();
    expect(screen.getByRole("radio", { name: "Dark" }).props.accessibilityState.checked).toBe(true);
    await fireEvent.press(screen.getByRole("radio", { name: "Light" }));
    expect(fns.onAppearance).toHaveBeenCalledWith("light");
    expect(fns.onClose).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("menuitem", { name: "‹ Back" }));
    expect(screen.getByRole("header", { name: "Cadenza" })).toBeTruthy();
  });
});
