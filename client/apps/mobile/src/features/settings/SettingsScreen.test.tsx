import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { aSource, shellOf } from "../../test/shellSources";
import { SettingsScreen } from "./SettingsScreen";

// The per-source sections have their own tests; here they only show which source they're for.
jest.mock("./NotificationsSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  const { useApp } = jest.requireActual<typeof import("../../context")>("../../context");
  return {
    NotificationsSection: (p: { title: string }) => <Text>{`${p.title} for ${useApp().sourceId}`}</Text>,
  };
});
jest.mock("./NotificationPrefs", () => ({ NotificationPrefs: () => null }));
jest.mock("./MutedRequestsSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  const { useApp } = jest.requireActual<typeof import("../../context")>("../../context");
  return {
    MutedRequestsSection: (p: { title: string }) => <Text>{`${p.title} for ${useApp().sourceId}`}</Text>,
  };
});
jest.mock("./DevicesSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { DevicesSection: (p: { title: string }) => <Text>{p.title}</Text> };
});

const HOME = aSource("http://cz.local", "Home");
const WORK = aSource("https://cadenza.work.example", "Work");

describe("SettingsScreen", () => {
  it("picks an appearance, and goes back and to sources", async () => {
    const { shell, Wrapper } = shellOf([HOME]);
    await render(<SettingsScreen />, { wrapper: Wrapper });
    expect(screen.getByRole("header", { name: "Appearance" })).toBeTruthy();
    expect(screen.getByRole("radio", { name: "Auto" })).toBeChecked();
    await fireEvent.press(screen.getByRole("radio", { name: "Dark" }));
    expect(shell.setAppearance).toHaveBeenCalledWith("dark");
    await fireEvent.press(screen.getByRole("menuitem", { name: /^Sources/ }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "sources" } });
    await fireEvent.press(screen.getByRole("menuitem", { name: "Show the welcome again" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "welcome" } });
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "pop" });
    expect(screen.getByText(/Apache 2.0/)).toBeTruthy();
  });

  it("shows one source's sections without its name", async () => {
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
    await render(<SettingsScreen />, { wrapper: Wrapper });
    expect(screen.getByText("Notifications for cz.local")).toBeTruthy();
    expect(screen.getByText("Muted requests for cz.local")).toBeTruthy();
    expect(screen.getByText("Devices")).toBeTruthy();
  });

  it("names each signed-in source when there are several, and skips signed-out ones", async () => {
    const OTHER = aSource("https://other.example", "Other");
    const { Wrapper } = shellOf([HOME, WORK, OTHER], { signedIn: [HOME.id, WORK.id] });
    await render(<SettingsScreen />, { wrapper: Wrapper });
    expect(screen.getByText("Notifications · Home for cz.local")).toBeTruthy();
    expect(screen.getByText("Notifications · Work for cadenza.work.example")).toBeTruthy();
    expect(screen.getByText("Muted requests · Work for cadenza.work.example")).toBeTruthy();
    expect(screen.getByText("Devices · Work")).toBeTruthy();
    expect(screen.queryByText(/Other/)).toBeNull();
  });
});
